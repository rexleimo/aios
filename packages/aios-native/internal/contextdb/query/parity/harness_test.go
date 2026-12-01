package parity

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/rexleimo/aios/packages/aios-native/internal/contextdb"
	"github.com/rexleimo/aios/packages/aios-native/internal/contextdb/sqlite"
	"github.com/rexleimo/aios/packages/aios-native/internal/contextdb/store"
	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
)

type R = contextdb.Record

type testEnv struct {
	t        *testing.T
	root     string
	env      map[string]string
	clock    time.Time
	requests []R
}

func start(t *testing.T) *testEnv {
	t.Helper()
	workspace := t.TempDir()
	return &testEnv{
		t:     t,
		root:  workspace,
		clock: time.Date(2026, 11, 27, 8, 0, 0, 0, time.UTC),
		env: map[string]string{
			"AIOS_PROJECT_STATE_DIR":     filepath.Join(workspace, "state"),
			"AIOS_HOME":                  filepath.Join(workspace, "home"),
			"AIOS_NO_WORKSPACE_REGISTRY": "1",
		},
	}
}

func newStore(t *testing.T, f *testEnv) *store.Store {
	t.Helper()
	s, err := store.Open(store.Config{
		Workspace: f.root,
		Env:       f.env,
		Now:       func() time.Time { return f.clock },
		IndexFactory: func(path string) (contextdb.Index, error) {
			db, err := sqlite.Open(path)
			if err != nil {
				return nil, err
			}
			return &recordingIndex{inner: db, env: f}, nil
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := s.Close(); err != nil {
			t.Error(err)
		}
	})
	return s
}

type recordingIndex struct {
	inner contextdb.Index
	env   *testEnv
}

func (r *recordingIndex) Ensure(ctx context.Context) error   { return r.inner.Ensure(ctx) }
func (r *recordingIndex) Recreate(ctx context.Context) error { return r.inner.Recreate(ctx) }
func (r *recordingIndex) UpsertSession(ctx context.Context, row R) error {
	return r.inner.UpsertSession(ctx, row)
}
func (r *recordingIndex) UpsertEvent(ctx context.Context, row R) error {
	return r.inner.UpsertEvent(ctx, row)
}
func (r *recordingIndex) UpsertCheckpoint(ctx context.Context, row R) error {
	return r.inner.UpsertCheckpoint(ctx, row)
}
func (r *recordingIndex) LatestSession(ctx context.Context, agent, project string) (R, error) {
	return r.inner.LatestSession(ctx, agent, project)
}
func (r *recordingIndex) IndexedSeqs(ctx context.Context, sessionID string) (contextdb.IndexedSeqs, error) {
	return r.inner.IndexedSeqs(ctx, sessionID)
}
func (r *recordingIndex) EventByID(ctx context.Context, eventID string) (R, error) {
	return r.inner.EventByID(ctx, eventID)
}
func (r *recordingIndex) Counts(ctx context.Context) (contextdb.IndexCounts, error) {
	return r.inner.Counts(ctx)
}
func (r *recordingIndex) Close() error { return r.inner.Close() }

func (r *recordingIndex) SearchEvents(ctx context.Context, opts contextdb.SearchOptions) ([]R, error) {
	r.env.requests = append(r.env.requests, recordOpts("events", opts))
	return r.inner.SearchEvents(ctx, opts)
}

func (r *recordingIndex) SearchCheckpoints(ctx context.Context, opts contextdb.SearchOptions) ([]R, error) {
	r.env.requests = append(r.env.requests, recordOpts("checkpoints", opts))
	return r.inner.SearchCheckpoints(ctx, opts)
}

func recordOpts(action string, o contextdb.SearchOptions) R {
	return R{
		"action":    action,
		"project":   o.Project,
		"sessionId": o.SessionID,
		"role":      o.Role,
		"query":     o.Query,
		"kinds":     o.Kinds,
		"refs":      o.Refs,
		"statuses":  o.Statuses,
		"limit":     o.Limit,
	}
}

func clone(r R) R {
	out := R{}
	for k, v := range r {
		out[k] = v
	}
	return out
}

func put(t *testing.T, file, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(file), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, []byte(text), 0644); err != nil {
		t.Fatal(err)
	}
}

func writeJSON(t *testing.T, file string, v any) {
	t.Helper()
	raw, err := text16.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	put(t, file, string(raw))
}

func lines(rows []R) string {
	var out bytes.Buffer
	for _, row := range rows {
		raw, _ := text16.Marshal(row)
		out.Write(raw)
		out.WriteByte('\n')
	}
	return out.String()
}

func seed(t *testing.T, s *store.Store, id, project string, events, checkpoints []R) {
	t.Helper()
	ctx := context.Background()
	input := R{
		"sessionId": id,
		"agent":     "agent-" + id,
		"project":   project,
		"goal":      "recall database error 中文检索",
		"tags":      []string{"native"},
	}
	if _, err := s.CreateSession(ctx, input); err != nil {
		t.Fatal(err)
	}
	paths := s.SessionPaths(id)
	put(t, paths.Events, lines(events))
	put(t, paths.Checkpoints, lines(checkpoints))
	put(t, paths.Summary, "# Session summary\n\n  Synthetic recall database history.  \n")
	if _, err := s.RebuildIndex(ctx); err != nil {
		t.Fatal(err)
	}
}

func recordsOf(t *testing.T, v any) []R {
	t.Helper()
	switch rows := v.(type) {
	case []R:
		return rows
	case []any:
		out := make([]R, 0, len(rows))
		for _, item := range rows {
			m, ok := item.(map[string]any)
			if !ok {
				t.Fatalf("expected map element, got %T", item)
			}
			out = append(out, R(m))
		}
		return out
	default:
		t.Fatalf("expected record slice, got %T", v)
		return nil
	}
}

func stringOf(r R, key string) string {
	s, _ := r[key].(string)
	return s
}

func floatOf(r R, key string) float64 {
	switch n := r[key].(type) {
	case float64:
		return n
	case int:
		return float64(n)
	case int64:
		return float64(n)
	default:
		return 0
	}
}
