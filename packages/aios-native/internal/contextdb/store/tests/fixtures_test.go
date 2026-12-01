package store_test

import (
	"context"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"github.com/rexleimo/aios/packages/aios-native/internal/contextdb"
	"github.com/rexleimo/aios/packages/aios-native/internal/contextdb/store"
	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
)

type fixture struct {
	s    *store.Store
	o    *oracle
	time atomic.Int64
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	f := &fixture{}
	f.time.Store(time.Date(2026, 11, 27, 8, 0, 0, 0, time.UTC).UnixMilli())
	clock := func() time.Time { return time.UnixMilli(f.time.Load()) }
	root := t.TempDir()
	env := map[string]string{"AIOS_HOME": filepath.Join(root, "home"), "AIOS_NO_WORKSPACE_REGISTRY": "1"}
	f.o = startOracle(t, clock, env)
	s, err := store.Open(store.Config{Workspace: root, Env: env, Now: clock, LockTimeout: time.Second, IndexFactory: func(path string) (contextdb.Index, error) { return &tsIndex{o: f.o, path: path}, nil }})
	if err != nil {
		t.Fatal(err)
	}
	f.s = s
	t.Cleanup(func() {
		if err := s.Close(); err != nil {
			t.Error(err)
		}
	})
	return f
}
func (f *fixture) advance(d time.Duration) { f.time.Add(d.Milliseconds()) }
func (f *fixture) js(action string, options contextdb.Record) any {
	copy := contextdb.Record{}
	for k, v := range options {
		copy[k] = v
	}
	copy["workspaceRoot"] = f.s.WorkspaceRoot
	return f.o.must(action, copy)
}
func (f *fixture) create(t *testing.T, id string) {
	t.Helper()
	_, err := f.s.CreateSession(context.Background(), contextdb.Record{"sessionId": id, "agent": "codex", "project": "p", "goal": "goal", "tags": []string{"test"}})
	if err != nil {
		t.Fatal(err)
	}
}
func write(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0644); err != nil {
		t.Fatal(err)
	}
}
func writeJSON(t *testing.T, path string, row any) {
	t.Helper()
	data, err := text16.Marshal(row)
	if err != nil {
		t.Fatal(err)
	}
	write(t, path, string(data)+"\n")
}
func read(t *testing.T, path string) string {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}
func mustJSON(t *testing.T, path string) contextdb.Record {
	t.Helper()
	row, err := store.ReadJSON(path)
	if err != nil {
		t.Fatal(err)
	}
	return row
}
