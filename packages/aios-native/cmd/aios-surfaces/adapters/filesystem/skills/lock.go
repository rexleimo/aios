package skills

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

func (store Store) Acquire(ctx context.Context, root string) (func() error, error) {
	lock := filepath.Join(root, ".aios", ".locks", "native-skills-sync.lock")
	if err := os.MkdirAll(filepath.Dir(lock), 0755); err != nil {
		return nil, err
	}
	start := time.Now()
	waiting := false
	for {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		handle, err := os.OpenFile(lock, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0644)
		if err == nil {
			host, _ := os.Hostname()
			payload := struct {
				SchemaVersion int      `json:"schemaVersion"`
				PID           int      `json:"pid"`
				Host          string   `json:"host"`
				CWD           string   `json:"cwd"`
				Argv          []string `json:"argv"`
				StartedAt     string   `json:"startedAt"`
			}{1, os.Getpid(), host, store.CWD, os.Args[1:], time.Now().UTC().Format("2006-01-02T15:04:05.000Z")}
			raw, encodeErr := json.MarshalIndent(payload, "", "  ")
			if encodeErr == nil {
				_, encodeErr = handle.Write(append(raw, '\n'))
			}
			closeErr := handle.Close()
			if err := errors.Join(encodeErr, closeErr); err != nil {
				return nil, err
			}
			return func() error {
				err := os.Remove(lock)
				if errors.Is(err, os.ErrNotExist) {
					return nil
				}
				return err
			}, nil
		}
		if !errors.Is(err, os.ErrExist) {
			return nil, err
		}
		info, statErr := os.Stat(lock)
		if errors.Is(statErr, os.ErrNotExist) {
			continue
		}
		if statErr != nil {
			return nil, statErr
		}
		if time.Since(info.ModTime()) > 10*time.Minute {
			if err := os.Remove(lock); err != nil && !errors.Is(err, os.ErrNotExist) {
				return nil, err
			}
			if store.IO != nil {
				_, _ = fmt.Fprintf(store.IO, "[warn] removed stale sync lock: %s\n", lock)
			}
			continue
		}
		relative, _ := filepath.Rel(root, lock)
		if time.Since(start) >= 45*time.Second {
			ownerSummary := "owner=unknown"
			raw, readErr := os.ReadFile(lock)
			if readErr == nil {
				var owner struct {
					PID             any `json:"pid"`
					Host, StartedAt string
				}
				if json.Unmarshal(raw, &owner) == nil {
					ownerSummary = fmt.Sprintf("pid=%v host=%s startedAt=%s", owner.PID, owner.Host, owner.StartedAt)
				}
			}
			return nil, fmt.Errorf("[lock timeout] sync lock busy: %s (%s)", relative, ownerSummary)
		}
		if !waiting {
			waiting = true
			if store.IO != nil {
				_, _ = fmt.Fprintf(store.IO, "[wait] sync lock busy: %s\n", relative)
			}
		}
		timer := time.NewTimer(150 * time.Millisecond)
		select {
		case <-ctx.Done():
			timer.Stop()
			return nil, ctx.Err()
		case <-timer.C:
		}
	}
}
