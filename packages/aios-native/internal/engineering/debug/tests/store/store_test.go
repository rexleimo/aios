package store_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	app "github.com/rexleimo/aios/packages/aios-native/internal/engineering/debug"
	d "github.com/rexleimo/aios/packages/aios-native/internal/engineering/debug/domain"
	api "github.com/rexleimo/aios/packages/aios-native/internal/engineering/debug/http"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/debug/instrument"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/debug/storage"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/debug/wire"
)

func newTestStore(t *testing.T) *storage.Store {
	t.Helper()
	s := storage.New(storage.Config{
		DataDir: filepath.Join(t.TempDir(), "store"),
		Now:     func() time.Time { return time.UnixMilli(1793534400000).UTC() },
		UUID:    func() string { return "00000000-0000-4000-8000-000000000001" },
	})
	t.Cleanup(func() { _ = s.Close() })
	return s
}

func TestLogsSearchStatsAndClear(t *testing.T) {
	s := newTestStore(t)

	entries := []string{
		`{"id":"l1","timestamp":1000,"level":"info","message":"User login OK","source":{"module":"auth"},"trace":{"traceId":"t1","spanId":"s1"}}`,
		`{"id":"l2","timestamp":2000,"level":"error","message":"Database timeout","source":{"module":"db"},"trace":{"traceId":"t1","spanId":"s2","parentSpanId":"s1"}}`,
		`{"id":"l3","timestamp":3000,"level":"fatal","message":"Crash","source":{"module":"core"}}`,
	}
	for _, raw := range entries {
		if _, err := s.WriteLog(parse(t, []byte(raw))); err != nil {
			t.Fatal(err)
		}
	}

	found, err := s.SearchLogs(d.O(d.F("keyword", d.S("login"))))
	if err != nil || len(found.Items) != 1 || found.Items[0].Get("id").Text != "l1" {
		t.Fatalf("keyword search failed: %v %v", found, err)
	}

	byLevel, err := s.SearchLogs(d.O(d.F("level", d.S("error")), d.F("since", d.N(1500)), d.F("module", d.S("db")), d.F("traceId", d.S("t1"))))
	if err != nil || len(byLevel.Items) != 1 || byLevel.Items[0].Get("id").Text != "l2" {
		t.Fatalf("filtered search failed: %v %v", byLevel, err)
	}

	if _, err := s.FlushPendingTraces(); err != nil {
		t.Fatal(err)
	}
	stats, err := s.GetStats()
	if err != nil {
		t.Fatal(err)
	}
	if stats.Get("totalLogs").Num != 3 || stats.Get("totalTraces").Num != 1 || stats.Get("errorCount").Num != 2 {
		t.Fatalf("unexpected stats: %s", encoded(stats))
	}

	// Partial clear by timestamp cutoff.
	if _, err := s.ClearLogs(d.N(2500)); err != nil {
		t.Fatal(err)
	}
	afterPartial, err := s.ReadLogs(d.U)
	if err != nil || len(afterPartial.Items) != 1 || afterPartial.Items[0].Get("id").Text != "l3" {
		t.Fatalf("partial clear failed: %s %v", encoded(afterPartial), err)
	}

	// Full clear.
	if _, err := s.ClearLogs(d.U); err != nil {
		t.Fatal(err)
	}
	afterFull, err := s.ReadLogs(d.U)
	if err != nil || len(afterFull.Items) != 0 {
		t.Fatalf("full clear failed: %s %v", encoded(afterFull), err)
	}
}

func TestSessionsEventsTimelineHealthAndCompactContext(t *testing.T) {
	s := newTestStore(t)

	sess, err := s.CreateSession(d.O(d.F("sessionId", d.S("sess-1")), d.F("objective", d.S("fix checkout")), d.F("agent", d.S("codex"))))
	if err != nil || sess.Get("status").Text != "active" {
		t.Fatalf("create session failed: %v %v", sess, err)
	}

	if _, err := s.WriteLog(parse(t, []byte(`{"id":"e1","timestamp":100,"level":"error","message":"checkout boom","tags":{"sessionId":"sess-1"},"trace":{"traceId":"tr-1","spanId":"sp-1"}}`))); err != nil {
		t.Fatal(err)
	}
	if _, err := s.FlushPendingTraces(); err != nil {
		t.Fatal(err)
	}

	ev, err := s.RecordEvent(d.O(
		d.F("sessionId", d.S("sess-1")),
		d.F("kind", d.S("hypothesis")),
		d.F("message", d.S("stale payment token")),
		d.F("trace", d.O(d.F("traceId", d.S("tr-1")), d.F("spanId", d.S("sp-1")))),
	))
	if err != nil || ev.Get("kind").Text != "hypothesis" {
		t.Fatalf("record event failed: %v %v", ev, err)
	}

	detail, err := s.GetSessionDetail(d.S("sess-1"))
	if err != nil || len(detail.Get("events").Items) != 1 || len(detail.Get("traces").Items) != 1 {
		t.Fatalf("session detail mismatch: %s %v", encoded(detail), err)
	}

	health, err := s.GetHealth()
	if err != nil || health.Get("status").Text != "ok" || health.Get("totalSessions").Num != 1 || health.Get("totalEvents").Num != 1 {
		t.Fatalf("health mismatch: %s %v", encoded(health), err)
	}

	pack, err := s.GetCompactContext(d.O(d.F("sessionId", d.S("sess-1")), d.F("limit", d.N(5))))
	if err != nil || pack.Get("session").Get("objective").Text != "fix checkout" || len(pack.Get("timeline").Items) != 2 {
		t.Fatalf("compact context mismatch: %s %v", encoded(pack), err)
	}
}

