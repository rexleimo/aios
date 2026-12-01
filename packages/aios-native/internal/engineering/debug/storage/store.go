// Package storage owns debug-hub's JSON/JSONL file store.
package storage

import (
	"crypto/rand"
	"fmt"
	"sync"
	"time"

	d "github.com/rexleimo/aios/packages/aios-native/internal/engineering/debug/domain"
)

type Timer interface{ Stop() bool }

type Config struct {
	DataDir string
	Files   Files
	Now     func() time.Time
	UUID    func() string
	After   func(time.Duration, func()) Timer
}

type pending struct {
	id         d.Value
	timer      Timer
	generation uint64
	order      uint64
}

type Store struct {
	root     string
	files    Files
	now      func() time.Time
	uuid     func() string
	after    func(time.Duration, func()) Timer
	mu       sync.Mutex
	traces   map[string]pending
	sequence uint64
	running  sync.WaitGroup
	invalid  int
	closing  bool
}

func New(c Config) *Store {
	if c.Files == nil {
		c.Files = OSFiles{}
	}
	if c.Now == nil {
		c.Now = time.Now
	}
	if c.UUID == nil {
		c.UUID = generateUUID
	}
	if c.After == nil {
		c.After = func(t time.Duration, f func()) Timer { return time.AfterFunc(t, f) }
	}
	return &Store{
		root:   c.DataDir,
		files:  c.Files,
		now:    c.Now,
		uuid:   c.UUID,
		after:  c.After,
		traces: map[string]pending{},
	}
}

func generateUUID() string {
	var b [16]byte
	_, _ = rand.Read(b[:])
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[:4], b[4:6], b[6:8], b[8:10], b[10:])
}

func (s *Store) DataDir() string { return s.root }

func (s *Store) ensure() error {
	for _, name := range []string{"logs", "traces", "sessions", "events", "instruments"} {
		if err := s.files.Ensure(s.path(name)); err != nil {
			return err
		}
	}
	return nil
}

func (s *Store) daily(name string) string {
	return s.path(name, s.now().Format("2006-01-02")+".jsonl")
}

func (s *Store) epoch() d.Value { return d.N(float64(s.now().UnixMilli())) }

// Close settles pending and already-running trace materializations.
func (s *Store) Close() error {
	s.mu.Lock()
	s.closing = true
	s.mu.Unlock()
	_, err := s.FlushPendingTraces()
	return err
}

func (s *Store) Pending() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.traces)
}

func (s *Store) Call(method string, args ...d.Value) (d.Value, error) {
	a := func(i int) d.Value {
		if i < len(args) {
			return args[i]
		}
		return d.U
	}
	switch method {
	case "writeLog":
		return s.WriteLog(a(0))
	case "flushPendingTraces":
		return s.FlushPendingTraces()
	case "readLogs":
		return s.ReadLogs(a(0))
	case "searchLogs":
		return s.SearchLogs(a(0))
	case "writeTrace":
		return s.WriteTrace(a(0))
	case "getTrace":
		return s.GetTrace(a(0))
	case "listTraces":
		return s.ListTraces(a(0))
	case "getStats":
		return s.GetStats()
	case "clearLogs":
		return s.ClearLogs(a(0))
	case "createSession":
		return s.CreateSession(a(0))
	case "getSession":
		return s.GetSession(a(0))
	case "recordEvent":
		return s.RecordEvent(a(0))
	case "readEvents":
		return s.ReadEvents(a(0))
	case "getSessionDetail":
		return s.GetSessionDetail(a(0))
	case "listSessions":
		return s.ListSessions()
	case "getTimeline":
		return s.GetTimeline(a(0))
	case "getHealth":
		return s.GetHealth()
	case "getCompactContext":
		return s.GetCompactContext(a(0))
	case "recordInstrument":
		return s.RecordInstrument(a(0), a(1))
	case "listInstruments":
		return s.ListInstruments(a(0))
	default:
		return d.U, fmt.Errorf("unknown storage operation: %s", method)
	}
}
