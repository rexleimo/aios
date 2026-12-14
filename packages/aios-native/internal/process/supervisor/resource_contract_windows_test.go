package supervisor

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"testing"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

const resourceFixtureArg = "--job-resource-contract-fixture"

var resourceLeafOut = []byte{'l', 'e', 'a', 'f', 0, 0xff, '\n'}
var resourceLeafErr = []byte{'e', 'r', 'r', 0xfe, 0, '\n'}

type resourceReady struct {
	PID          int
	Descendant   int
	Nonce        string
	ExitedReaped bool
	LivePID      int
}

// Fixture dispatch is confined to this test binary; existing TestMain is unchanged.
func init() {
	if len(os.Args) == 5 && os.Args[1] == resourceFixtureArg {
		resourceFixture(os.Args[2], os.Args[3], os.Args[4])
		os.Exit(0)
	}
}

func resourceFixture(role, dir, nonce string) {
	if role == "leaf" || role == "leaf-live" {
		if _, err := os.Stdout.Write(resourceLeafOut); err != nil {
			os.Exit(11)
		}
		if _, err := os.Stderr.Write(resourceLeafErr); err != nil {
			os.Exit(12)
		}
		if role == "leaf-live" {
			time.Sleep(30 * time.Second)
		}
		return
	}
	r := resourceReady{PID: os.Getpid(), Nonce: nonce}
	if role != "sentinel" {
		if _, err := os.Stdout.Write([]byte("root-before\n")); err != nil {
			os.Exit(13)
		}
		leafRole := "leaf"
		if role == "root-held" {
			leafRole = "leaf-live"
		}
		leaf := exec.Command(os.Args[0], resourceFixtureArg, leafRole, dir, nonce)
		leaf.SysProcAttr = &syscall.SysProcAttr{CreationFlags: windows.DETACHED_PROCESS, HideWindow: true}
		leaf.Stdout, leaf.Stderr = os.Stdout, os.Stderr
		if err := leaf.Start(); err != nil {
			os.Exit(14)
		}
		r.Descendant = leaf.Process.Pid
		if role == "root-held" {
			if err := leaf.Process.Release(); err != nil {
				os.Exit(15)
			}
		} else {
			if err := leaf.Wait(); err != nil {
				os.Exit(15)
			}
			r.ExitedReaped = true
		}
		if _, err := os.Stdout.Write([]byte("root-after\n")); err != nil {
			os.Exit(16)
		}
	}
	raw, err := json.Marshal(r)
	if err != nil || os.WriteFile(filepath.Join(dir, "ready.json"), raw, 0600) != nil {
		os.Exit(17)
	}
	if role == "root-exit" {
		return
	}
	// This guard is never accepted as cleanup evidence.
	time.Sleep(30 * time.Second)
}

func resourceAwait(t *testing.T, dir, nonce string) resourceReady {
	t.Helper()
	until := time.Now().Add(5 * time.Second)
	for time.Now().Before(until) {
		raw, err := os.ReadFile(filepath.Join(dir, "ready.json"))
		var r resourceReady
		if err == nil && json.Unmarshal(raw, &r) == nil && r.Nonce == nonce && r.PID > 0 {
			return r
		}
		time.Sleep(time.Millisecond)
	}
	t.Fatal("owned fixture handshake absent")
	return resourceReady{}
}

func resourceAwaitAccounting(t *testing.T, handle windows.Handle, expectedTotal, expectedActive uint32) jobAccounting {
	t.Helper()
	until := time.Now().Add(5 * time.Second)
	var before jobAccounting
	for {
		var err error
		before, err = accounting(handle)
		if err != nil {
			t.Fatal("wrong original Job historical inventory", before, err)
		}
		if before.Total > expectedTotal {
			t.Fatal("wrong original Job historical inventory", before, err)
		}
		if before.Total == expectedTotal && before.Active == expectedActive {
			return before
		}
		if time.Now().After(until) {
			break
		}
		time.Sleep(time.Millisecond)
	}
	if before.Total != expectedTotal {
		t.Fatal("wrong original Job historical inventory", before)
	}
	if before.Active != expectedActive {
		t.Fatal("wrong pre-Join active membership", before)
	}
	return before
}

func resourceOpen(t *testing.T, pid int, extraRights uint32) windows.Handle {
	t.Helper()
	h, err := windows.OpenProcess(windows.SYNCHRONIZE|windows.PROCESS_QUERY_LIMITED_INFORMATION|extraRights, false, uint32(pid))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = windows.CloseHandle(h) })
	return h
}

func resourceMembership(t *testing.T, process, job windows.Handle) bool {
	t.Helper()
	var belongs uint32
	// The call receives only handles created/retained by this test.
	check := windows.NewLazySystemDLL("kernel32.dll").NewProc("IsProcessInJob")
	ok, _, err := check.Call(uintptr(process), uintptr(job), uintptr(unsafe.Pointer(&belongs)))
	if ok == 0 {
		t.Fatal("original Job membership query failed", err)
	}
	return belongs != 0
}

