package integrity_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"syscall"
	"testing"
	"time"

	"github.com/rexleimo/aios/packages/aios-native/internal/process/supervisor"
	"golang.org/x/sys/windows"
)

const deferredFixtureArg = "--frozen-current-membership-fixture"

var deferredHistoryOut = []byte{'h', 0, 0xff, '\n'}
var deferredLiveOut = []byte{'l', 0, 0xfe, '\n'}

type deferredIdentity struct {
	PID     uint32
	Created uint64
}

func deferredIdentify(handle windows.Handle) (deferredIdentity, error) {
	pid, err := windows.GetProcessId(handle)
	if err != nil {
		return deferredIdentity{}, err
	}
	var created, exited, kernel, user windows.Filetime
	if err := windows.GetProcessTimes(handle, &created, &exited, &kernel, &user); err != nil {
		return deferredIdentity{}, err
	}
	return deferredIdentity{pid, uint64(created.HighDateTime)<<32 | uint64(created.LowDateTime)}, nil
}

func init() {
	if len(os.Args) != 4 || os.Args[1] != deferredFixtureArg {
		return
	}
	role, dir := os.Args[2], os.Args[3]
	if role == "exit" {
		_, _ = os.Stdout.Write(deferredHistoryOut)
		os.Exit(0)
	}
	if role == "foreign" {
		time.Sleep(30 * time.Second)
		os.Exit(0)
	}
	if role == "live" {
		_, _ = os.Stdout.Write(deferredLiveOut)
		_ = os.WriteFile(filepath.Join(dir, "live-"+strconv.Itoa(os.Getpid())), []byte("ready"), 0600)
		time.Sleep(30 * time.Second)
		os.Exit(0)
	}
	if role != "history" && role != "active" {
		os.Exit(71)
	}
	_, _ = os.Stdout.Write([]byte("root-before\n"))
	history, live := []deferredIdentity{}, []deferredIdentity{}
	count := 2048
	if role == "active" {
		count = 1
	}
	for n := 0; n < count; n++ {
		child := exec.Command(os.Args[0], deferredFixtureArg, "exit", dir)
		child.SysProcAttr = &syscall.SysProcAttr{CreationFlags: windows.DETACHED_PROCESS, HideWindow: true}
		child.Stdout, child.Stderr = os.Stdout, os.Stderr
		if err := child.Start(); err != nil {
			os.Exit(72)
		}
		h, err := windows.OpenProcess(windows.SYNCHRONIZE|windows.PROCESS_QUERY_LIMITED_INFORMATION, false, uint32(child.Process.Pid))
		if err != nil {
			os.Exit(73)
		}
		identity, err := deferredIdentify(h)
		if err != nil {
			os.Exit(74)
		}
		if err := child.Wait(); err != nil {
			os.Exit(75)
		}
		if err := windows.CloseHandle(h); err != nil {
			os.Exit(76)
		}
		history = append(history, identity)
	}
	if role == "active" {
		for n := 0; n < 32; n++ {
			child := exec.Command(os.Args[0], deferredFixtureArg, "live", dir)
			child.SysProcAttr = &syscall.SysProcAttr{CreationFlags: windows.DETACHED_PROCESS, HideWindow: true}
			child.Stdout, child.Stderr = os.Stdout, os.Stderr
			if err := child.Start(); err != nil {
				os.Exit(77)
			}
			h, err := windows.OpenProcess(windows.SYNCHRONIZE|windows.PROCESS_QUERY_LIMITED_INFORMATION, false, uint32(child.Process.Pid))
			if err != nil {
				os.Exit(78)
			}
			identity, err := deferredIdentify(h)
			if err != nil {
				os.Exit(79)
			}
			_ = windows.CloseHandle(h)
			live = append(live, identity)
			if err := child.Process.Release(); err != nil {
				os.Exit(80)
			}
		}
		until := time.Now().Add(5 * time.Second)
		for _, identity := range live {
			for {
				if _, err := os.Stat(filepath.Join(dir, "live-"+strconv.Itoa(int(identity.PID)))); err == nil {
					break
				}
				if time.Now().After(until) {
					os.Exit(81)
				}
				time.Sleep(time.Millisecond)
			}
		}
	}
	raw, _ := json.Marshal(struct{ History, Live []deferredIdentity }{history, live})
	if err := os.WriteFile(filepath.Join(dir, "births.json"), raw, 0600); err != nil {
		os.Exit(82)
	}
	_, _ = os.Stdout.Write([]byte("root-after\n"))
	os.Exit(0)
}

func deferredOpen(t *testing.T, pid uint32) windows.Handle {
	t.Helper()
	h, err := windows.OpenProcess(windows.SYNCHRONIZE|windows.PROCESS_QUERY_LIMITED_INFORMATION, false, pid)
	if err != nil {
		t.Fatal("owned original witness", err)
	}
	t.Cleanup(func() { _ = windows.CloseHandle(h) })
	return h
}

