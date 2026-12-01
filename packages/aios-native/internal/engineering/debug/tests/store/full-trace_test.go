package store_test

import (
	d "github.com/rexleimo/aios/packages/aios-native/internal/engineering/debug/domain"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/debug/storage"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestFullTraceSourceBytesAndBound(t *testing.T) {
	data, err := os.ReadFile("trace-expected.json")
	if err != nil {
		t.Fatal(err)
	}
	fixture := parse(t, data)
	root := t.TempDir()
	c := &clock{now: time.Unix(0, 0)}
	s := storage.New(storage.Config{DataDir: root, Now: func() time.Time { return c.now }, After: c.after})
	defer s.Close()
	rows := fixture.Get("rows").Items
	for _, row := range rows[:len(rows)-1] {
		if _, err := s.WriteLog(row); err != nil {
			t.Fatal(err)
		}
	}
	c.advance(199 * time.Millisecond)
	if v, _ := s.GetTrace(d.S("tree")); v.Truthy() {
		t.Fatal("early trace")
	}
	_, _ = s.WriteLog(rows[len(rows)-1])
	c.advance(199 * time.Millisecond)
	if v, _ := s.GetTrace(d.S("tree")); v.Truthy() {
		t.Fatal("reset threshold")
	}
	c.advance(time.Millisecond)
	raw, err := os.ReadFile(filepath.Join(root, "traces/tree.json"))
	if err != nil || string(raw) != fixture.Get("expected").Text {
		t.Fatalf("actual=%s source=%s err=%v", raw, fixture.Get("expected").Text, err)
	}
	root = t.TempDir()
	_ = os.MkdirAll(filepath.Join(root, "logs"), 0700)
	filler := `{"id":"filler","timestamp":0,"level":"info","message":"other"}` + "\n"
	_ = os.WriteFile(filepath.Join(root, "logs/zzzz.jsonl"), []byte(strings.Repeat(filler, 10000)+encoded(rows[0])+"\n"), 0600)
	c = &clock{now: time.Unix(0, 0)}
	bound := storage.New(storage.Config{DataDir: root, Now: func() time.Time { return c.now }, After: c.after})
	defer bound.Close()
	_, _ = bound.WriteLog(rows[0])
	_, _ = bound.FlushPendingTraces()
	if v, err := bound.GetTrace(d.S("tree")); err != nil || v.Truthy() {
		t.Fatal("materialization exceeded source 10000-row bound", v, err)
	}
}
