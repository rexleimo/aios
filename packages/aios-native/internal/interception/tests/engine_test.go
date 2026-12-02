package interception_test

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	p "github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow/plan"
	i "github.com/rexleimo/aios/packages/aios-native/internal/interception"
)

func fixedNow() time.Time {
	t, _ := time.Parse(time.RFC3339Nano, "2026-11-27T00:00:00.000Z")
	return t
}

func TestEngineInterceptWritesPacketRefsAndMetrics(t *testing.T) {
	t.Setenv("AIOS_PROJECT_STATE_DIR", "")
	root := t.TempDir()
	e := i.New(i.Config{
		WorkspaceRoot: root,
		Thresholds:    p.Obj(p.Field("minRawBytes", p.Num(0))),
		Now:           fixedNow,
		Metrics:       true,
	})
	raw := `{"kind":"agent.post_receive","host":"codex-cli","sessionId":"sess-1","cwd":"` + filepath.ToSlash(root) + `","payload":{"stdout":"Error: failed at src/app.ts:42\nline two","stderr":"","exitCode":1,"command":"agent.post_receive","toolName":"aios-turn-gateway"},"capabilities":{"targetLevel":"L2","effectiveLevel":"L2"},"metadata":{"eventKind":"post_receive","clientId":"codex-cli","hostLevel":"L2","mode":"tight","uncontrolled":false}}`
	packet, err := e.Intercept(context.Background(), []byte(raw))
	if err != nil {
		t.Fatal(err)
	}
	if packet.Get("type").Text != "aios.compact_packet" {
		t.Fatalf("unexpected packet type: %q", packet.Get("type").Text)
	}
	if len(packet.Get("refs").Items) != 1 {
		t.Fatalf("expected 1 ref, got %d", len(packet.Get("refs").Items))
	}
	refID := packet.Get("refs").Items[0].Get("ref_id").Text
	metaPath := filepath.Join(root, ".aios", "interception", "refs", "sess-1", refID+".meta.json")
	if _, err := os.Stat(metaPath); err != nil {
		t.Fatalf("expected ref metadata at %s: %v", metaPath, err)
	}
	metricsPath := filepath.Join(root, ".aios", "interception", "metrics", "sess-1.jsonl")
	data, err := os.ReadFile(metricsPath)
	if err != nil || !strings.Contains(string(data), `"session_id":"sess-1"`) {
		t.Fatalf("metrics missing or unexpected: %q %v", string(data), err)
	}
}

func TestWriteFailuresAndCancellation(t *testing.T) {
	root := t.TempDir()
	state := filepath.Join(root, "state-is-file")
	if err := os.WriteFile(state, []byte("existing"), 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("AIOS_PROJECT_STATE_DIR", state)
	e := i.New(i.Config{
		WorkspaceRoot: root,
		Thresholds:    p.Obj(p.Field("minRawBytes", p.Num(0))),
		Now:           fixedNow,
		Metrics:       true,
	})
	if _, err := e.Intercept(context.Background(), []byte(`{"kind":"shell","payload":{"output":"ok"}}`)); err == nil {
		t.Fatal("storage failure swallowed")
	}

	t.Setenv("AIOS_PROJECT_STATE_DIR", "")
	e2 := i.New(i.Config{WorkspaceRoot: root, Now: fixedNow})
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := e2.Intercept(ctx, []byte(`{"kind":"shell"}`)); err != context.Canceled {
		t.Fatalf("cancellation %v", err)
	}
}

func TestMetadataFailureLeavesRawAndDoesNotWriteMetrics(t *testing.T) {
	t.Setenv("AIOS_PROJECT_STATE_DIR", "")
	root := t.TempDir()
	e := i.New(i.Config{
		WorkspaceRoot: root,
		Thresholds:    p.Obj(p.Field("minRawBytes", p.Num(0))),
		Now:           fixedNow,
		Metrics:       true,
	})
	req := []byte(`{"kind":"shell","sessionId":"partial","payload":{"output":"raw-evidence"}}`)
	packet, err := e.Intercept(context.Background(), req)
	if err != nil {
		t.Fatal(err)
	}
	id := packet.Get("refs").Items[0].Get("ref_id").Text
	meta := filepath.Join(root, ".aios", "interception", "refs", "partial", id+".meta.json")
	metrics := filepath.Join(root, ".aios", "interception", "metrics", "partial.jsonl")
	if err = os.Remove(meta); err != nil {
		t.Fatal(err)
	}
	if err = os.Remove(metrics); err != nil {
		t.Fatal(err)
	}
	if err = os.Mkdir(meta, 0700); err != nil {
		t.Fatal(err)
	}
	if _, err = e.Intercept(context.Background(), req); err == nil {
		t.Fatal("meta failure swallowed")
	}
	raw := strings.TrimSuffix(meta, ".meta.json") + ".raw"
	body, err := os.ReadFile(raw)
	if err != nil || string(body) != "raw-evidence" {
		t.Fatalf("partial raw %q %v", body, err)
	}
	if _, err = os.Stat(metrics); !os.IsNotExist(err) {
		t.Fatalf("metrics written after meta failure: %v", err)
	}
}