func deferredRoot(t *testing.T, role string) (*supervisor.Job, []deferredIdentity, []deferredIdentity, []byte, []byte) {
	t.Helper()
	dir := t.TempDir()
	job, err := supervisor.NewJobWithDeferredDescendantObservation()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(job.Close)
	out, err := os.Create(filepath.Join(dir, "stdout"))
	if err != nil {
		t.Fatal(err)
	}
	defer out.Close()
	stderr, err := os.Create(filepath.Join(dir, "stderr"))
	if err != nil {
		t.Fatal(err)
	}
	defer stderr.Close()
	root := exec.Command(os.Args[0], deferredFixtureArg, role, dir)
	root.SysProcAttr = &syscall.SysProcAttr{CreationFlags: windows.CREATE_SUSPENDED | windows.DETACHED_PROCESS, HideWindow: true}
	root.Stdout, root.Stderr = out, stderr
	if err := root.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = root.Process.Kill(); _ = root.Wait() })
	if err := job.ResumeTarget(root.Process.Pid); err != nil {
		t.Fatal(err)
	}
	if err := root.Wait(); err != nil {
		t.Fatal("INFRA original fixture failed", err)
	}
	raw, err := os.ReadFile(filepath.Join(dir, "births.json"))
	if err != nil {
		t.Fatal(err)
	}
	var births struct{ History, Live []deferredIdentity }
	if err := json.Unmarshal(raw, &births); err != nil {
		t.Fatal(err)
	}
	stdout, _ := os.ReadFile(out.Name())
	errorOutput, _ := os.ReadFile(stderr.Name())
	want := append([]byte("root-before\n"), bytes.Repeat(deferredHistoryOut, len(births.History))...)
	want = append(want, bytes.Repeat(deferredLiveOut, len(births.Live))...)
	want = append(want, []byte("root-after\n")...)
	if !bytes.Equal(stdout, want) || len(errorOutput) != 0 {
		t.Fatalf("original fixture exact bytes changed stdout=%x stderr=%x", stdout, errorOutput)
	}
	return job, births.History, births.Live, stdout, errorOutput
}

func deferredProof(t *testing.T, job *supervisor.Job, total, held, unobserved uint32) {
	t.Helper()
	job.Close()
	p := job.Proof()
	if p == nil || !p.ResourceClean || !p.JobClosed || !p.Frozen || !p.InventorySealed || !p.AccountingObserved || !p.FinalAccountingObserved || !p.MembershipStable || p.TotalProcesses != total || p.FinalTotalProcesses != total || p.FinalActiveProcesses != 0 || p.HeldHandles != held || p.VerifiedHeldHandles != held || p.SignaledHeldHandles != held || p.BirthNotifications != total {
		t.Fatalf("real original Job proof incomplete: %+v", p)
	}
	if len(p.UnavailableHistorical) != 0 {
		t.Fatal("unattempted historical lookup cannot manufacture native error records", p.UnavailableHistorical)
	}
	raw, err := json.Marshal(p)
	if err != nil {
		t.Fatal(err)
	}
	var fields map[string]any
	if err := json.Unmarshal(raw, &fields); err != nil {
		t.Fatal(err)
	}
	if fields["observationPhase"] != "frozen-current" || fields["unobservedHistorical"] != float64(unobserved) {
		t.Fatalf("honest frozen-current coverage missing: %s", raw)
	}
	first, second := p.Snapshot(), p.Snapshot()
	first.Authority = "caller-only"
	if second.Authority != p.Authority {
		t.Fatal("snapshot scalar facts alias")
	}
	if err := job.Join(); err != nil {
		t.Fatal("repeated successful Join changed", err)
	}
	job.Close()
}

func TestDeferredHistoricalPIDCollision(t *testing.T) {
	job, births, _, _, _ := deferredRoot(t, "history")
	if len(births) != 2048 {
		t.Fatal("actual historical fixture incomplete")
	}
	history := map[uint32]uint64{}
	for _, birth := range births {
		history[birth.PID] = birth.Created
	}
	var foreign *exec.Cmd
	var witness windows.Handle
	var reused deferredIdentity
	foreignDir := t.TempDir()
	until := time.Now().Add(20 * time.Second)
	for attempt := 0; attempt < 16384 && time.Now().Before(until); attempt++ {
		child := exec.Command(os.Args[0], deferredFixtureArg, "foreign", foreignDir)
		child.SysProcAttr = &syscall.SysProcAttr{CreationFlags: windows.DETACHED_PROCESS, HideWindow: true}
		if err := child.Start(); err != nil {
			t.Fatal("INFRA owned foreign fixture", err)
		}
		if created, ok := history[uint32(child.Process.Pid)]; ok {
			foreign = child
			t.Cleanup(func() { _ = foreign.Process.Kill(); _ = foreign.Wait() })
			witness = deferredOpen(t, uint32(child.Process.Pid))
			var err error
			reused, err = deferredIdentify(witness)
			if err != nil || reused.Created == created {
				t.Fatal("INFRA actual native reuse identity not established", err)
			}
			t.Logf("actual original birth PID=%d oldCreated=%d foreignCreated=%d attempts=%d", reused.PID, created, reused.Created, attempt+1)
			break
		}
		_ = child.Process.Kill()
		_ = child.Wait()
	}
	if foreign == nil {
		t.Fatal("INFRA bounded native collision prerequisite not reached; not a skipped or passing regression")
	}
	joinErr := job.Join()
	if state, err := windows.WaitForSingleObject(witness, 0); err != nil || state != uint32(windows.WAIT_TIMEOUT) {
		t.Fatal("foreign original HANDLE changed", state, err)
	}
	identity, err := deferredIdentify(witness)
	if err != nil || identity != reused {
		t.Fatal("foreign creation identity changed", err)
	}
	if joinErr != nil {
		t.Fatalf("historical numeric PID is not current authority; real original Job Join failed: %v", joinErr)
	}
	deferredProof(t, job, 2049, 1, 2048)
	fmt.Println("actual historical PID reuse, untouched foreign witness and frozen original Job cleanup proven")
}