func TestPathTraversalAndCircularTraceErrors(t *testing.T) {
	s := newTestStore(t)

	if _, err := s.RecordInstrument(d.S("../../etc/passwd"), d.A(d.O(d.F("path", d.S("/tmp/a.ts"))))); err == nil || !strings.Contains(err.Error(), "Invalid id") {
		t.Fatalf("expected path traversal error, got: %v", err)
	}

	circular := []d.Value{
		parse(t, []byte(`{"id":"1","timestamp":1,"level":"info","message":"a","trace":{"traceId":"cyc","spanId":"a","parentSpanId":"b"}}`)),
		parse(t, []byte(`{"id":"2","timestamp":2,"level":"info","message":"b","trace":{"traceId":"cyc","spanId":"b","parentSpanId":"a"}}`)),
	}
	if _, err := d.Materialize(circular, d.S("cyc")); err == nil {
		t.Fatal("expected error for circular span graph")
	}
}

func TestHTTPHandlerAndMCPTools(t *testing.T) {
	s := newTestStore(t)
	h := api.Handler{Store: s, Events: api.NewEventBus(), Asset: app.UI}

	// POST single invalid -> 400
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/logs/single", strings.NewReader(`{"bad":true}`)))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for invalid log, got %d: %s", rec.Code, rec.Body.String())
	}

	// POST single valid -> 200
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/logs/single", strings.NewReader(`{"id":"h1","timestamp":500,"level":"warn","message":"http log","trace":{"traceId":"ht1","spanId":"hs1"}}`)))
	if rec.Code != http.StatusOK || rec.Body.String() != `{"success":true}` {
		t.Fatalf("unexpected single ingest response: %d %s", rec.Code, rec.Body.String())
	}
	if _, err := s.FlushPendingTraces(); err != nil {
		t.Fatal(err)
	}

	// GET trace found & not found
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/traces/ht1", nil))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"traceId":"ht1"`) {
		t.Fatalf("expected trace ht1, got %d %s", rec.Code, rec.Body.String())
	}
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/traces/missing", nil))
	if rec.Code != http.StatusNotFound {
		t.Fatalf("expected 404 for missing trace, got %d", rec.Code)
	}

	// GET UI html
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))
	if rec.Code != http.StatusOK || rec.Header().Get("Content-Type") != "text/html" {
		t.Fatalf("expected HTML UI, got %d %q", rec.Code, rec.Header().Get("Content-Type"))
	}

	// MCP tools via wire.Handler
	work := t.TempDir()
	target := filepath.Join(work, "app.ts")
	if err := os.WriteFile(target, []byte("const a = 1;\n// DH:mcp-1 probe\nconst b = 2;\n"), 0600); err != nil {
		t.Fatal(err)
	}
	wh := wire.Handler{Store: s, Cleanup: instrument.Config{Cwd: work}}
	res, err := wh.Call(context.Background(), "debug_hub.instrument", d.O(
		d.F("sessionId", d.S("mcp-1")),
		d.F("files", d.A(d.O(d.F("path", d.S(target)), d.F("lineCount", d.N(1))))),
	))
	if err != nil || res.Get("marker").Text != "DH:mcp-1" {
		t.Fatalf("instrument tool failed: %s %v", encoded(res), err)
	}
	clean, err := wh.Call(context.Background(), "debug_hub.cleanup_instruments", d.O(d.F("sessionId", d.S("mcp-1"))))
	if err != nil || clean.Get("linesRemoved").Num != 1 {
		t.Fatalf("cleanup tool failed: %s %v", encoded(clean), err)
	}
	if _, err := wh.Call(context.Background(), "debug_hub.unknown", d.O()); err == nil {
		t.Fatal("expected error for unknown MCP tool")
	}
}
