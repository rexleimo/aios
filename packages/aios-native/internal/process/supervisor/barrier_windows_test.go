package supervisor

import (
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"strings"
	"syscall"
	"testing"
	"time"

	"golang.org/x/sys/windows"
)

func TestMain(m *testing.M) {
	if len(os.Args) == 3 && os.Args[1] == "--job-fault-fixture" {
		if err := os.WriteFile(os.Args[2], []byte(fmt.Sprint(os.Getpid())), 0600); err != nil {
			os.Exit(3)
		}
		until := time.Now().Add(30 * time.Second)
		for time.Now().Before(until) {
			time.Sleep(time.Second)
		}
		return
	}
	os.Exit(m.Run())
}

func ownedJobFixture(t *testing.T) (*Job, *exec.Cmd, windows.Handle) {
	t.Helper()
	job, err := NewJob()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(job.Close)
	ready := filepath.Join(t.TempDir(), "created")
	child := exec.Command(os.Args[0], "--job-fault-fixture", ready)
	child.Stdout, child.Stderr = io.Discard, io.Discard
	child.SysProcAttr = &syscall.SysProcAttr{CreationFlags: windows.CREATE_SUSPENDED, HideWindow: true}
	if err := child.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = child.Process.Kill(); _ = child.Wait() })
	if err := job.ResumeTarget(child.Process.Pid); err != nil {
		t.Fatal(err)
	}
	witness, err := windows.OpenProcess(windows.SYNCHRONIZE|windows.PROCESS_QUERY_LIMITED_INFORMATION, false, uint32(child.Process.Pid))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = windows.CloseHandle(witness) })
	until := time.Now().Add(5 * time.Second)
	for {
		raw, err := os.ReadFile(ready)
		if err == nil && string(raw) == fmt.Sprint(child.Process.Pid) {
			break
		}
		if time.Now().After(until) {
			t.Fatal("owned creation handshake absent")
		}
		time.Sleep(time.Millisecond)
	}
	if state, err := windows.WaitForSingleObject(witness, 0); err != nil || state == windows.WAIT_OBJECT_0 {
		t.Fatal("fixture not alive before settlement", state, err)
	}
	return job, child, witness
}

func TestTerminateWaitsForOriginalRetainedHandle(t *testing.T) {
	job, _, witness := ownedJobFixture(t)
	started := time.Now()
	if err := job.Terminate(); err != nil {
		t.Fatal(err)
	}
	if time.Since(started) > 5*time.Second {
		t.Fatal("fixture guard cannot supply termination proof")
	}
	if state, err := windows.WaitForSingleObject(witness, 0); err != nil || state != windows.WAIT_OBJECT_0 {
		t.Fatal("Terminate returned before actual retained identity signaled", state, err)
	}
	if err := job.Join(); err != nil {
		t.Fatal("repeated Join lost settlement", err)
	}
}

func TestMissingWaitHandleCannotBecomeCleanAccounting(t *testing.T) {
	job, _, witness := ownedJobFixture(t)
	job.members.mu.Lock()
	for identity, handle := range job.members.handles {
		_ = windows.CloseHandle(handle)
		job.members.handles[identity] = 0
	}
	job.members.mu.Unlock()
	err := job.Join()
	if err == nil || !strings.Contains(err.Error(), "did not signal termination") {
		t.Fatal("invalid wait resource became successful proof", err)
	}
	if state, waitErr := windows.WaitForSingleObject(witness, 5000); waitErr != nil || state != windows.WAIT_OBJECT_0 {
		t.Fatal("fault teardown did not join real process", state, waitErr)
	}
	info, queryErr := accounting(job.handle)
	if queryErr != nil || info.Active != 0 {
		t.Fatal("fault did not exercise empty Job accounting", info, queryErr)
	}
	if repeated := job.Join(); repeated == nil {
		t.Fatal("empty accounting upgraded failed proof")
	}
	t.Log("real handle failure remains explicit after actual process exit and ActiveProcesses=0; no clean/replay proof")
}