func TestJobResourceJoinAfterHistoricalExit(t *testing.T) {
	t.Run("root-exit", func(t *testing.T) {
		resourceJoin(t, "root-exit")
	})
}

func TestJobResourceCancellationAfterHistoricalExit(t *testing.T) {
	resourceJoin(t, "root-cancel")
}

func resourceJoin(t *testing.T, role string) {
	t.Helper()
	fixture := os.Args[0]
	if role == "root-cancel" {
		fixture = filepath.Join(t.TempDir(), "historyfixture.exe")
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		build := exec.CommandContext(ctx, "go", "build", "-o", fixture, "../supervisor-tests/testdata/historyfixture")
		if out, err := build.CombinedOutput(); err != nil {
			t.Fatalf("build cancellation fixture: %v %s", err, out)
		}
	}
	started := time.Now()
	dir, sentinelDir := t.TempDir(), t.TempDir()
	nonce := fmt.Sprintf("resource-%d-%d", os.Getpid(), time.Now().UnixNano())
	sentinel := exec.Command(os.Args[0], resourceFixtureArg, "sentinel", sentinelDir, nonce+"-foreign")
	sentinel.SysProcAttr = &syscall.SysProcAttr{CreationFlags: windows.DETACHED_PROCESS, HideWindow: true}
	if err := sentinel.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = sentinel.Process.Kill(); _ = sentinel.Wait() })
	foreign := resourceAwait(t, sentinelDir, nonce+"-foreign")
	foreignHandle := resourceOpen(t, foreign.PID, 0)

	job, err := NewJob()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(job.Close)
	if resourceMembership(t, foreignHandle, job.handle) {
		t.Fatal("foreign sentinel unexpectedly belongs to original Job")
	}
	var out, stderr bytes.Buffer
	root := exec.Command(fixture, resourceFixtureArg, role, dir, nonce)
	root.SysProcAttr = &syscall.SysProcAttr{CreationFlags: windows.CREATE_SUSPENDED | windows.DETACHED_PROCESS, HideWindow: true}
	root.Stdout, root.Stderr = &out, &stderr
	if err := root.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = root.Process.Kill(); _ = root.Wait() })
	rootHandle := resourceOpen(t, root.Process.Pid, windows.PROCESS_SET_QUOTA|windows.PROCESS_TERMINATE|windows.PROCESS_SUSPEND_RESUME)
	if err := job.Assign(rootHandle); err != nil {
		t.Fatal(err)
	}
	if !resourceMembership(t, rootHandle, job.handle) {
		t.Fatal("direct target not assigned to original Job")
	}

	// Instance-local scheduling gate. No production source or Win32 call changes.
	job.members.mu.Lock()
	locked := true
	t.Cleanup(func() {
		if locked {
			job.members.mu.Unlock()
		}
	})
	if len(job.members.handles) != 1 {
		t.Fatal("suspended direct target HANDLE was not synchronously retained")
	}
	var heldIdentity memberIdentity
	var heldWitness windows.Handle
	for identity, held := range job.members.handles {
		heldIdentity = identity
		if err := windows.DuplicateHandle(windows.CurrentProcess(), held, windows.CurrentProcess(), &heldWitness, windows.SYNCHRONIZE|windows.PROCESS_QUERY_LIMITED_INFORMATION, false, 0); err != nil {
			t.Fatal(err)
		}
	}
	t.Cleanup(func() { _ = windows.CloseHandle(heldWitness) })
	resume := windows.NewLazySystemDLL("ntdll.dll").NewProc("NtResumeProcess")
	status, _, _ := resume.Call(uintptr(rootHandle))
	if uint32(status) != 0 {
		t.Fatal("resume assigned target failed", windows.NTStatus(status))
	}
	ready := resourceAwait(t, dir, nonce)
	if ready.PID != root.Process.Pid || ready.Descendant <= 0 || !ready.ExitedReaped {
		t.Fatal("descendant was not exited/reaped before observer gate release", ready)
	}
	rootWait := root.Wait()
	if rootWait != nil {
		t.Fatal("normal root result lost", rootWait)
	}
	var liveWitness windows.Handle
	if role == "root-cancel" {
		if ready.LivePID <= 0 {
			t.Fatal("live owned descendant handshake absent")
		}
		liveWitness = resourceOpen(t, ready.LivePID, 0)
		if state, err := windows.WaitForSingleObject(liveWitness, 0); err != nil || state != uint32(windows.WAIT_TIMEOUT) {
			t.Fatal("cancellation descendant not alive", state, err)
		}
	}
	// Only this fixture-owned historical PID is probed; no scan or signal.
	historical, lookupErr := windows.OpenProcess(windows.SYNCHRONIZE|windows.PROCESS_QUERY_LIMITED_INFORMATION, false, uint32(ready.Descendant))
	if lookupErr == nil {
		_ = windows.CloseHandle(historical)
		t.Fatal("historical lookup is still available; RED precondition absent")
	}
	if !errors.Is(lookupErr, windows.ERROR_INVALID_PARAMETER) {
		t.Fatal("unexpected historical lookup operational error", lookupErr)
	}
	t.Logf("[JOB-RESOURCE-RED] creation nonce=%s rootPID=%d descendantPID=%d exitedReaped=%t lookupUnavailable=true sentinelPID=%d heldPID=%d heldCreated=%d", nonce, ready.PID, ready.Descendant, ready.ExitedReaped, foreign.PID, heldIdentity.pid, heldIdentity.created)
	expectedTotal, expectedActive := uint32(2), uint32(0)
	if role == "root-cancel" {
		expectedTotal, expectedActive = 3, 1
	}
	before := resourceAwaitAccounting(t, job.handle, expectedTotal, expectedActive)
	job.members.mu.Unlock()
	locked = false

	until := time.Now().Add(5 * time.Second)
	var births uint32
	var heldCount int
	for time.Now().Before(until) {
		job.members.mu.Lock()
		births, heldCount = job.members.births, len(job.members.handles)
		job.members.mu.Unlock()
		if births == before.Total {
			break
		}
		time.Sleep(time.Millisecond)
	}
	if births != expectedTotal || heldCount < 1 || uint32(heldCount) >= expectedTotal || (role == "root-exit" && heldCount != 1) {
		t.Fatal("lost-historical-handle scenario was not reached", births, heldCount)
	}
	joinStarted := time.Now()
	joinErr := job.Join()
	if role == "root-cancel" {
		if state, err := windows.WaitForSingleObject(liveWitness, 0); err != nil || state != windows.WAIT_OBJECT_0 {
			t.Error("original Job cancellation did not join live descendant", state, err)
		}
	}
	if time.Since(joinStarted) > 5*time.Second {
		t.Error("original Join deadline exceeded")
	}
	after, queryErr := accounting(job.handle)
	if queryErr != nil || after.Active != 0 || after.Total != before.Total {
		t.Error("original Job resource cleanup or stable membership not proven", after, queryErr)
	}
	state, waitErr := windows.WaitForSingleObject(heldWitness, 0)
	if waitErr != nil || state != windows.WAIT_OBJECT_0 {
		t.Error("original held identity did not signal before Join returned", state, waitErr)
	}
	var created, exited, kernel, user windows.Filetime
	pid, idErr := windows.GetProcessId(heldWitness)
	timesErr := windows.GetProcessTimes(heldWitness, &created, &exited, &kernel, &user)
	if idErr != nil || timesErr != nil || pid != heldIdentity.pid || uint64(created.HighDateTime)<<32|uint64(created.LowDateTime) != heldIdentity.created {
		t.Error("retained original identity changed", idErr, timesErr)
	}
	foreignState, foreignErr := windows.WaitForSingleObject(foreignHandle, 0)
	if foreignErr != nil || foreignState != uint32(windows.WAIT_TIMEOUT) || resourceMembership(t, foreignHandle, job.handle) {
		t.Error("foreign sentinel changed", foreignState, foreignErr)
	}
	wantOut := append(append([]byte("root-before\n"), resourceLeafOut...), []byte("root-after\n")...)
	if !bytes.Equal(out.Bytes(), wantOut) || !bytes.Equal(stderr.Bytes(), resourceLeafErr) {
		t.Errorf("exact child output changed: stdout=%x stderr=%x", out.Bytes(), stderr.Bytes())
	}
	t.Logf("[JOB-RESOURCE-RED] role=%s totalBefore=%d totalAfter=%d activeBefore=%d activeAfter=%d births=%d held=%d fixtureHistoricalCoverage=partial missingHistorical=%d heldWait=%d sentinelWait=%d stdoutExact=%t stderrExact=%t rootWait=%v joinError=%v elapsedMs=%d", role, before.Total, after.Total, before.Active, after.Active, births, heldCount, before.Total-uint32(heldCount), state, foreignState, bytes.Equal(out.Bytes(), wantOut), bytes.Equal(stderr.Bytes(), resourceLeafErr), rootWait, joinErr, time.Since(started).Milliseconds())
	if joinErr != nil {
		t.Fatalf("approved original-Job resource proof must succeed with honest partial historical coverage: %v", joinErr)
	}
	proof := job.Proof()
	if proof == nil || !proof.ResourceClean || !proof.Frozen || !proof.InventorySealed || !proof.AccountingObserved || !proof.FinalAccountingObserved || !proof.MembershipStable || proof.TotalProcesses != expectedTotal || proof.FinalTotalProcesses != expectedTotal || proof.FinalActiveProcesses != 0 || proof.HistoricalCoverage != "partial" || proof.HeldHandles != proof.VerifiedHeldHandles || proof.HeldHandles != proof.SignaledHeldHandles {
		t.Fatal("actual original Job/held-handle proof absent", proof)
	}
	found := false
	for _, gap := range proof.UnavailableHistorical {
		found = found || (gap.PID == uint32(ready.Descendant) && gap.ErrorCode == uint32(windows.ERROR_INVALID_PARAMETER))
	}
	if !found {
		t.Fatal("unavailable historical observation hidden", proof)
	}
	t.Logf("actualJobProof=%+v", proof)
	if err := job.Join(); err != nil {
		t.Fatal("repeated successful resource Join changed result", err)
	}
}
