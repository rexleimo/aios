package integrity_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"testing"
	"time"

	"github.com/rexleimo/aios/packages/aios-native/internal/process"
	"github.com/rexleimo/aios/packages/aios-native/internal/process/supervisor"
	"golang.org/x/sys/windows"
)

const snapshotFixtureArg = "--owner-proof-snapshot-fixture"

func init() {
	if len(os.Args) != 4 || os.Args[1] != snapshotFixtureArg {
		return
	}
	if _, err := os.Stdout.Write([]byte("snapshot-out\x00\xff\n")); err != nil {
		os.Exit(41)
	}
	if _, err := os.Stderr.Write([]byte("snapshot-err\xfe\x00\n")); err != nil {
		os.Exit(42)
	}
	raw, _ := json.Marshal(struct {
		PID   int
		Nonce string
	}{os.Getpid(), os.Args[3]})
	if err := os.WriteFile(filepath.Join(os.Args[2], "snapshot-ready.json"), raw, 0600); err != nil {
		os.Exit(43)
	}
	time.Sleep(30 * time.Second) // Guard is never used as cleanup evidence.
	os.Exit(0)
}

func snapshotValue(p *supervisor.JobProof) supervisor.JobProof {
	value := *p
	if p.UnavailableHistorical != nil {
		value.UnavailableHistorical = append([]supervisor.HistoricalGap{}, p.UnavailableHistorical...)
	}
	return value
}

func mutateCallerSnapshot(p *supervisor.JobProof, label string) bool {
	p.Authority = "caller-modified-" + label
	p.ResourceClean = false
	p.HistoricalCoverage = "caller-modified-coverage"
	p.TotalProcesses = ^uint32(0)
	p.FinalActiveProcesses = ^uint32(0)
	actualGap := len(p.UnavailableHistorical) != 0
	if actualGap {
		p.UnavailableHistorical[0].PID = 0
		p.UnavailableHistorical[0].ErrorCode = 0
	} else {
		// Caller poison, explicitly not an actual historical observation.
		p.UnavailableHistorical = append(p.UnavailableHistorical, supervisor.HistoricalGap{})
	}
	return actualGap
}

func awaitSnapshotFixture(t *testing.T, dir, nonce string) (windows.Handle, windows.Filetime) {
	t.Helper()
	until := time.Now().Add(5 * time.Second)
	for time.Now().Before(until) {
		raw, err := os.ReadFile(filepath.Join(dir, "snapshot-ready.json"))
		var r struct {
			PID   int
			Nonce string
		}
		if err == nil && json.Unmarshal(raw, &r) == nil && r.PID > 0 && r.Nonce == nonce {
			h, err := windows.OpenProcess(windows.SYNCHRONIZE|windows.PROCESS_QUERY_LIMITED_INFORMATION, false, uint32(r.PID))
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = windows.CloseHandle(h) })
			var created, exited, kernel, user windows.Filetime
			if err := windows.GetProcessTimes(h, &created, &exited, &kernel, &user); err != nil {
				t.Fatal(err)
			}
			if state, err := windows.WaitForSingleObject(h, 0); err != nil || state != uint32(windows.WAIT_TIMEOUT) {
				t.Fatal("actual cancellation fixture not alive", state, err)
			}
			return h, created
		}
		time.Sleep(time.Millisecond)
	}
	t.Fatal("actual owned snapshot fixture readiness absent")
	return 0, windows.Filetime{}
}

func snapshotCall(run process.OwnedRun, method string) (process.Termination, error) {
	if method == "Cancel" {
		return run.Cancel("snapshot-isolation-check")
	}
	return run.Wait()
}