func TestHeldDescendantFailureCannotBecomeHistoricalGap(t *testing.T) {
	job, err := NewJob()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(job.Close)
	dir := t.TempDir()
	cmd := exec.Command(os.Args[0], resourceFixtureArg, "root-held", dir, "held-descendant")
	cmd.Stdout, cmd.Stderr = io.Discard, io.Discard
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: windows.CREATE_SUSPENDED | windows.DETACHED_PROCESS, HideWindow: true}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = cmd.Process.Kill(); _ = cmd.Wait() })
	if err := job.ResumeTarget(cmd.Process.Pid); err != nil {
		t.Fatal(err)
	}
	ready := resourceAwait(t, dir, "held-descendant")
	witness := resourceOpen(t, ready.Descendant, 0)
	until := time.Now().Add(5 * time.Second)
	invalidated := false
	for time.Now().Before(until) {
		job.members.mu.Lock()
		for identity, handle := range job.members.handles {
			if identity.pid == uint32(ready.Descendant) {
				if err := windows.CloseHandle(handle); err != nil {
					job.members.mu.Unlock()
					t.Fatal(err)
				}
				job.members.handles[identity] = 0
				invalidated = true
			}
		}
		job.members.mu.Unlock()
		if invalidated {
			break
		}
		time.Sleep(time.Millisecond)
	}
	if !invalidated {
		t.Fatal("live descendant was not retained")
	}
	// Establish actual completed kernel exit before testing that zero-active
	// accounting cannot excuse a previously held, now-invalid resource.
	if err := windows.TerminateJobObject(job.handle, 1); err != nil {
		t.Fatal(err)
	}
	if state, err := windows.WaitForSingleObject(witness, 5000); err != nil || state != windows.WAIT_OBJECT_0 {
		t.Fatal("fault fixture descendant exit absent", state, err)
	}
	joinErr := job.Join()
	if joinErr == nil || !strings.Contains(joinErr.Error(), "did not signal termination") {
		t.Fatal("invalid held descendant became clean", joinErr)
	}
	proof := job.Proof()
	if proof == nil || proof.ResourceClean || proof.HistoricalCoverage != "unknown" {
		t.Fatal("invalid held identity promoted into historical gap", proof)
	}
	if state, err := windows.WaitForSingleObject(witness, 0); err != nil || state != windows.WAIT_OBJECT_0 {
		t.Fatal("real descendant not joined", state, err)
	}
	if info, err := accounting(job.handle); err != nil || info.Active != 0 {
		t.Fatal("fault not exercised after zero active", info, err)
	}
	t.Logf("invalid held descendant remains unprovable after actual tree termination: %v proof=%+v", joinErr, proof)
}

func TestWrongHeldIdentityCannotSignalForeignJob(t *testing.T) {
	job, _, owned := ownedJobFixture(t)
	_, _, foreign := ownedJobFixture(t)
	job.members.mu.Lock()
	for identity, handle := range job.members.handles {
		if err := windows.CloseHandle(handle); err != nil {
			job.members.mu.Unlock()
			t.Fatal(err)
		}
		var replacement windows.Handle
		if err := windows.DuplicateHandle(windows.CurrentProcess(), foreign, windows.CurrentProcess(), &replacement, windows.SYNCHRONIZE|windows.PROCESS_QUERY_LIMITED_INFORMATION, false, 0); err != nil {
			job.members.mu.Unlock()
			t.Fatal(err)
		}
		job.members.handles[identity] = replacement
	}
	job.members.mu.Unlock()
	if err := windows.TerminateJobObject(job.handle, 1); err != nil {
		t.Fatal(err)
	}
	if state, err := windows.WaitForSingleObject(owned, 5000); err != nil || state != windows.WAIT_OBJECT_0 {
		t.Fatal("fault fixture owned exit absent", state, err)
	}
	err := job.Join()
	if err == nil || !strings.Contains(err.Error(), "identity changed") || job.Proof().ResourceClean {
		t.Fatal("wrong identity became clean", err)
	}
	if state, err := windows.WaitForSingleObject(foreign, 0); err != nil || state != uint32(windows.WAIT_TIMEOUT) {
		t.Fatal("foreign Job changed", state, err)
	}
	if state, err := windows.WaitForSingleObject(owned, 0); err != nil || state != windows.WAIT_OBJECT_0 {
		t.Fatal("owned identity not terminated", state, err)
	}
	t.Logf("wrong held identity rejected; foreign identity survives: %v", err)
}

func TestObserverOperationalFailureCannotBecomeCoverageGap(t *testing.T) {
	job, _, witness := ownedJobFixture(t)
	if err := windows.CloseHandle(job.members.port); err != nil {
		t.Fatal(err)
	}
	select {
	case <-job.members.done:
	case <-time.After(5 * time.Second):
		t.Fatal("failed observer did not exit")
	}
	// The real observer has exited; never reuse a closed numeric HANDLE value.
	job.members.port = windows.InvalidHandle
	err := job.Join()
	if err == nil || !strings.Contains(err.Error(), "observe owned job completion") || job.Proof().ResourceClean {
		t.Fatal("observer failure became clean", err)
	}
	if state, err := windows.WaitForSingleObject(witness, 0); err != nil || state != windows.WAIT_OBJECT_0 {
		t.Fatal("fault containment not joined", state, err)
	}
	if info, err := accounting(job.handle); err != nil || info.Active != 0 {
		t.Fatal("zero-active precondition absent", info, err)
	}
	t.Logf("real IOCP failure remains unprovable after zero active: %v", err)
}

