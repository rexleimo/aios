package store_test

import (
	d "github.com/rexleimo/aios/packages/aios-native/internal/engineering/debug/domain"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/debug/storage"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"
)

type virtualTimer struct {
	due     time.Time
	fn      func()
	stopped bool
}

func (t *virtualTimer) Stop() bool { was := !t.stopped; t.stopped = true; return was }

type clock struct {
	now    time.Time
	timers []*virtualTimer
}

func (c *clock) after(delay time.Duration, fn func()) storage.Timer {
	timer := &virtualTimer{due: c.now.Add(delay), fn: fn}
	c.timers = append(c.timers, timer)
	return timer
}
func (c *clock) advance(delta time.Duration) {
	c.now = c.now.Add(delta)
	for _, timer := range c.timers {
		if !timer.stopped && !timer.due.After(c.now) {
			timer.stopped = true
			timer.fn()
		}
	}
}
func log(t *testing.T) d.Value {
	return parse(t, []byte(`{"id":"a","timestamp":10,"level":"info","message":"first","trace":{"traceId":"t","spanId":"root"},"tags":{"later":"first"}}`))
}
func TestClockContracts(t *testing.T) {
	t.Run("STORE-date", func(t *testing.T) {
		root := t.TempDir()
		c := &clock{now: time.Date(2026, 1, 2, 23, 59, 59, 0, time.FixedZone("fixture", -8*3600))}
		s := storage.New(storage.Config{DataDir: root, Now: func() time.Time { return c.now }, After: c.after})
		if _, e := s.WriteLog(log(t)); e != nil {
			t.Fatal(e)
		}
		c.advance(time.Second)
		if _, e := s.WriteLog(log(t)); e != nil {
			t.Fatal(e)
		}
		for _, name := range []string{"2026-01-02.jsonl", "2026-01-03.jsonl"} {
			if _, e := os.Stat(filepath.Join(root, "logs", name)); e != nil {
				t.Fatal(e)
			}
		}
		_ = s.Close()
	})
	t.Run("STORE-debounce", func(t *testing.T) {
		root := t.TempDir()
		c := &clock{now: time.Unix(0, 0)}
		s := storage.New(storage.Config{DataDir: root, Now: func() time.Time { return c.now }, After: c.after})
		defer s.Close()
		entry := log(t)
		if _, e := s.WriteLog(entry); e != nil {
			t.Fatal(e)
		}
		c.advance(199 * time.Millisecond)
		v, _ := s.GetTrace(d.S("t"))
		if v.Truthy() {
			t.Fatal("early trace")
		}
		entry.Set("timestamp", d.N(20))
		entry.Set("level", d.S("error"))
		entry.Set("tags", d.O(d.F("later", d.S("last"))))
		_, _ = s.WriteLog(entry)
		c.advance(199 * time.Millisecond)
		v, _ = s.GetTrace(d.S("t"))
		if v.Truthy() {
			t.Fatal("reset ignored")
		}
		c.advance(time.Millisecond)
		v, _ = s.GetTrace(d.S("t"))
		want := parse(t, []byte(`{"traceId":"t","startTime":10,"endTime":20,"duration":10,"spanCount":1,"errorCount":1,"rootSpan":{"spanId":"root","message":"first","level":"error","duration":10},"tags":{"later":"last"}}`))
		if encoded(v) != encoded(want) {
			t.Fatalf("actual=%s want=%s", encoded(v), encoded(want))
		}
	})
	t.Run("STORE-flush", func(t *testing.T) {
		root := t.TempDir()
		c := &clock{now: time.Unix(0, 0)}
		s := storage.New(storage.Config{DataDir: root, Now: func() time.Time { return c.now }, After: c.after})
		_, _ = s.WriteLog(log(t))
		_, e := s.FlushPendingTraces()
		if e != nil {
			t.Fatal(e)
		}
		v, _ := s.GetTrace(d.S("t"))
		if !v.Truthy() {
			t.Fatal("pending not flushed")
		}
		_ = s.Close()
		root = t.TempDir()
		f := &readBarrier{entered: make(chan struct{}), release: make(chan struct{})}
		c = &clock{now: time.Unix(0, 0)}
		s = storage.New(storage.Config{DataDir: root, Files: f, Now: func() time.Time { return c.now }, After: c.after})
		_, _ = s.WriteLog(log(t))
		advanceDone := make(chan struct{})
		go func() { c.advance(200 * time.Millisecond); close(advanceDone) }()
		<-f.entered
		closed := make(chan struct{})
		go func() { _ = s.Close(); close(closed) }()
		select {
		case <-closed:
			t.Fatal("running IO abandoned")
		default:
		}
		close(f.release)
		<-closed
		<-advanceDone
	})
}

type readBarrier struct {
	storage.OSFiles
	entered, release chan struct{}
	once             sync.Once
}

func (f *readBarrier) Read(p string) ([]byte, error) {
	if filepath.Ext(p) == ".jsonl" {
		f.once.Do(func() { close(f.entered); <-f.release })
	}
	return f.OSFiles.Read(p)
}
