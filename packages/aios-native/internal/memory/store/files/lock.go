package files

import (
	"context"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"sync"
	"time"

	"github.com/google/uuid"
	lockfile "github.com/rexleimo/aios/packages/aios-native/internal/filelock"
	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
)

type LockOptions struct {
	Path          string
	Timeout, Poll time.Duration
}
type LockError struct {
	Code, Message, LockPath string
	TimeoutMs               int64
}

type localTurn struct {
	token chan struct{}
	users int
}

var localTurns = struct {
	sync.Mutex
	paths map[string]*localTurn
}{paths: make(map[string]*localTurn)}

// QueueTurn prevents same-process contenders from hammering one filesystem lock.
// The OS lock remains authoritative. Time already spent in this queue counts
// against the caller's original timeout; cancellation never removes a lock file.
func QueueTurn(ctx context.Context, path string, started time.Time, timeout time.Duration) (func(), bool, error) {
	localTurns.Lock()
	turn := localTurns.paths[path]
	if turn == nil {
		turn = &localTurn{token: make(chan struct{}, 1)}
		turn.token <- struct{}{}
		localTurns.paths[path] = turn
	}
	turn.users++
	localTurns.Unlock()
	drop := func() {
		localTurns.Lock()
		turn.users--
		if turn.users == 0 {
			delete(localTurns.paths, path)
		}
		localTurns.Unlock()
	}
	release := func() { turn.token <- struct{}{}; drop() }
	if err := ctx.Err(); err != nil {
		drop()
		return nil, false, err
	}
	select {
	case <-turn.token:
		return release, true, nil
	default:
	}
	remaining := timeout - time.Since(started)
	if remaining <= 0 {
		drop()
		return nil, false, nil
	}
	timer := time.NewTimer(remaining)
	defer timer.Stop()
	select {
	case <-turn.token:
		return release, true, nil
	case <-ctx.Done():
		drop()
		return nil, false, ctx.Err()
	case <-timer.C:
		drop()
		return nil, false, nil
	}
}

// ResolveLockOptions owns source timeout/poll coercion for both native callers
// and the public protocol. The defaults retain an existing Store's settings.
func ResolveLockOptions(defaults LockOptions, timeoutMs, pollMs any) LockOptions {
	if _, missing := timeoutMs.(text16.Undefined); !missing {
		n := text16.JSNumber(timeoutMs)
		if !math.IsNaN(n) && !math.IsInf(n, 0) {
			defaults.Timeout = milliseconds(math.Max(0, math.Floor(n)))
		}
	}
	if _, missing := pollMs.(text16.Undefined); !missing {
		prefix := positiveIntegerPrefix.FindString(text16.TrimSpace(text16.JSString(pollMs)))
		n, err := strconv.ParseFloat(prefix, 64)
		if err == nil && n > 0 && !math.IsInf(n, 0) {
			defaults.Poll = milliseconds(n)
		}
	}
	return defaults
}

func milliseconds(n float64) time.Duration {
	if n >= float64(math.MaxInt64/int64(time.Millisecond)) {
		return time.Duration(math.MaxInt64)
	}
	return time.Duration(n) * time.Millisecond
}

func (e *LockError) Error() string { return e.Message }

var lockName = regexp.MustCompile(`^[a-z0-9][a-z0-9-]*$`)
var positiveIntegerPrefix = regexp.MustCompile(`^[+-]?\d+`)

func CanonicalLockOptions(root string, raw any, defaults LockOptions) LockOptions {
	defaults.Path = filepath.Join(root, ".locks", "canonical-events.lock")
	property := func(key string) any {
		if object, ok := raw.(*text16.Object); ok {
			if value, exists := object.Get(key); exists {
				return value
			}
		}
		if fields, ok := raw.(map[string]any); ok {
			if value, exists := fields[key]; exists {
				return value
			}
		}
		return text16.Undefined{}
	}
	return ResolveLockOptions(defaults, property("timeoutMs"), property("pollMs"))
}

func LockPath(root, name string) (string, error) {
	name = text16.TrimSpace(name)
	if !lockName.MatchString(name) {
		return "", fmt.Errorf("memo root lock name must contain only lowercase letters, digits, and hyphens")
	}
	return filepath.Join(root, ".locks", name+".lock"), nil
}
func WithLock(ctx context.Context, options LockOptions, task func() error) error {
	file := options.Path
	if err := EnsureParent(file); err != nil {
		return err
	}
	id, err := uuid.NewRandom()
	if err != nil {
		return err
	}
	ownerID := id.String()
	started := time.Now()
	metadata, err := text16.Stringify(struct {
		SchemaVersion int    `json:"schemaVersion"`
		LockID        string `json:"lockId"`
		PID           int    `json:"pid"`
		AcquiredAt    string `json:"acquiredAt"`
	}{1, ownerID, os.Getpid(), time.Now().UTC().Format("2006-01-02T15:04:05.000Z")})
	if err != nil {
		return err
	}
	release, admitted, err := QueueTurn(ctx, file, started, options.Timeout)
	if err != nil {
		return err
	}
	if !admitted {
		return &LockError{Code: "AIOS_MEMO_STORAGE_LOCK_TIMEOUT", Message: fmt.Sprintf("memo root lock timed out after %dms: %s", options.Timeout.Milliseconds(), file), LockPath: file, TimeoutMs: options.Timeout.Milliseconds()}
	}
	defer release()
	for {
		if err = ctx.Err(); err != nil {
			return err
		}
		f, openErr := lockfile.Create(file)
		if openErr == nil {
			_, err = f.Write(append(metadata, '\n'))
			closed := f.Close()
			if err != nil {
				_ = os.Remove(file)
				return err
			}
			if closed != nil {
				_ = os.Remove(file)
				return closed
			}
			break
		}
		if !lockfile.Busy(openErr) {
			return openErr
		}
		if time.Since(started) >= options.Timeout {
			return &LockError{Code: "AIOS_MEMO_STORAGE_LOCK_TIMEOUT", Message: fmt.Sprintf("memo root lock timed out after %dms: %s", options.Timeout.Milliseconds(), file), LockPath: file, TimeoutMs: options.Timeout.Milliseconds()}
		}
		wait := options.Poll
		if left := options.Timeout - time.Since(started); wait > left {
			wait = left
		}
		timer := time.NewTimer(wait)
		select {
		case <-ctx.Done():
			timer.Stop()
			return ctx.Err()
		case <-timer.C:
		}
	}
	defer func() {
		raw, readErr := os.ReadFile(file)
		if readErr != nil {
			return
		}
		value, parseErr := text16.DecodeOrdered(raw)
		if parseErr != nil {
			return
		}
		if object, ok := value.(*text16.Object); ok {
			owner, _ := object.Get("lockId")
			if owner == ownerID {
				_ = os.Remove(file)
			}
		}
	}()
	if err = ctx.Err(); err != nil {
		return err
	}
	return task()
}
