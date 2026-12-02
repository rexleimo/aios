package api_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/rexleimo/aios/packages/aios-native/internal/transport/shell/api"
	"github.com/rexleimo/aios/packages/aios-native/internal/transport/shell/api/application/mcp"
	"github.com/rexleimo/aios/packages/aios-native/internal/transport/shell/api/application/sessions"
	"github.com/rexleimo/aios/packages/aios-native/internal/transport/shell/api/application/settings"
	"github.com/rexleimo/aios/packages/aios-native/internal/transport/shell/api/capability"
	"github.com/rexleimo/aios/packages/aios-native/internal/transport/shell/api/wire"
)

func TestWireReadObjectAndCapabilityHelpers(t *testing.T) {
	req := httptest.NewRequest("POST", "/", strings.NewReader(`{"ok":true}`))
	obj, err := wire.ReadObject(req, 64)
	if err != nil || obj["ok"] != true {
		t.Fatalf("unexpected ReadObject result: %v %v", obj, err)
	}
	if _, err := wire.ReadObject(httptest.NewRequest("POST", "/", strings.NewReader(`[]`)), 64); err == nil {
		t.Fatal("expected non-object JSON to fail ReadObject")
	}
	if _, err := wire.ReadObject(httptest.NewRequest("POST", "/", strings.NewReader(`{"a":"0123456789"}`)), 5); err == nil {
		t.Fatal("expected oversized body to fail ReadObject")
	}
	if got := capability.Slice("你好世界", 2); got != "你好" {
		t.Fatalf("unexpected rune slice: %q", got)
	}
	if got := capability.ParseLoose("   "); got != nil {
		t.Fatalf("expected nil for empty ParseLoose, got %v", got)
	}
	if got, ok := capability.ParseLoose("not-json").(map[string]any); !ok || got["raw"] != "not-json" {
		t.Fatalf("unexpected non-json ParseLoose: %v", got)
	}
	port := capability.Port{
		Run: func(_ context.Context, _ capability.Request) capability.Result {
			return capability.Result{ExitCode: 0, Stdout: `{"counts":{"servers":0}}`}
		},
	}
	res := capability.JSON(context.Background(), port, []string{"mcp", "list"})
	if res["ok"] != true || res["exitCode"] != 0 {
		t.Fatalf("unexpected capability.JSON result: %v", res)
	}
	data := res["data"].(map[string]any)
	if data["counts"].(map[string]any)["servers"] != float64(0) {
		t.Fatalf("unexpected nested count: %v", data)
	}
}

