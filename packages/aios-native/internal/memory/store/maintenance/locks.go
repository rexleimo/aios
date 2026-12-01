package maintenance

import (
	"context"
	"crypto/rand"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/rexleimo/aios/packages/aios-native/internal/contextdb/query/value"
	"github.com/rexleimo/aios/packages/aios-native/internal/memory/store"
	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
)

type Lock struct {
	Name       string  `json:"name"`
	Path       string  `json:"path"`
	PID        float64 `json:"pid"`
	AcquiredAt string  `json:"acquiredAt"`
	Active     *bool   `json:"active"`
	Stale      bool    `json:"stale"`
	Malformed  bool    `json:"malformed"`
}
type LockInspection struct {
	LocksDir string `json:"locksDir"`
	Locks    []Lock `json:"locks"`
}
type Recovery struct {
	Name           string   `json:"name"`
	Path           string   `json:"path"`
	Status         string   `json:"status"`
	Reason         string   `json:"reason,omitempty"`
	PID            *float64 `json:"pid,omitempty"`
	QuarantinePath string   `json:"quarantinePath,omitempty"`
}

// Eligibility remains in the full JavaScript Number domain. OS adapters check
// their narrower signal-zero PID domain before any integer conversion.
func eligiblePID(pid float64) bool { return value.Finite(pid) && pid > 0 && math.Trunc(pid) == pid }

func inspectLocks(ctx context.Context, s *store.Store) (LockInspection, error) {
	out := LockInspection{LocksDir: filepath.Join(s.MemoRoot, ".locks"), Locks: []Lock{}}
	entries, err := optionalDirectoryEntries(out.LocksDir)
	if err != nil {
		return out, err
	}
	for _, entry := range entries {
		if !entry.Type().IsRegular() || !strings.HasSuffix(entry.Name(), ".lock") {
			continue
		}
		if err = ctx.Err(); err != nil {
			return out, err
		}
		lock := Lock{Name: strings.TrimSuffix(entry.Name(), ".lock"), Path: filepath.Join(out.LocksDir, entry.Name())}
		raw, err := os.ReadFile(lock.Path)
		var fields any
		if err == nil {
			fields, err = text16.Decode(raw)
		}
		lock.Malformed = err != nil
		metadata := value.Object(fields)
		pid := value.Number(value.Field(metadata, "pid"))
		if eligiblePID(pid) {
			lock.PID = pid
		}
		lock.AcquiredAt = value.String(value.Or(metadata["acquiredAt"], ""))
		if !lock.Malformed {
			active := eligiblePID(pid) && processIsAlive(pid)
			lock.Active = &active
			lock.Stale = !active
		}
		out.Locks = append(out.Locks, lock)
	}
	return out, nil
}

var quarantineRename = os.Rename

func recoverStaleLock(ctx context.Context, s *store.Store, name string) (result Recovery, err error) {
	file := filepath.Join(s.MemoRoot, ".locks", name+".lock")
	result = Recovery{Name: name, Path: file, Status: "skipped"}
	if err = ctx.Err(); err != nil {
		return result, err
	}
	if err = os.MkdirAll(filepath.Dir(file), 0755); err != nil {
		return result, err
	}
	guard := file + ".repair"
	f, err := os.OpenFile(guard, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0644)
	busy := os.IsExist(err)
	if err != nil && !busy {
		// Windows exclusive open can report access-denied for directory guards,
		// including junctions. Follow the target type to classify contention;
		// neither the existing guard nor its target belongs to our cleanup.
		info, statErr := os.Stat(guard)
		busy = statErr == nil && info.IsDir()
	}
	if busy {
		result.Reason = "recovery_in_progress"
		return result, nil
	}
	if err != nil {
		return result, err
	}
	defer func() {
		if cleanup := os.Remove(guard); cleanup != nil && !os.IsNotExist(cleanup) && err == nil {
			err = cleanup
		}
	}()
	raw, err := text16.Marshal(struct {
		PID        int    `json:"pid"`
		AcquiredAt string `json:"acquiredAt"`
	}{os.Getpid(), nowISO()})
	if err == nil {
		_, err = f.Write(append(raw, '\n'))
	}
	closed := f.Close()
	if err != nil {
		return result, err
	}
	if closed != nil {
		return result, closed
	}
	raw, err = os.ReadFile(file)
	if os.IsNotExist(err) {
		result.Reason = "missing"
		return result, nil
	}
	var metadata any
	if err == nil {
		metadata, err = text16.Decode(raw)
	}
	if err != nil {
		result.Reason = "malformed"
		return result, nil
	}
	pid := value.Number(value.Field(value.Object(metadata), "pid"))
	if !eligiblePID(pid) {
		result.Reason = "invalid_pid"
		return result, nil
	}
	if processIsAlive(pid) {
		result.Reason = "owner_active"
		result.PID = &pid
		return result, nil
	}
	dir := filepath.Join(filepath.Dir(file), ".quarantine")
	if err = os.MkdirAll(dir, 0755); err != nil {
		if info, stat := os.Stat(dir); stat == nil && !info.IsDir() {
			return result, fmt.Errorf("EEXIST: file already exists, mkdir '%s'", dir)
		}
		return result, err
	}
	var uuid [16]byte
	if _, err = rand.Read(uuid[:]); err != nil {
		return result, err
	}
	uuid[6] = (uuid[6] & 15) | 64
	uuid[8] = (uuid[8] & 63) | 128
	quarantine := filepath.Join(dir, fmt.Sprintf("%s.%d.%x-%x-%x-%x-%x.stale", filepath.Base(file), time.Now().UnixMilli(), uuid[:4], uuid[4:6], uuid[6:8], uuid[8:10], uuid[10:]))
	if err = quarantineRename(file, quarantine); os.IsNotExist(err) {
		result.Reason = "changed"
		return result, nil
	} else if err != nil {
		return result, err
	}
	result.Status, result.PID, result.QuarantinePath = "recovered", &pid, quarantine
	return result, nil
}
