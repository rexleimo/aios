package process

import (
	"context"
	"errors"
	"io"
	"os/exec"
	"testing"

	"github.com/rexleimo/aios/packages/aios-native/internal/process/supervisor"
	"golang.org/x/sys/windows"
)

type refusingClose struct{ err error }

func (r refusingClose) Read([]byte) (int, error) { return 0, io.EOF }
func (r refusingClose) Close() error             { return r.err }

func TestStartupCreatedTargetSettlement(t *testing.T) {
	spec := fixtureSpec("wait")
	foreign := exec.Command(spec.Path, spec.Args...)
	if err := foreign.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = foreign.Process.Kill(); _ = foreign.Wait() })
	witness, err := windows.OpenProcess(windows.SYNCHRONIZE|windows.PROCESS_QUERY_LIMITED_INFORMATION, false, uint32(foreign.Process.Pid))
	if err != nil {
		t.Fatal(err)
	}
	defer windows.CloseHandle(witness)
	var created, exited, kernel, user windows.Filetime
	if err := windows.GetProcessTimes(witness, &created, &exited, &kernel, &user); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name     string
		closeErr error
	}{
		{"created-clean", nil},
		{"created-input-close-fails", errors.New("real started input close failure")},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			input := &startupInput{ReadCloser: refusingClose{tc.closeErr}}
			spec := spec
			spec.stream, spec.streaming = input, true
			owner := &ownerBarrier{inputDone: make(chan struct{}), proofRequired: true}
			// Cancel immediately after the actual Job assigns and resumes the
			// target. Keep CreateProcess, wait, and every cleanup barrier real.
			cmd, cleanup, startErr := startWindows(ctx, spec, io.Discard, io.Discard, owner, func(job *supervisor.Job, pid int) error {
				if err := job.ResumeTarget(pid); err != nil {
					return err
				}
				cancel()
				return nil
			})
			if cmd != nil {
				cleanup()
				_ = cmd.Wait()
				t.Fatal("canceled startup returned a running process")
			}
			err := failedStartup(startErr, owner, input)
			var failure *StartupError
			if !errors.Is(err, context.Canceled) || !errors.As(err, &failure) {
				t.Fatalf("missing original startup cancellation proof: %v", err)
			}
			attempted, term := failure.StartupSettlement()
			p := term.JobProof
			if !attempted || term.NoLaunch || p == nil || p.TotalProcesses == 0 || p.HeldHandles == 0 ||
				!p.ResourceClean || !p.JobClosed || !p.Frozen || !p.InventorySealed || !p.AccountingObserved || !p.FinalAccountingObserved ||
				!p.MembershipStable || p.FinalActiveProcesses != 0 || p.TotalProcesses != p.FinalTotalProcesses ||
				p.HeldHandles != p.VerifiedHeldHandles || p.HeldHandles != p.SignaledHeldHandles || !term.ReadersJoined || !term.OwnedTreeGone {
				t.Fatalf("created original Job/identity/wait/close barrier missing: %+v", term)
			}
			if tc.closeErr != nil {
				if term.State != "unprovable" || term.InputJoined || !errors.Is(err, tc.closeErr) || !errors.Is(term.CleanupError, tc.closeErr) {
					t.Fatalf("real started input close error hidden: %+v %v", term, err)
				}
			} else if term.State != "startup-failed-clean" || !term.InputJoined || term.CleanupError != nil {
				t.Fatalf("launched cleanup lacks real barriers: %+v", term)
			}
			p.Authority = "caller-only"
			p.UnavailableHistorical = append(p.UnavailableHistorical, struct {
				PID       uint32 `json:"pid"`
				ErrorCode uint32 `json:"errorCode"`
			}{PID: 1, ErrorCode: 87})
			_, fresh := failure.StartupSettlement()
			if fresh.JobProof.Authority == "caller-only" || len(fresh.JobProof.UnavailableHistorical)+1 != len(p.UnavailableHistorical) {
				t.Fatal("startup JobProof snapshot aliases mutable caller")
			}
		})
	}
	if state, err := windows.WaitForSingleObject(witness, 0); err != nil || state != uint32(windows.WAIT_TIMEOUT) {
		t.Fatal("foreign original HANDLE affected", state, err)
	}
	var again windows.Filetime
	if err := windows.GetProcessTimes(witness, &again, &exited, &kernel, &user); err != nil || again != created {
		t.Fatal("foreign creation identity changed", err)
	}
}