func TestSessionsStoreReadExportListAndTrash(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, ".aios/context-db/sessions/s-1")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "meta.json"), []byte(`{"sessionId":"s-1","agent":"codex","project":"aios","goal":"test goal","status":"active","tags":["a","b"],"updatedAt":"2026-12-01T00:00:00Z"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "l0-summary.md"), []byte("# digest\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	events := strings.Join([]string{
		`{"seq":1,"text":"A😀","refs":["1","2","3","4","5","6"]}`,
		`{damaged`,
		`{"seq":2,"text":"last","refs":[]}`,
	}, "\n") + "\n"
	if err := os.WriteFile(filepath.Join(dir, "l2-events.jsonl"), []byte(events), 0o600); err != nil {
		t.Fatal(err)
	}
	store := sessions.Store{Root: root, Home: root, Env: func(string) string { return "" }, Now: func() time.Time { return time.Unix(0, 0).UTC() }}
	rows := store.List()
	if len(rows) != 1 || rows[0]["events"] != 3 || rows[0]["hasSummary"] != true {
		t.Fatalf("unexpected List rows: %v", rows)
	}
	tail := 2
	detail, err := store.Read("s-1", &tail)
	if err != nil {
		t.Fatal(err)
	}
	evList := detail["events"].([]any)
	if detail["eventTotal"] != 3 || detail["eventTail"] != 2 || len(evList) != 1 {
		t.Fatalf("unexpected Read detail: %v", detail)
	}
	if evList[0].(map[string]any)["text"] != "last" {
		t.Fatalf("unexpected tailed event: %v", evList[0])
	}
	allDetail, err := store.Read("s-1", nil)
	if err != nil {
		t.Fatal(err)
	}
	firstEv := allDetail["events"].([]any)[0].(map[string]any)
	if refs := firstEv["refs"].([]string); len(refs) != 5 || refs[4] != "5" {
		t.Fatalf("expected 5 bounded refs, got %v", refs)
	}
	bundle, err := store.Export("s-1")
	if err != nil {
		t.Fatal(err)
	}
	exportedEvents := bundle["events"].([]any)
	if len(exportedEvents) != 2 || exportedEvents[0].(map[string]any)["text"] != "A😀" || bundle["summary"] != "# digest\n" {
		t.Fatalf("unexpected Export bundle: %v", bundle)
	}
}

func TestSettingsHostGetAndPutDiffImmutability(t *testing.T) {
	root := t.TempDir()
	cfgPath := filepath.Join(root, "config/host-capabilities.json")
	if err := os.MkdirAll(filepath.Dir(cfgPath), 0o700); err != nil {
		t.Fatal(err)
	}
	initial := `{"schemaVersion":1,"clients":{"codex":{"targetLevel":"L1","capabilities":["mcp"],"limits":["a"]}}}`
	if err := os.WriteFile(cfgPath, []byte(initial), 0o600); err != nil {
		t.Fatal(err)
	}
	var written []byte
	h := settings.Host{
		Root:    root,
		Compare: strings.Compare,
		Axes:    func(context.Context) ([]string, error) { return []string{"mcp", "skills"}, nil },
		Documents: settings.Documents{
			Write: func(_ context.Context, c settings.Commit) (settings.CommitResult, error) {
				written = c.Text
				return settings.CommitResult{BackupPath: filepath.Join(root, ".aios/config-backups/b.json")}, nil
			},
		},
		VerifyStatus: func(context.Context) error { return nil },
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest("GET", "/api/config/host-capabilities", nil))
	if rec.Code != 200 {
		t.Fatalf("GET failed: %d %s", rec.Code, rec.Body.String())
	}
	var getResp map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &getResp); err != nil {
		t.Fatal(err)
	}
	putBody, _ := json.Marshal(map[string]any{
		"expectedHash": getResp["hash"],
		"editable": []any{
			map[string]any{"clientId": "codex", "targetLevel": "L2", "capabilities": []any{"mcp", "skills"}, "limits": []any{"a"}},
		},
	})
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest("PUT", "/api/config/host-capabilities", bytes.NewReader(putBody)))
	if rec.Code != 200 {
		t.Fatalf("PUT failed: %d %s", rec.Code, rec.Body.String())
	}
	var putResp map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &putResp); err != nil {
		t.Fatal(err)
	}
	if putResp["ok"] != true || len(putResp["changed"].([]any)) != 1 || len(written) == 0 {
		t.Fatalf("expected changed diff and write, got %v", putResp)
	}
}

func TestComposedRoutesAndMCPPreviewFlow(t *testing.T) {
	root := t.TempDir()
	rev := strings.Repeat("a", 64)
	port := capability.Port{
		Identity:  "test-native",
		Available: func() error { return nil },
		Run: func(_ context.Context, req capability.Request) capability.Result {
			if len(req.Args) >= 2 && req.Args[0] == "mcp" && req.Args[1] == "list" {
				return capability.Result{Stdout: `{"schema":"mcp.list.v1","landings":[{"clientId":"claude","scope":"home","writable":true,"registered":true,"servers":[]}],"drift":[]}`}
			}
			if len(req.Args) >= 2 && req.Args[0] == "mcp" && req.Args[1] == "add" {
				dry := false
				for _, a := range req.Args {
					if a == "--dry-run" {
						dry = true
					}
				}
				status := "installed"
				if dry {
					status = "planned"
				}
				payload, _ := json.Marshal(map[string]any{
					"schema": "mcp.action.v1", "command": "add", "status": status, "exitCode": 0, "dryRun": dry,
					"classification": map[string]any{"status": "absent"}, "revision": rev,
				})
				return capability.Result{Stdout: string(payload)}
			}
			return capability.Result{Stdout: `{"ok":true}`}
		},
	}
	handler, err := api.Compose(api.Config{
		Root: root, Home: root, Env: func(string) string { return "" },
		Compare: strings.Compare, Capability: port,
	})
	if err != nil {
		t.Fatal(err)
	}
	// GET /api/mcp
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest("GET", "/api/mcp", nil))
	if rec.Code != 200 {
		t.Fatalf("GET /api/mcp failed: %d %s", rec.Code, rec.Body.String())
	}
	// Dry-run preview with keys in one order, apply with keys in different order -> canonical digest matches
	previewReq := map[string]any{
		"action": "add", "client": "claude", "scope": "home", "name": "demo", "dryRun": true,
		"entry": map[string]any{"z": "1", "a": "2"},
	}
	raw, _ := json.Marshal(previewReq)
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest("POST", "/api/mcp", bytes.NewReader(raw)))
	if rec.Code != 200 {
		t.Fatalf("POST preview failed: %d %s", rec.Code, rec.Body.String())
	}
	var pResp map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &pResp)
	if pResp["ok"] != true {
		t.Fatalf("preview not ok: %v", pResp)
	}
	if strings.Contains(rec.Body.String(), `\u003c`) {
		t.Fatalf("expected non-HTML-escaped <entry omitted>, got %s", rec.Body.String())
	}
	previewID := pResp["preview"].(map[string]any)["id"].(string)
	applyReq := map[string]any{
		"action": "add", "client": "claude", "scope": "home", "name": "demo", "confirm": true, "previewId": previewID,
		"entry": map[string]any{"a": "2", "z": "1"},
	}
	raw, _ = json.Marshal(applyReq)
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest("POST", "/api/mcp", bytes.NewReader(raw)))
	if rec.Code != http.StatusOK {
		t.Fatalf("POST apply failed: %d %s", rec.Code, rec.Body.String())
	}
	var aResp map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &aResp)
	if aResp["ok"] != true {
		t.Fatalf("apply not ok: %v", aResp)
	}
	// Ensure Previews type is still exported properly
	if p := mcp.NewPreviews(); p == nil {
		t.Fatal("NewPreviews returned nil")
	}
}
