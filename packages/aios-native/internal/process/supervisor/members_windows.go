package supervisor

import (
	"errors"
	"fmt"
	"runtime"
	"sync"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

type memberIdentity struct {
	pid     uint32
	created uint64
}

const jobMessageNewProcess uint32 = 6 // JOB_OBJECT_MSG_NEW_PROCESS, WinBase.h.
type jobMembers struct {
	job, port   windows.Handle
	mu          sync.Mutex
	handles     map[memberIdentity]windows.Handle
	births      uint32
	err         error
	changed     chan struct{}
	done        chan struct{}
	closeOnce   sync.Once
	closeErr    error
	stopOnce    sync.Once
	stopErr     error
	startOnce   sync.Once
	portClosed  bool
	sealed      bool
	unavailable []HistoricalGap
	deferred    bool
}

func newJobMembers(job windows.Handle, deferDescendants bool) (*jobMembers, error) {
	port, err := windows.CreateIoCompletionPort(windows.InvalidHandle, 0, 0, 1)
	if err != nil {
		return nil, fmt.Errorf("create owned job completion port: %w", err)
	}
	association := struct {
		key  uintptr
		port windows.Handle
	}{1, port}
	var pinner runtime.Pinner
	pinner.Pin(&association)
	_, setErr := windows.SetInformationJobObject(job, windows.JobObjectAssociateCompletionPortInformation, uintptr(unsafe.Pointer(&association)), uint32(unsafe.Sizeof(association)))
	pinner.Unpin()
	if setErr != nil {
		windows.CloseHandle(port)
		return nil, fmt.Errorf("associate owned job completion port: %w", setErr)
	}
	members := &jobMembers{job: job, port: port, handles: map[memberIdentity]windows.Handle{}, changed: make(chan struct{}, 1), done: make(chan struct{}), deferred: deferDescendants}
	if !deferDescendants {
		members.start()
	}
	return members, nil
}

func (m *jobMembers) start() {
	m.startOnce.Do(func() { go m.observe() })
}

func (m *jobMembers) notice() {
	select {
	case m.changed <- struct{}{}:
	default:
	}
}
func (m *jobMembers) recordError(err error) {
	m.mu.Lock()
	m.err = errors.Join(m.err, err)
	m.mu.Unlock()
	m.notice()
}

func identifyMember(process windows.Handle) (memberIdentity, error) {
	pid, err := windows.GetProcessId(process)
	if err != nil {
		return memberIdentity{}, fmt.Errorf("identify owned job member: %w", err)
	}
	var created, exit, kernel, user windows.Filetime
	if err := windows.GetProcessTimes(process, &created, &exit, &kernel, &user); err != nil {
		return memberIdentity{}, fmt.Errorf("bind owned member creation: %w", err)
	}
	return memberIdentity{pid, uint64(created.HighDateTime)<<32 | uint64(created.LowDateTime)}, nil
}

func memberInJob(process, job windows.Handle) error {
	var belongs uint32
	check := windows.NewLazySystemDLL("kernel32.dll").NewProc("IsProcessInJob")
	var pinner runtime.Pinner
	pinner.Pin(&belongs)
	defer pinner.Unpin()
	ok, _, callErr := check.Call(uintptr(process), uintptr(job), uintptr(unsafe.Pointer(&belongs)))
	if ok == 0 {
		return fmt.Errorf("verify owned job membership: %w", callErr)
	}
	if belongs == 0 {
		return errors.New("new process membership not proven; no signal authority")
	}
	return nil
}

func (m *jobMembers) retain(process windows.Handle) error {
	key, err := identifyMember(process)
	if err != nil {
		return err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.sealed {
		return errors.New("owned member inventory already sealed")
	}
	if _, found := m.handles[key]; found {
		return nil
	}
	var retained windows.Handle
	if err := windows.DuplicateHandle(windows.CurrentProcess(), process, windows.CurrentProcess(), &retained, windows.SYNCHRONIZE|windows.PROCESS_QUERY_LIMITED_INFORMATION, false, 0); err != nil {
		return fmt.Errorf("retain owned member handle: %w", err)
	}
	m.handles[key] = retained
	m.notice()
	return nil
}

func (m *jobMembers) lookupFailure(pid uint32, err error) {
	// A real nonzero original-Job birth PID no longer exists. This is only a
	// coverage gap; successful cleanup still requires the complete Job barrier.
	if pid != 0 && errors.Is(err, windows.ERROR_INVALID_PARAMETER) {
		m.mu.Lock()
		m.unavailable = append(m.unavailable, HistoricalGap{PID: pid, ErrorCode: uint32(windows.ERROR_INVALID_PARAMETER)})
		m.mu.Unlock()
		m.notice()
		return
	}
	m.recordError(fmt.Errorf("retain newly owned process: %w", err))
}

func (m *jobMembers) observe() {
	defer close(m.done)
	for {
		var message uint32
		var key uintptr
		var process *windows.Overlapped
		err := windows.GetQueuedCompletionStatus(m.port, &message, &key, &process, windows.INFINITE)
		if err != nil {
			m.recordError(fmt.Errorf("observe owned job completion: %w", err))
			return
		}
		if key == 2 {
			return
		}
		if key != 1 {
			m.recordError(errors.New("unknown owned job completion key"))
			return
		}
		if message != jobMessageNewProcess {
			continue
		}
		pid := uint32(uintptr(unsafe.Pointer(process)))
		m.mu.Lock()
		m.births++
		known := false
		for identity := range m.handles {
			if identity.pid == pid {
				known = true
				break
			}
		}
		m.mu.Unlock()
		if !known && !m.deferred {
			handle, err := windows.OpenProcess(windows.SYNCHRONIZE|windows.PROCESS_QUERY_LIMITED_INFORMATION, false, pid)
			if err != nil {
				m.lookupFailure(pid, err)
			} else {
				if err := memberInJob(handle, m.job); err != nil {
					m.recordError(err)
				} else if err := m.retain(handle); err != nil {
					m.recordError(err)
				}
				if err := windows.CloseHandle(handle); err != nil {
					m.recordError(fmt.Errorf("close observed member handle: %w", err))
				}
			}
		}
		m.notice()
	}
}

type heldMember struct {
	identity memberIdentity
	handle   windows.Handle
}

// 原生查询只读取本 Job 的当前清单；历史通知的 PID 不作为当前身份授权。
func currentJobPIDs(job windows.Handle, query func(windows.Handle, []uintptr) (uint32, error)) ([]uint32, error) {
	const header = uint64(8)
	const maxBytes = uint64(64 << 20)
	width := uint64(unsafe.Sizeof(uintptr(0)))
	capacity := uint64(8)
	for attempt := 0; attempt < 24; attempt++ {
		size := header + capacity*width
		if size > maxBytes || size > uint64(^uint32(0)) || size > uint64(^uint(0)>>1) {
			return nil, errors.New("owned Job current PID inventory capacity exceeded")
		}
		buffer := make([]uintptr, int(header/width+capacity))
		pointer := unsafe.Pointer(&buffer[0])
		returned, err := query(job, buffer)
		if err != nil && !errors.Is(err, windows.ERROR_MORE_DATA) {
			return nil, fmt.Errorf("query original Job current processes: %w", err)
		}
		assigned := *(*uint32)(pointer)
		count := *(*uint32)(unsafe.Add(pointer, 4))
		if errors.Is(err, windows.ERROR_MORE_DATA) || (err == nil && assigned > count) {
			next := capacity * 2
			if uint64(assigned) > next {
				next = uint64(assigned)
			}
			if next <= capacity {
				return nil, errors.New("owned Job current PID capacity did not grow")
			}
			capacity = next
			continue
		}
		required := header + uint64(count)*width
		if assigned != count || uint64(count) > capacity || (returned != 0 && (uint64(returned) < required || uint64(returned) > size)) {
			return nil, errors.New("invalid original Job current PID list header")
		}
		pids := make([]uint32, 0, count)
		seen := make(map[uint32]bool, count)
		for _, value := range buffer[int(header/width) : int(header/width)+int(count)] {
			if value == 0 || uint64(value) > uint64(^uint32(0)) || seen[uint32(value)] {
				return nil, errors.New("invalid or duplicate original Job current PID")
			}
			pid := uint32(value)
			seen[pid] = true
			pids = append(pids, pid)
		}
		return pids, nil
	}
	return nil, errors.New("original Job current PID query did not converge")
}

// Go 持有类型化缓冲区跨越查询；只在最终原生调用边界转换地址。
func nativeCurrentJobPIDs(job windows.Handle, buffer []uintptr) (uint32, error) {
	var returned uint32
	size := uint32(len(buffer) * int(unsafe.Sizeof(uintptr(0))))
	var pinner runtime.Pinner
	var ptr uintptr
	if len(buffer) > 0 {
		pinner.Pin(&buffer[0])
		defer pinner.Unpin()
		ptr = uintptr(unsafe.Pointer(&buffer[0]))
	}
	err := windows.QueryInformationJobObject(job, windows.JobObjectBasicProcessIdList, ptr, size, &returned)
	return returned, err
}

func (m *jobMembers) retainCurrent(active, total uint32) error {
	pids, err := currentJobPIDs(m.job, nativeCurrentJobPIDs)
	if err != nil {
		return err
	}
	if uint64(len(pids)) < uint64(active) || uint64(len(pids)) > uint64(total) {
		return errors.New("original Job current PID list disagrees with frozen accounting")
	}
	var failures error
	for _, pid := range pids {
		handle, err := windows.OpenProcess(windows.SYNCHRONIZE|windows.PROCESS_QUERY_LIMITED_INFORMATION, false, pid)
		if err != nil {
			// 当前成员查询失败不是历史覆盖缺口，包含 error87 在内均保留为操作失败。
			failures = errors.Join(failures, fmt.Errorf("retain original Job current process: %w", err))
			continue
		}
		if err := memberInJob(handle, m.job); err != nil {
			failures = errors.Join(failures, err)
		} else {
			failures = errors.Join(failures, m.retain(handle))
		}
		if err := windows.CloseHandle(handle); err != nil {
			failures = errors.Join(failures, fmt.Errorf("close original Job current query handle: %w", err))
		}
	}
	return failures
}

func (m *jobMembers) seal(until time.Time) error {
	m.stopOnce.Do(func() {
		// 先消费真实原始通知，再排入结束标记；延迟模式只计历史，不按历史 PID 打开句柄。
		m.start()
		if err := windows.PostQueuedCompletionStatus(m.port, 0, 2, nil); err != nil {
			m.stopErr = fmt.Errorf("stop owned job observer: %w", err)
			m.stopErr = errors.Join(m.stopErr, windows.CloseHandle(m.port))
			m.portClosed = true
		}
		select {
		case <-m.done:
		case <-time.After(time.Until(until)):
			m.stopErr = errors.Join(m.stopErr, errors.New("owned job observer did not join"))
		}
	})
	return m.stopErr
}

func (m *jobMembers) snapshot(until time.Time) ([]heldMember, error) {
	stopErr := m.seal(until)
	m.mu.Lock()
	defer m.mu.Unlock()
	m.sealed = true
	handles := make([]heldMember, 0, len(m.handles))
	for identity, handle := range m.handles {
		handles = append(handles, heldMember{identity, handle})
	}
	return handles, errors.Join(stopErr, m.err)
}

func (m *jobMembers) close() error {
	m.closeOnce.Do(func() {
		m.closeErr = m.seal(time.Now().Add(5 * time.Second))
		select {
		case <-m.done:
		default:
			// Do not close resources that an unjoined observer may still use.
			return
		}
		m.mu.Lock()
		defer m.mu.Unlock()
		for _, handle := range m.handles {
			m.closeErr = errors.Join(m.closeErr, windows.CloseHandle(handle))
		}
		m.handles = nil
		if !m.portClosed {
			m.closeErr = errors.Join(m.closeErr, windows.CloseHandle(m.port))
		}
	})
	return m.closeErr
}