func TestOriginalJobAuthorityFailureRemainsUnprovable(t *testing.T) {
	job, _, witness := ownedJobFixture(t)
	job.mu.Lock()
	err := windows.CloseHandle(job.handle)
	job.handle = windows.InvalidHandle
	job.mu.Unlock()
	if err != nil {
		t.Fatal(err)
	}
	if err := job.Join(); err == nil || job.Proof().ResourceClean {
		t.Fatal("lost original Job query/freeze/termination authority became clean", err)
	} else {
		t.Logf("real original Job authority failure: %v", err)
	}
	if state, err := windows.WaitForSingleObject(witness, 5000); err != nil || state != windows.WAIT_OBJECT_0 {
		t.Fatal("kill-on-close did not contain owned fixture", state, err)
	}
}

func TestHistoricalLookupClassifierPreservesOperationalErrors(t *testing.T) {
	for _, tc := range []struct {
		name        string
		zeroPID     bool
		lookupError error
	}{
		{"access-denied", false, windows.ERROR_ACCESS_DENIED},
		{"invalid-zero-pid", true, windows.ERROR_INVALID_PARAMETER},
	} {
		t.Run(tc.name, func(t *testing.T) {
			job, cmd, witness := ownedJobFixture(t)
			pid := uint32(cmd.Process.Pid)
			if tc.zeroPID {
				pid = 0
			}
			// Classification injection only; every ownership/wait API remains real.
			job.members.lookupFailure(pid, tc.lookupError)
			err := job.Join()
			p := job.Proof()
			if err == nil || !strings.Contains(err.Error(), tc.lookupError.Error()) || p.ResourceClean || len(p.UnavailableHistorical) != 0 || p.FinalActiveProcesses != 0 {
				t.Fatal("operational lookup error became historical coverage", err, p)
			}
			if state, err := windows.WaitForSingleObject(witness, 0); err != nil || state != windows.WAIT_OBJECT_0 {
				t.Fatal("owned fixture not actually joined", state, err)
			}
			t.Logf("injected classifier errno=%v remains failure after real Job termination: %v", tc.lookupError, err)
		})
	}
}

func TestSynchronousAssignmentErrorCannotBecomeHistoricalGap(t *testing.T) {
	job, _, witness := ownedJobFixture(t)
	// InvalidHandle 与当前进程伪句柄同值；NULL 才能安全触发真实的赋值失败。
	if err := job.Assign(windows.Handle(0)); err == nil {
		t.Fatal("real invalid assignment unexpectedly succeeded")
	}
	err := job.Join()
	p := job.Proof()
	if err == nil || !strings.Contains(err.Error(), "assign owned job process") || p.ResourceClean || len(p.UnavailableHistorical) != 0 || p.FinalActiveProcesses != 0 {
		t.Fatal("synchronous operational failure became coverage gap", err, p)
	}
	if state, err := windows.WaitForSingleObject(witness, 0); err != nil || state != windows.WAIT_OBJECT_0 {
		t.Fatal("actual owned identity not joined", state, err)
	}
	t.Logf("real AssignProcessToJobObject failure persists after zero active: %v", err)
}

//go:noinline
func callAccountingAtDepth(depth int, handle windows.Handle) (jobAccounting, error) {
	if depth <= 0 {
		return accounting(handle)
	}
	var frame [16]byte
	runtime.KeepAlive(&frame)
	return callAccountingAtDepth(depth-1, handle)
}

//go:noinline
func callAccountingWithPad8(depth int, handle windows.Handle) (jobAccounting, error) {
	var pad [8]byte
	runtime.KeepAlive(&pad)
	return callAccountingAtDepth(depth, handle)
}

func TestAccountingSurvivesGoroutineStackGrowth(t *testing.T) {
	job, child, _ := ownedJobFixture(t)

	oldMax := runtime.GOMAXPROCS(1)
	defer runtime.GOMAXPROCS(oldMax)
	oldGC := debug.SetGCPercent(-1)
	defer debug.SetGCPercent(oldGC)

	type probeResult struct {
		info jobAccounting
		err  error
	}
	check := func(wantActive uint32) {
		for _, pad8 := range []bool{false, true} {
			for depth := 0; depth <= 128; depth++ {
				d, p8 := depth, pad8
				ch := make(chan probeResult, 1)
				go func() {
					var info jobAccounting
					var err error
					if p8 {
						info, err = callAccountingWithPad8(d, job.handle)
					} else {
						info, err = callAccountingAtDepth(d, job.handle)
					}
					ch <- probeResult{info: info, err: err}
				}()
				r := <-ch
				if r.err != nil {
					t.Fatalf("depth=%d pad8=%v: unexpected error: %v", d, p8, r.err)
				}
				if r.info.Total != 1 || r.info.Active != wantActive {
					t.Fatalf("depth=%d pad8=%v: Total=%d Active=%d, want Total=1 Active=%d", d, p8, r.info.Total, r.info.Active, wantActive)
				}
			}
		}
	}

	check(1)

	if err := child.Process.Kill(); err != nil {
		t.Fatal(err)
	}
	_ = child.Wait()

	check(0)
}
