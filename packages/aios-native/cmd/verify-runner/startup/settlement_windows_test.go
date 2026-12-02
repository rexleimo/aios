package startup_test

import (
	"context"
	"errors"
	"io"
	"os"
	"os/exec"
	"testing"
	"time"

	"github.com/rexleimo/aios/packages/aios-native/internal/process"
	"golang.org/x/sys/windows"
)

func TestStartupCreatedTargetSettlement(t *testing.T) {
	foreign := exec.Command(os.Args[0], "--startup-settlement-sleeper")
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
	for _, closeFails := range []bool{false, true} {
		t.Run(map[bool]string{false: "created-clean", true: "created-input-close-fails"}[closeFails], func(t *testing.T) {
			observed := false
			for attempt := 0; attempt < 256; attempt++ {
				// Real cancellation races native CreateProcess/assignment/resume. No
				// synthetic context counters, production hooks or PID scan authorize proof.
				var delay time.Duration
				if attempt < 128 {
					delay = time.Duration(50+(attempt%32)*50) * time.Microsecond
				} else {
					delay = time.Duration(200+(attempt%64)*200) * time.Microsecond
				}
				ctx, cancel := context.WithCancel(context.Background())
				timer := time.AfterFunc(delay, cancel)
				input := &ownedInput{}
				var sentinel error
				if closeFails {
					sentinel = errors.New("real started input close failure")
					input.err = sentinel
				}
				run, startErr := process.StartOwned(ctx, process.Spec{Path: os.Args[0], Args: []string{"--startup-settlement-sleeper"}}, input, io.Discard, io.Discard)
				timer.Stop()
				cancel()
				if run != nil {
					_, _ = run.Cancel("fixture cleanup")
					_ = run.Close()
					continue
				}
				if startErr == nil {
					t.Fatal("neither run nor startup error")
				}
				term, attempted, noLaunch := startupSnapshot(t, startErr)
				if noLaunch {
					continue
				}
				if !attempted || !errors.Is(startErr, context.Canceled) {
					t.Fatalf("actual launched startup cause missing: %+v %v", term, startErr)
				}
				p := term.JobProof
				// A bound held member proves a genuinely created and assigned target;
				// earlier cancelled/no-member attempts do not satisfy this prerequisite.
				if p == nil || p.TotalProcesses == 0 || p.HeldHandles == 0 {
					continue
				}
				if !p.ResourceClean || !p.JobClosed || !p.Frozen || !p.InventorySealed || !p.AccountingObserved || !p.FinalAccountingObserved || !p.MembershipStable || p.FinalActiveProcesses != 0 || p.TotalProcesses != p.FinalTotalProcesses || p.HeldHandles != p.VerifiedHeldHandles || p.HeldHandles != p.SignaledHeldHandles || !term.ReadersJoined || !term.OwnedTreeGone {
					t.Fatalf("created original Job/identity/wait/close barrier missing: %+v", term)
				}
				if closeFails {
					if term.State != "unprovable" || term.InputJoined || !errors.Is(startErr, sentinel) || !errors.Is(term.CleanupError, sentinel) {
						t.Fatalf("real started input close error hidden: %+v %v", term, startErr)
					}
				} else if term.State != "startup-failed-clean" || !term.InputJoined || term.CleanupError != nil {
					t.Fatalf("launched cleanup lacks real barriers: %+v", term)
				}
				var proof startupProof
				if !errors.As(startErr, &proof) {
					t.Fatal(startErr)
				}
				_, first := proof.StartupSettlement()
				first.JobProof.Authority = "caller-only"
				first.JobProof.UnavailableHistorical = append(first.JobProof.UnavailableHistorical, struct {
					PID       uint32 `json:"pid"`
					ErrorCode uint32 `json:"errorCode"`
				}{PID: 1, ErrorCode: 87})
				_, second := proof.StartupSettlement()
				if second.JobProof.Authority == "caller-only" || len(second.JobProof.UnavailableHistorical) != len(p.UnavailableHistorical) {
					t.Fatal("startup JobProof snapshot aliases mutable caller")
				}
				t.Logf("actual native created startup attempt=%d total=%d held/verified/signaled=%d/%d/%d state=%s", attempt+1, p.TotalProcesses, p.HeldHandles, p.VerifiedHeldHandles, p.SignaledHeldHandles, term.State)
				observed = true
				break
			}
			if !observed {
				t.Fatal("INFRA finite native cancellation race did not reach a created assigned startup failure; not skip/PASS")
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
