//go:build windows

package supervisor

import (
	"errors"
	"fmt"
	"os"
	"runtime"
	"sync"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

// Job retains the only Windows tree authority from gated creation to joining.
type Job struct {
	mu       sync.Mutex
	handle   windows.Handle
	members  *jobMembers
	settling bool
	joinOnce sync.Once
	joinErr  error
	proof    *JobProof
	closeErr error
	closed   bool
}

func NewJob() (*Job, error) {
	return newJob(false)
}

// NewJobWithDeferredDescendantObservation keeps original Job containment and
// direct-target retention, acquiring current descendant HANDLEs after Job freeze.
func NewJobWithDeferredDescendantObservation() (*Job, error) {
	return newJob(true)
}

func newJob(deferDescendants bool) (*Job, error) {
	handle, err := windows.CreateJobObject(nil, nil)
	if err != nil {
		return nil, fmt.Errorf("create process job: %w", err)
	}
	job := &Job{handle: handle}
	var limits windows.JOBOBJECT_EXTENDED_LIMIT_INFORMATION
	limits.BasicLimitInformation.LimitFlags = windows.JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE
	var pinner runtime.Pinner
	pinner.Pin(&limits)
	_, setErr := windows.SetInformationJobObject(handle, windows.JobObjectExtendedLimitInformation, uintptr(unsafe.Pointer(&limits)), uint32(unsafe.Sizeof(limits)))
	pinner.Unpin()
	if setErr != nil {
		job.Close()
		return nil, fmt.Errorf("configure process job: %w", setErr)
	}
	job.members, err = newJobMembers(handle, deferDescendants)
	if err != nil {
		job.Close()
		return nil, err
	}
	return job, nil
}
func (job *Job) Assign(process windows.Handle) error {
	job.mu.Lock()
	defer job.mu.Unlock()
	if job.handle == 0 || job.settling {
		return errors.New("process job is already settling")
	}
	if err := windows.AssignProcessToJobObject(job.handle, process); err != nil {
		job.members.recordError(fmt.Errorf("assign owned job process: %w", err))
		return err
	}
	err := job.members.retain(process)
	if err != nil {
		job.members.recordError(err)
	}
	return err
}
func (job *Job) Close() {
	job.mu.Lock()
	defer job.mu.Unlock()
	if job.handle != 0 {
		job.closeErr = windows.CloseHandle(job.handle)
		job.closed = job.closeErr == nil
		job.handle = 0
		if job.members != nil {
			job.closeErr = errors.Join(job.closeErr, job.members.close())
		}
	}
}

func (job *Job) CloseError() error {
	job.mu.Lock()
	defer job.mu.Unlock()
	return job.closeErr
}
func (job *Job) Terminate() error {
	return job.Join()
}

// Retain handles from this Job before termination; no signal targets a scanned
// PID. Job accounting plus signaled handles form the completion barrier.
func (job *Job) Join() error {
	job.joinOnce.Do(func() {
		proof, err := job.join()
		job.joinErr = err
		if job.members != nil {
			job.joinErr = errors.Join(job.joinErr, job.members.close())
		}
		proof.ResourceClean = job.joinErr == nil
		job.mu.Lock()
		job.proof = proof
		job.mu.Unlock()
	})
	return job.joinErr
}

// Proof returns a copy of the original Job's completed resource/coverage facts.
// No proof is published until Join has also joined/closed its observer resources.
func (job *Job) Proof() *JobProof {
	job.mu.Lock()
	defer job.mu.Unlock()
	if job.proof == nil {
		return nil
	}
	proof := job.proof.Snapshot()
	proof.JobClosed = job.closed
	proof.ResourceClean = proof.ResourceClean && job.closeErr == nil
	return proof
}

type jobAccounting struct {
	User, Kernel, PeriodUser, PeriodKernel int64
	Faults, Total, Active, Terminated      uint32
}

// accounting pins info with runtime.Pinner before converting &info to uintptr:
// Windows receives the buffer as uintptr, which Go's stack copier cannot relocate.
// Without pinning, a stack copy between conversion and the kernel call leaves
// the kernel writing into the stale stack copy while accounting reads an untouched
// local zero struct, which surfaced as "owned job membership changed after freeze".
func accounting(handle windows.Handle) (jobAccounting, error) {
	var info jobAccounting
	var pinner runtime.Pinner
	pinner.Pin(&info)
	defer pinner.Unpin()
	err := windows.QueryInformationJobObject(handle, windows.JobObjectBasicAccountingInformation, uintptr(unsafe.Pointer(&info)), uint32(unsafe.Sizeof(info)), nil)
	return info, err
}

func (job *Job) join() (*JobProof, error) {
	proof := &JobProof{Authority: "original-windows-job", HistoricalCoverage: "unknown", UnavailableHistorical: []HistoricalGap{}}
	proof.ObservationPhase = ObserveLive
	if job.members.deferred {
		proof.ObservationPhase = ObserveDeferred
	}
	job.mu.Lock()
	job.settling = true
	handle := job.handle
	job.mu.Unlock()
	if handle == 0 {
		return proof, os.ErrProcessDone
	}
	until := time.Now().Add(5 * time.Second)
	freezeErr := freezeJob(handle)
	info, queryErr := accounting(handle)
	proof.Frozen = freezeErr == nil
	proof.AccountingObserved = queryErr == nil
	proof.TotalProcesses = info.Total
	var currentErr error
	if job.members.deferred && freezeErr == nil && queryErr == nil {
		proof.ObservationPhase = ObserveFrozenCurrent
		currentErr = job.members.retainCurrent(info.Active, info.Total)
	}
	handles, snapshotErr := job.members.snapshot(until)
	inventoryErr := errors.Join(currentErr, snapshotErr)
	select {
	case <-job.members.done:
		proof.InventorySealed = true
	default:
	}
	job.members.mu.Lock()
	proof.BirthNotifications = job.members.births
	proof.UnavailableHistorical = append(proof.UnavailableHistorical, job.members.unavailable...)
	job.members.mu.Unlock()
	proof.HeldHandles = uint32(len(handles))
	if queryErr == nil {
		proof.HistoricalCoverage = "partial"
		if proof.HeldHandles == info.Total {
			proof.HistoricalCoverage = "complete"
		}
		if job.members.deferred && proof.HeldHandles <= info.Total {
			proof.UnobservedHistorical = info.Total - proof.HeldHandles
		}
		if proof.HeldHandles > info.Total || proof.BirthNotifications > info.Total {
			inventoryErr = errors.Join(inventoryErr, errors.New("owned Job inventory exceeds original accounting"))
		}
	}
	valid := make([]bool, len(handles))
	for i, member := range handles {
		identity, err := identifyMember(member.handle)
		if err == nil && identity != member.identity {
			err = errors.New("retained owned member identity changed")
		}
		if err == nil {
			err = memberInJob(member.handle, handle)
		}
		if err != nil {
			inventoryErr = errors.Join(inventoryErr, err)
		} else {
			valid[i] = true
			proof.VerifiedHeldHandles++
		}
	}
	if proof.VerifiedHeldHandles != proof.HeldHandles {
		proof.HistoricalCoverage = "unknown"
	}
	// Historical HANDLE coverage may be partial; operational/held-handle errors
	// remain fatal even when original Job accounting subsequently reaches zero.
	terminateErr := windows.TerminateJobObject(handle, 1)
	err := errors.Join(freezeErr, queryErr, inventoryErr, terminateErr)
	for i, member := range handles {
		remaining := time.Until(until)
		if remaining <= 0 {
			return proof, errors.Join(err, errors.New("owned job handle join deadline"))
		}
		waitMillis := uint32(remaining/time.Millisecond) + 1
		if !valid[i] {
			waitMillis = 0 // Never wait on an unverified foreign identity to exit.
		}
		state, waitErr := windows.WaitForSingleObject(member.handle, waitMillis)
		if waitErr != nil || state != windows.WAIT_OBJECT_0 {
			err = errors.Join(err, waitErr, errors.New("owned job process did not signal termination"))
		} else if valid[i] {
			proof.SignaledHeldHandles++
		}
	}
	for {
		final, queryErr := accounting(handle)
		if queryErr != nil {
			return proof, errors.Join(err, queryErr)
		}
		proof.FinalTotalProcesses, proof.FinalActiveProcesses = final.Total, final.Active
		proof.FinalAccountingObserved = true
		if final.Active == 0 {
			proof.MembershipStable = proof.AccountingObserved && final.Total == info.Total && freezeErr == nil
			if !proof.MembershipStable {
				return proof, errors.Join(err, errors.New("owned job membership changed after freeze"))
			}
			return proof, err
		}
		if time.Now().After(until) {
			return proof, errors.Join(err, errors.New("owned job still has active processes"))
		}
		time.Sleep(time.Millisecond)
	}
}

// Native JobObjectFreezeInformation (phnt ntpsapi.h) suspends the complete
// hierarchy before its closed membership inventory is joined. Unsupported
// kernels fail explicitly; they never fall back to an accounting-only proof.
func freezeJob(handle windows.Handle) error {
	info := struct {
		Flags        uint32
		Freeze, Swap byte
		Reserved     [2]byte
		High, Low    uint32
	}{Flags: 1, Freeze: 1}
	var pinner runtime.Pinner
	pinner.Pin(&info)
	defer pinner.Unpin()
	set := windows.NewLazySystemDLL("ntdll.dll").NewProc("NtSetInformationJobObject")
	if err := set.Find(); err != nil {
		return fmt.Errorf("resolve owned job freeze: %w", err)
	}
	status, _, _ := set.Call(uintptr(handle), 18, uintptr(unsafe.Pointer(&info)), unsafe.Sizeof(info))
	if uint32(status)&0x80000000 != 0 {
		return fmt.Errorf("freeze owned job: %w", windows.NTStatus(status))
	}
	return nil
}

// A suspended, newly created target cannot fork before it belongs to this Job.
// The outer Job still owns the worker and every nested member on cancellation.
func (job *Job) ResumeTarget(pid int) error {
	handle, err := windows.OpenProcess(windows.PROCESS_SET_QUOTA|windows.PROCESS_TERMINATE|windows.PROCESS_SUSPEND_RESUME|windows.SYNCHRONIZE|windows.PROCESS_QUERY_LIMITED_INFORMATION, false, uint32(pid))
	if err != nil {
		return fmt.Errorf("retain suspended process target: %w", err)
	}
	defer windows.CloseHandle(handle)
	if err := job.Assign(handle); err != nil {
		return fmt.Errorf("assign process target job: %w", err)
	}
	resume := windows.NewLazySystemDLL("ntdll.dll").NewProc("NtResumeProcess")
	if err := resume.Find(); err != nil {
		return fmt.Errorf("resolve process resume: %w", err)
	}
	status, _, _ := resume.Call(uintptr(handle))
	if uint32(status) != 0 {
		return fmt.Errorf("resume process target: %w", windows.NTStatus(status))
	}
	return nil
}
