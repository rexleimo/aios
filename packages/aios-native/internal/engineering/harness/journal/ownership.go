package journal

import (
	"math"
	"os"
	"path/filepath"
	"sync"
	"time"
)

type Owner struct {
	PID       int    `json:"pid"`
	Claimed   string `json:"processStartedAt"`
	Heartbeat string `json:"heartbeatAt"`
}
type Identity struct {
	Exists             bool
	Known              bool
	Started            *float64
	CreationID, BootID string
}
type Lease struct {
	Verdict string `json:"verdict"`
	PID     *int   `json:"pid"`
	Detail  string `json:"detail"`
}

// LegacyLease is a compatibility observation only. It never grants OS authority.
func LegacyLease(o Owner, self int, probe Identity) Lease {
	if o.PID <= 0 {
		return Lease{"invalid", nil, "owner record has no usable pid"}
	}
	pid := o.PID
	if !probe.Known {
		return Lease{"unprovable", &pid, "liveness unprovable"}
	}
	if !probe.Exists {
		return Lease{"dead", &pid, "liveness=ESRCH"}
	}
	if o.PID == self {
		return Lease{"self", &pid, "lease is held by this very process"}
	}
	claimed, err := time.Parse(time.RFC3339Nano, o.Claimed)
	if err != nil {
		return Lease{"unprovable", &pid, "lease has no parsable processStartedAt"}
	}
	if probe.Started == nil || math.IsNaN(*probe.Started) || math.IsInf(*probe.Started, 0) {
		return Lease{"unprovable", &pid, "start-time unprovable"}
	}
	if *probe.Started > float64(claimed.UnixMilli())+5000 {
		return Lease{"recycled", &pid, "process start is later than claim"}
	}
	return Lease{"ours", &pid, "start <= claim"}
}

type RunProof struct {
	Nonce, CreationID, BootID                                  string
	Owned, TreeGone, ReadersJoined, InputJoined, WaitersJoined bool
}

// ReplayAllowed cannot grant authority from legacy fields, even when complete.
// Deprecated: actual replay uses a sealed live-owner permit through state.GuardReplay.
func ReplayAllowed(RunProof) bool { return false }

// SessionOwner is the source-compatible journal heartbeat, not an exclusive
// process lease. Only this live handle can stop its ticker. Neither persisted PID
// nor timestamp is used to signal or prove the cleanup of any OS process.
type SessionOwner struct {
	store Store
	owner Owner
	stop  chan struct{}
	done  chan struct{}
	once  sync.Once
}

func ClaimSessionOwner(store Store, heartbeat time.Duration) (*SessionOwner, error) {
	if store.SessionDir == "" || store.Session == "" {
		return nil, nil
	}
	owner := Owner{PID: os.Getpid(), Claimed: store.now(), Heartbeat: store.now()}
	write := func(heartbeat string) error {
		return store.Write("owner.json", map[string]any{"schemaVersion": 1, "kind": "session-owner", "pid": owner.PID, "processStartedAt": owner.Claimed, "heartbeatAt": heartbeat})
	}
	if err := write(owner.Heartbeat); err != nil {
		return nil, err
	}
	lease := &SessionOwner{store: store, owner: owner, stop: make(chan struct{}), done: make(chan struct{})}
	if heartbeat <= 0 {
		heartbeat = 30 * time.Second
	}
	heartbeat = max(time.Second, heartbeat)
	go func() {
		defer close(lease.done)
		ticker := time.NewTicker(heartbeat)
		defer ticker.Stop()
		for {
			select {
			case <-lease.stop:
				return
			case <-ticker.C:
				_ = write(store.now())
			}
		}
	}()
	return lease, nil
}

func (l *SessionOwner) Stop() error {
	if l == nil {
		return nil
	}
	l.once.Do(func() {
		close(l.stop)
		<-l.done
		current, err := l.store.Read("owner.json")
		if err != nil || current == nil {
			return
		}
		pid, ok := current["pid"].(float64)
		if ok && int(pid) == l.owner.PID && current["processStartedAt"] == l.owner.Claimed {
			_ = os.Remove(filepath.Join(l.store.Dir(), "owner.json"))
		}
	})
	return nil
}