func TestOwnedProofSnapshotIsolation(t *testing.T) {
	t.Logf("[SNAPSHOT-RED] runtime=%s", runtime.Version())
	for _, initial := range []string{"Wait", "Cancel"} {
		for _, later := range []string{"Wait", "Cancel"} {
			t.Run(initial+"-then-"+later, func(t *testing.T) {
				dir := t.TempDir()
				nonce := fmt.Sprintf("snapshot-%d-%d", os.Getpid(), time.Now().UnixNano())
				command := os.Getenv("COMSPEC")
				if command == "" {
					command = "cmd.exe"
				}
				spec := process.Spec{Path: command, Args: []string{"/d", "/c", "exit 0"}, Cwd: dir, Env: os.Environ()}
				if initial == "Cancel" {
					spec.Path = os.Args[0]
					spec.Args = []string{snapshotFixtureArg, dir, nonce}
				}
				var out, stderr bytes.Buffer
				run, err := process.StartOwned(context.Background(), spec, nil, &out, &stderr)
				if err != nil {
					t.Fatal(err)
				}
				defer run.Close()
				var witness windows.Handle
				var created windows.Filetime
				if initial == "Cancel" {
					witness, created = awaitSnapshotFixture(t, dir, nonce)
				}
				started := time.Now()
				first, firstErr := snapshotCall(run, initial)
				if time.Since(started) > 8*time.Second {
					t.Fatal("original public completion bound exceeded")
				}
				p := first.JobProof
				if p == nil || !p.ResourceClean || !p.JobClosed || !p.Frozen || !p.InventorySealed || !p.AccountingObserved || !p.FinalAccountingObserved || !p.MembershipStable || p.FinalActiveProcesses != 0 || p.TotalProcesses != p.FinalTotalProcesses || p.HeldHandles != p.VerifiedHeldHandles || p.HeldHandles != p.SignaledHeldHandles || !first.OwnedTreeGone || !first.ReadersJoined || !first.InputJoined || first.CleanupError != nil {
					t.Fatalf("real completion precondition failed result=%+v proof=%+v err=%v", first, p, firstErr)
				}
				if initial == "Wait" {
					if firstErr != nil || first.ChildExit != 0 || first.State != "exited-clean" || out.Len() != 0 || stderr.Len() != 0 {
						t.Fatal("normal cmd result/output changed", first, firstErr, out.String(), stderr.String())
					}
				} else {
					if firstErr == nil || first.ChildExit != 1 || first.State != "cancelled-clean" || !bytes.Equal(out.Bytes(), []byte("snapshot-out\x00\xff\n")) || !bytes.Equal(stderr.Bytes(), []byte("snapshot-err\xfe\x00\n")) {
						t.Fatal("actual cancelled result/output changed", first, firstErr)
					}
					var after, exit, kernel, user windows.Filetime
					if err := windows.GetProcessTimes(witness, &after, &exit, &kernel, &user); err != nil || after != created {
						t.Fatal("original retained identity changed", err)
					}
					if state, err := windows.WaitForSingleObject(witness, 0); err != nil || state != windows.WAIT_OBJECT_0 {
						t.Fatal("actual owned identity not joined", state, err)
					}
				}
				want := snapshotValue(p)
				outer := first
				outer.JobProof = nil
				actualGapElementExercised := mutateCallerSnapshot(p, "first")
				firstCallerValue := snapshotValue(p)
				second, secondErr := snapshotCall(run, later)
				if second.JobProof == nil {
					t.Fatal("second public result lost proof")
				}
				secondOuter := second
				secondOuter.JobProof = nil
				if secondOuter != outer || fmt.Sprint(secondErr) != fmt.Sprint(firstErr) {
					t.Error("outer termination/error semantics changed across public calls")
				}
				samePointer := second.JobProof == p
				factsPreserved := reflect.DeepEqual(want, *second.JobProof)
				t.Logf("[SNAPSHOT-RED] first=%s later=%s samePointer=%t actualFactsPreserved=%t originalGapCount=%d returnedGapCount=%d actualNonemptyGapElementExercised=%t authority=%q ResourceClean=%t", initial, later, samePointer, factsPreserved, len(want.UnavailableHistorical), len(second.JobProof.UnavailableHistorical), actualGapElementExercised, second.JobProof.Authority, second.JobProof.ResourceClean)
				if samePointer || !factsPreserved {
					t.Errorf("public %s returned caller-corrupted cached proof after %s; fresh independent snapshot required", later, initial)
				}
				mutateCallerSnapshot(second.JobProof, "second")
				if !reflect.DeepEqual(firstCallerValue, *p) {
					t.Error("second caller mutation changed first caller-owned snapshot")
				}
				third, thirdErr := run.Wait()
				if third.JobProof == nil || third.JobProof == p || third.JobProof == second.JobProof || !reflect.DeepEqual(want, *third.JobProof) || fmt.Sprint(thirdErr) != fmt.Sprint(firstErr) {
					t.Error("third public Wait did not preserve original isolated owner facts")
				}
			})
		}
	}
}
