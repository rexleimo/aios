package subcmd_test

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/rexleimo/aios/packages/aios-native/cmd/aios-native/cli/knowledge/memo/subcmd"
	"github.com/rexleimo/aios/packages/aios-native/internal/memory/store"
)

func TestSummarizeMemoText(t *testing.T) {
	got := subcmd.SummarizeMemoText("alpha beta beta beta beta gamma", 400)
	if got != "alpha beta beta gamma…" {
		t.Fatalf("unexpected collapse result: %q", got)
	}
	long := strings.Repeat("a", 50)
	clipped := subcmd.SummarizeMemoText(long, 10)
	if store.LengthUTF16(clipped) != 10 || !strings.HasSuffix(clipped, "…") {
		t.Fatalf("unexpected clipped text: %q (len=%d)", clipped, store.LengthUTF16(clipped))
	}
}

func TestRenderMemoRowLevels(t *testing.T) {
	row := store.Event{
		"ts":      "2026-11-01T10:00:00.000Z",
		"eventId": "memo:default:1",
		"text":    "hello   world\nsecond line",
		"refs":    []string{"go", "native"},
	}
	full := subcmd.RenderMemoRow(row, "full")
	want := "- [2026-11-01T10:00:00.000Z] (memo:default:1) #go #native: hello world second line"
	if full != want {
		t.Fatalf("got %q, want %q", full, want)
	}
}

func TestParsersValidation(t *testing.T) {
	if n, err := subcmd.ParsePositiveInt("12", "--limit"); err != nil || n != 12 {
		t.Fatalf("expected 12, got %d err=%v", n, err)
	}
	if _, err := subcmd.ParsePositiveInt("0", "--limit"); err == nil {
		t.Fatal("expected error for 0")
	}
	if _, err := subcmd.ParsePositiveInt("-5", "--limit"); err == nil {
		t.Fatal("expected error for -5")
	}
	iso, err := subcmd.ParseISOFlag("2026-05-01T00:00:00Z", "--as-of")
	if err != nil || iso != "2026-05-01T00:00:00.000Z" {
		t.Fatalf("unexpected iso: %q err=%v", iso, err)
	}
	if _, err := subcmd.ParseISOFlag("not-a-date", "--as-of"); err == nil {
		t.Fatal("expected error for invalid iso")
	}
}

func TestUsefulAndCommaSeparatedIDs(t *testing.T) {
	ws := t.TempDir()
	s, err := store.Open(store.Config{
		Workspace: ws,
		Env:       map[string]string{"AIOS_NO_WORKSPACE_REGISTRY": "1"},
	})
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	c := &subcmd.Context{
		Ctx:     context.Background(),
		Store:   s,
		Space:   "default",
		Output:  &out,
		Error:   &bytes.Buffer{},
		Storage: func() (string, error) { return "file", nil },
	}
	if err := subcmd.Useful(c, []string{"useful", "ev-1,ev-2", "ev-3"}); err != nil {
		t.Fatalf("useful failed: %v", err)
	}
	if !strings.Contains(out.String(), "Recorded useful marks for 3 event(s).") {
		t.Fatalf("unexpected useful output: %q", out.String())
	}
	if err := subcmd.Useful(c, []string{"useful"}); err == nil {
		t.Fatal("expected usage error for missing event ids")
	}
}

func TestPersonaCapacityLimit(t *testing.T) {
	t.Setenv("AIOS_IDENTITY_HOME", t.TempDir())
	t.Setenv("AIOS_PERSONA_PATH", "")
	t.Setenv("AIOS_PERSONA_MAX_CHARS", "256")
	ws := t.TempDir()
	s, _ := store.Open(store.Config{Workspace: ws, Env: map[string]string{"AIOS_NO_WORKSPACE_REGISTRY": "1"}})
	c := &subcmd.Context{
		Ctx:     context.Background(),
		Store:   s,
		Space:   "default",
		Output:  &bytes.Buffer{},
		Error:   &bytes.Buffer{},
		Storage: func() (string, error) { return "file", nil },
	}
	err := subcmd.Persona(c, []string{"persona", "set", strings.Repeat("x", 257)})
	if se, ok := err.(*subcmd.Error); !ok || se.Code != "AIOS_MEMO_LAYER_LIMIT" {
		t.Fatalf("expected AIOS_MEMO_LAYER_LIMIT, got %T %v", err, err)
	}
}

func TestGUILiveHTTPServerAndValidation(t *testing.T) {
	ws := t.TempDir()
	s, err := store.Open(store.Config{Workspace: ws, Env: map[string]string{"AIOS_NO_WORKSPACE_REGISTRY": "1"}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Append(context.Background(), map[string]any{"storage": "file", "space": "default", "text": "gui live event"}); err != nil {
		t.Fatal(err)
	}
	c := &subcmd.Context{
		Ctx:     context.Background(),
		Store:   s,
		Space:   "default",
		Output:  &bytes.Buffer{},
		Error:   &bytes.Buffer{},
		Storage: func() (string, error) { return "file", nil },
	}
	for _, args := range [][]string{
		{"gui", "--port", "0"},
		{"gui", "--port", "99999"},
		{"gui", "--project"},
		{"gui", "--bogus"},
	} {
		if err := subcmd.GUI(c, args); err == nil {
			t.Fatalf("expected error for %v", args)
		}
	}

	probe, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := probe.Addr().(*net.TCPAddr).Port
	_ = probe.Close()

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	srvCtx := *c
	srvCtx.Ctx = ctx
	var srvOut bytes.Buffer
	srvCtx.Output = &srvOut

	done := make(chan error, 1)
	go func() {
		done <- subcmd.GUI(&srvCtx, []string{"gui", "--port", fmt.Sprintf("%d", port), "--project", "live-test", "--no-open"})
	}()

	baseURL := fmt.Sprintf("http://127.0.0.1:%d", port)
	var resp *http.Response
	for i := 0; i < 30; i++ {
		resp, err = http.Get(baseURL + "/api/health")
		if err == nil {
			break
		}
		time.Sleep(25 * time.Millisecond)
	}
	if err != nil {
		t.Fatalf("gui server did not come up: %v", err)
	}
	body, _ := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK || !strings.Contains(string(body), `"live-test"`) {
		t.Fatalf("unexpected /api/health: status=%d body=%s", resp.StatusCode, body)
	}

	gResp, err := http.Get(baseURL + "/api/genealogy")
	if err != nil {
		t.Fatalf("/api/genealogy failed: %v", err)
	}
	gBody, _ := io.ReadAll(gResp.Body)
	_ = gResp.Body.Close()
	if gResp.StatusCode != http.StatusOK || !strings.Contains(string(gBody), `"eventsCount":1`) {
		t.Fatalf("unexpected /api/genealogy: status=%d body=%s", gResp.StatusCode, gBody)
	}

	hResp, err := http.Get(baseURL + "/")
	if err != nil {
		t.Fatalf("GET / failed: %v", err)
	}
	hBody, _ := io.ReadAll(hResp.Body)
	_ = hResp.Body.Close()
	if hResp.StatusCode != http.StatusOK || !strings.Contains(string(hBody), "__MEMORY_GALAXY_CONFIG__") {
		t.Fatalf("unexpected GET /: status=%d", hResp.StatusCode)
	}

	cancel()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("gui shutdown returned error: %v", err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("gui server did not stop on context cancel")
	}
}
