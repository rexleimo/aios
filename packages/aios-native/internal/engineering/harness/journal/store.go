// Package journal owns the legacy worker-journal files, without a new lease or DB.
package journal

import (
	"crypto/rand"
	"fmt"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/harness/scheduling"
	j "github.com/rexleimo/aios/packages/aios-native/internal/interception/jsonvalue"
	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
)

type Store struct {
	SessionDir    string
	Session       string
	WorkspaceRoot string
	Now           func() time.Time
	Before        func(string) error
}

func (s Store) Dir() string {
	dir := filepath.Join(s.SessionDir, "artifacts", "worker-journal")
	old := filepath.Join(s.SessionDir, "artifacts", "solo-harness")
	if _, err := os.Stat(dir); os.IsNotExist(err) {
		if _, err := os.Stat(old); err == nil {
			_ = os.Rename(old, dir)
		}
	}
	return dir
}
func (s Store) now() string {
	now := time.Now()
	if s.Now != nil {
		now = s.Now()
	}
	return now.UTC().Format("2006-01-02T15:04:05.000Z")
}
func (s Store) fault(op string) error {
	if s.Before != nil {
		return s.Before(op)
	}
	return nil
}
func (s Store) Write(name string, value any) error {
	raw, err := text16.MarshalIndent(value, "", "  ")
	if err != nil {
		return err
	}
	return s.writeAtomic(name, append(raw, '\n'))
}
func (s Store) writeAtomic(name string, raw []byte) error {
	if err := s.fault(name); err != nil {
		return err
	}
	dir := s.Dir()
	if err := os.MkdirAll(dir, 0755); err != nil {
		return err
	}
	f, err := os.OpenFile(filepath.Join(dir, ".atomic-"+rand.Text()), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0666)
	if err != nil {
		return err
	}
	tmp := f.Name()
	defer os.Remove(tmp)
	_, writeErr := f.Write(raw)
	closeErr := f.Close()
	if writeErr != nil {
		return writeErr
	}
	if closeErr != nil {
		return closeErr
	}
	return os.Rename(tmp, filepath.Join(dir, name))
}
func (s Store) Read(name string) (map[string]any, error) {
	raw, err := os.ReadFile(filepath.Join(s.Dir(), name))
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var result map[string]any
	if text16.Unmarshal(raw, &result) != nil {
		return nil, nil
	}
	return result, nil
}
func IterationName(n int) string { return fmt.Sprintf("iteration-%04d.json", max(1, n)) }
func (s Store) Append(i scheduling.Iteration, entries []any) error {
	// The source writer overrides outcome identity with its explicit session and
	// iteration arguments. Reuse its closed record projection, including field loss.
	record, err := mapValue(scheduling.Object(i))
	if err != nil {
		return err
	}
	record.Set("sessionId", j.Str(s.Session))
	record.Set("iteration", j.Num(float64(i.Iteration)))
	_, err = s.AppendSource(record, entries)
	return err
}
func (s Store) appendRecord(filename string, record any, entries []any) error {
	if err := s.Write(filename, record); err != nil {
		return err
	}
	name := strings.TrimSuffix(filename, ".json") + ".log.jsonl"
	if err := s.fault(name); err != nil {
		return err
	}
	flags := os.O_CREATE | os.O_WRONLY
	if len(entries) > 0 {
		flags |= os.O_APPEND
	} else {
		flags |= os.O_TRUNC
	}
	f, err := os.OpenFile(filepath.Join(s.Dir(), name), flags, 0644)
	if err != nil {
		return err
	}
	defer f.Close()
	for _, entry := range entries {
		raw, err := text16.Marshal(entry)
		if err != nil {
			return err
		}
		if _, err = f.Write(append(raw, '\n')); err != nil {
			return err
		}
	}
	return nil
}

type Latest struct {
	Iteration  int    `json:"iteration"`
	Outcome    string `json:"outcome"`
	Failure    string `json:"failureClass"`
	Stage      string `json:"stage"`
	Unreadable bool   `json:"recordUnreadable"`
}

var iterationPattern = regexp.MustCompile(`^iteration-(\d+)\.json$`)

func (s Store) Latest() (*Latest, error) {
	entries, err := os.ReadDir(s.Dir())
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	latest := 0
	file := ""
	for _, e := range entries {
		m := iterationPattern.FindStringSubmatch(e.Name())
		if m == nil {
			continue
		}
		n, err := strconv.Atoi(m[1])
		if err == nil && n > latest {
			latest = n
			file = e.Name()
		}
	}
	if latest == 0 {
		return nil, nil
	}
	r := &Latest{Iteration: latest, Failure: "none"}
	raw, err := os.ReadFile(filepath.Join(s.Dir(), file))
	obj, parseErr := j.Parse(raw)
	if err != nil || parseErr != nil {
		r.Unreadable = true
		return r, nil
	}
	r.Outcome = sourceText(obj.Get("outcome"), "")
	r.Failure = sourceText(obj.Get("failureClass"), "none")
	r.Stage = sourceStage(obj.Get("stage"), true)
	return r, nil
}
func (s Store) Event(event map[string]any) error {
	if err := s.fault("hook-events.jsonl"); err != nil {
		return err
	}
	if err := os.MkdirAll(s.Dir(), 0755); err != nil {
		return err
	}
	f, err := os.OpenFile(filepath.Join(s.Dir(), "hook-events.jsonl"), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0644)
	if err != nil {
		return err
	}
	defer f.Close()
	raw, err := text16.Marshal(event)
	if err != nil {
		return err
	}
	_, err = f.Write(append(raw, '\n'))
	return err
}
