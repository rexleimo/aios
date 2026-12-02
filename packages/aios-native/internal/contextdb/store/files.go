package store

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	randv2 "math/rand/v2"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/rexleimo/aios/packages/aios-native/internal/contextdb"
	lockfile "github.com/rexleimo/aios/packages/aios-native/internal/filelock"
	"github.com/rexleimo/aios/packages/aios-native/internal/memory/store/files"
)

func exists(path string) bool { _, err := os.Stat(path); return err == nil }
func readJSONBytes(path string) ([]byte, error) {
	return os.ReadFile(path)
}
func ReadJSON(path string) (contextdb.Record, error) {
	raw, err := readJSONBytes(path)
	if err != nil {
		return nil, err
	}
	var row contextdb.Record
	err = json.Unmarshal(raw, &row)
	return row, err
}
func ReadJSONL(path string) ([]contextdb.Record, error) {
	raw, err := readJSONBytes(path)
	if errors.Is(err, os.ErrNotExist) {
		return []contextdb.Record{}, nil
	}
	if err != nil {
		return nil, err
	}
	rows := []contextdb.Record{}
	for _, line := range strings.Split(string(raw), "\n") {
		line = trim(line)
		if line == "" {
			continue
		}
		var row contextdb.Record
		if json.Unmarshal([]byte(line), &row) == nil {
			rows = append(rows, row)
		}
	}
	return rows, nil
}
func readLastJSONL(path string) (contextdb.Record, error) {
	raw, err := readJSONBytes(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	lines := strings.Split(string(raw), "\n")
	for i := len(lines) - 1; i >= 0; i-- {
		line := trim(lines[i])
		if line == "" {
			continue
		}
		var row contextdb.Record
		err = json.Unmarshal([]byte(line), &row)
		return row, err
	}
	return nil, nil
}
func jsonBytes(value any, pretty bool) ([]byte, error) {
	var data []byte
	var err error
	if pretty {
		data, err = json.MarshalIndent(value, "", "  ")
	} else {
		data, err = json.Marshal(value)
	}
	if err != nil {
		return nil, err
	}
	return append(data, '\n'), nil
}
func writeAtomic(path, content string) error {
	f, err := os.CreateTemp(filepath.Dir(path), ".contextdb-*.tmp")
	if err != nil {
		return err
	}
	name := f.Name()
	defer os.Remove(name)
	_, err = f.WriteString(content)
	closeErr := f.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	return os.Rename(name, path)
}
func writeJSON(path string, value any) error {
	data, err := jsonBytes(value, true)
	if err != nil {
		return err
	}
	return writeAtomic(path, string(data))
}
func appendJSON(path string, value any) error {
	data, err := jsonBytes(value, false)
	if err != nil {
		return err
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0644)
	if err != nil {
		return err
	}
	_, err = f.Write(data)
	closeErr := f.Close()
	if err != nil {
		return err
	}
	return closeErr
}
func ensureFile(path, content string) error {
	if exists(path) {
		return nil
	}
	return os.WriteFile(path, []byte(content), 0644)
}
func randomSuffix() (string, error) {
	var b [4]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	return hex.EncodeToString(b[:]), nil
}

func (s *Store) withSessionLock(ctx context.Context, id string, task func() error) error {
	path := filepath.Join(s.SessionPaths(id).Dir, ".session.lock")
	started := time.Now()
	release, admitted, err := files.QueueTurn(ctx, path, started, s.lockTimeout)
	if err != nil {
		return err
	}
	if !admitted {
		return fmt.Errorf("Session lock timeout for %s", path)
	}
	defer release()
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		// Only the shared exclusive-creation primitive is reused. ContextDB owns the empty
		// lock's live handle until task completion, exactly as the TS store does.
		handle, err := lockfile.Create(path)
		if err == nil {
			defer func() { _ = handle.Close(); _ = os.Remove(path) }()
			if err = ctx.Err(); err != nil {
				return err
			}
			return task()
		}
		if !lockfile.Busy(err) {
			return err
		}
		if time.Since(started) > s.lockTimeout {
			return fmt.Errorf("Session lock timeout for %s", path)
		}
		delay := time.Duration(25+randv2.IntN(100)) * time.Millisecond
		if remaining := s.lockTimeout - time.Since(started); delay > remaining {
			delay = remaining
		}
		if delay < 0 {
			delay = 0
		}
		timer := time.NewTimer(delay)
		select {
		case <-ctx.Done():
			timer.Stop()
			return ctx.Err()
		case <-timer.C:
		}
	}
}

func (s *Store) ReadSessionEvents(ctx context.Context, id string) ([]contextdb.Record, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return ReadJSONL(s.SessionPaths(id).Events)
}
func (s *Store) ReadSessionCheckpoints(ctx context.Context, id string) ([]contextdb.Record, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return ReadJSONL(s.SessionPaths(id).Checkpoints)
}

// EnsureEventAppendSession is the source's opt-in legacy hindsight prerequisite.
// It creates events before reading history, and never repairs an existing state.
// AddEvent keeps its existing contract; this method adds no implicit admission.
func (s *Store) EnsureEventAppendSession(ctx context.Context, id string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	paths := s.SessionPaths(id)
	if err := os.MkdirAll(paths.Dir, 0755); err != nil {
		return err
	}
	if err := ensureFile(paths.Events, ""); err != nil {
		return err
	}
	if exists(paths.State) {
		return nil
	}
	last := func(file string) (map[string]any, error) {
		raw, err := readJSONBytes(file)
		if errors.Is(err, os.ErrNotExist) {
			return nil, nil
		}
		if err != nil {
			return nil, err
		}
		lines := strings.Split(string(raw), "\n")
		for index := len(lines) - 1; index >= 0; index-- {
			line := strings.TrimSpace(lines[index])
			if line == "" {
				continue
			}
			var decoded any
			if err := json.Unmarshal([]byte(line), &decoded); err != nil {
				return nil, err
			}
			row, _ := decoded.(map[string]any)
			return row, nil
		}
		return nil, nil
	}
	event, err := last(paths.Events)
	if err != nil {
		return err
	}
	checkpoint, err := last(paths.Checkpoints)
	if err != nil {
		return err
	}
	seq := func(row map[string]any) float64 {
		n, ok := number(row["seq"])
		if !ok {
			return 0
		}
		return math.Max(0, math.Floor(n))
	}
	stamp := func(row map[string]any) string {
		if row == nil || row["ts"] == nil {
			return ""
		}
		return strings.TrimSpace(stringValue(row["ts"]))
	}
	state := map[string]any{
		"lastEventSeq":      seq(event),
		"lastEventAt":       stamp(event),
		"lastCheckpointSeq": seq(checkpoint),
		"lastCheckpointAt":  stamp(checkpoint),
		"updatedAt":         s.iso(),
	}
	raw, err := json.MarshalIndent(state, "", "  ")
	if err != nil {
		return err
	}
	// Source uses a direct write here; failures retain its partial-write order.
	return os.WriteFile(paths.State, append(raw, '\n'), 0644)
}
