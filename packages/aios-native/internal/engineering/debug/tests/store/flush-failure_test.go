package store_test

import (
	"errors"
	d "github.com/rexleimo/aios/packages/aios-native/internal/engineering/debug/domain"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/debug/storage"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

type failedTraceWrite struct {
	storage.OSFiles
	writes int
}

func (f *failedTraceWrite) Write(p string, b []byte) error {
	if strings.Contains(p, string(filepath.Separator)+"traces"+string(filepath.Separator)) {
		f.writes++
		return errors.New("synthetic trace materialization failure")
	}
	return f.OSFiles.Write(p, b)
}
func TestFlushSwallowsOnlyTraceFailure(t *testing.T) {
	f := &failedTraceWrite{}
	c := &clock{now: time.Unix(0, 0)}
	s := storage.New(storage.Config{DataDir: t.TempDir(), Files: f, Now: func() time.Time { return c.now }, After: c.after})
	defer s.Close()
	if _, err := s.WriteLog(log(t)); err != nil {
		t.Fatal(err)
	}
	if _, err := s.FlushPendingTraces(); err != nil {
		t.Fatal("source best-effort contract", err)
	}
	if f.writes != 1 || s.Pending() != 0 {
		t.Fatal("flush did not settle failure", f.writes, s.Pending())
	}
	rows, err := s.ReadLogs(d.U)
	if err != nil || len(rows.Items) != 1 {
		t.Fatal("failed trace changed admitted log", rows, err)
	}
	events, err := s.ReadEvents(d.U)
	if err != nil || len(events.Items) != 0 {
		t.Fatal("flush invented events", events, err)
	}
	sessions, err := s.ListSessions()
	if err != nil || len(sessions.Items) != 0 {
		t.Fatal("flush invented sessions", sessions, err)
	}
}
