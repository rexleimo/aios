package hygiene_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/rexleimo/aios/packages/aios-native/cmd/aios-native/cli/knowledge/memo/subcmd"
	"github.com/rexleimo/aios/packages/aios-native/cmd/aios-native/cli/knowledge/memo/subcmd/hygiene"
	"github.com/rexleimo/aios/packages/aios-native/internal/memory/store"
)

func newTestContext(t *testing.T) (*subcmd.Context, *bytes.Buffer, string) {
	t.Helper()
	ws := t.TempDir()
	s, err := store.Open(store.Config{
		Workspace: ws,
		Env: map[string]string{
			"AIOS_NO_WORKSPACE_REGISTRY": "1",
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	var out, errBuf bytes.Buffer
	ctx := &subcmd.Context{
		Ctx:     context.Background(),
		Store:   s,
		Space:   "default",
		Output:  &out,
		Error:   &errBuf,
		Storage: func() (string, error) { return s.StorageSelection(context.Background()) },
	}
	return ctx, &out, ws
}

func writeFile(t *testing.T, file, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(file), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, []byte(content), 0644); err != nil {
		t.Fatal(err)
	}
}

func TestHygieneSurveyArchiveAndRotate(t *testing.T) {
	c, out, ws := newTestContext(t)
	sessionsRoot := filepath.Join(ws, ".aios", "context-db", "sessions")
	oldTS := time.Now().UTC().Add(-20 * 24 * time.Hour).Format("2006-01-02T15:04:05.000Z")
	freshTS := time.Now().UTC().Add(-1 * time.Hour).Format("2006-01-02T15:04:05.000Z")

	// 1. Stale archivable session
	writeFile(t, filepath.Join(sessionsRoot, "stale-sess", "meta.json"),
		fmt.Sprintf(`{"sessionId":"stale-sess","status":"running","updatedAt":%q}`, oldTS))
	// 2. Old space-level session: must NEVER be marked stale or archived
	writeFile(t, filepath.Join(sessionsRoot, "workspace-memory--default", "meta.json"),
		fmt.Sprintf(`{"sessionId":"workspace-memory--default","status":"running","updatedAt":%q}`, oldTS))
	// 3. Fresh running session with 5 events (will be rotated with --max-events 2)
	writeFile(t, filepath.Join(sessionsRoot, "fresh-sess", "meta.json"),
		fmt.Sprintf(`{"sessionId":"fresh-sess","status":"running","updatedAt":%q}`, freshTS))
	var evLines []string
	for i := 1; i <= 5; i++ {
		evLines = append(evLines, fmt.Sprintf(`{"seq":%d,"ts":%q,"text":"ev-%d"}`, i, freshTS, i))
	}
	writeFile(t, filepath.Join(sessionsRoot, "fresh-sess", "l2-events.jsonl"), strings.Join(evLines, "\n")+"\n")
	// 4. Unknown session (missing meta.json): never archived
	if err := os.MkdirAll(filepath.Join(sessionsRoot, "unknown-sess"), 0755); err != nil {
		t.Fatal(err)
	}

	// Read-only survey (JSON)
	if err := hygiene.Run(c, []string{"hygiene", "--json", "--min-age-days", "7"}); err != nil {
		t.Fatalf("hygiene survey json failed: %v", err)
	}
	var report hygiene.SurveyReport
	if err := json.Unmarshal(out.Bytes(), &report); err != nil {
		t.Fatalf("invalid survey json: %v\n%s", err, out.String())
	}
	if len(report.Sessions) != 4 {
		t.Fatalf("expected 4 sessions, got %d", len(report.Sessions))
	}
	byID := map[string]hygiene.SessionInfo{}
	for _, s := range report.Sessions {
		byID[s.SessionID] = s
	}
	if !byID["stale-sess"].Archivable {
		t.Fatal("stale-sess should be archivable")
	}
	if byID["workspace-memory--default"].Archivable || !byID["workspace-memory--default"].SpaceLevel {
		t.Fatal("space-level session must never be archivable")
	}
	if byID["unknown-sess"].Archivable || byID["unknown-sess"].Status != "unknown" {
		t.Fatal("unknown-sess must not be archivable")
	}
	if byID["fresh-sess"].Archivable {
		t.Fatal("fresh-sess must not be archivable")
	}

	// Apply archive + rotate
	out.Reset()
	if err := hygiene.Run(c, []string{"hygiene", "--archive-stale-sessions", "--rotate-events", "--max-events", "2"}); err != nil {
		t.Fatalf("hygiene apply failed: %v", err)
	}
	if !strings.Contains(out.String(), "hygiene applied: 1 archived, 1 rotated, 0 deleted") {
		t.Fatalf("unexpected apply output:\n%s", out.String())
	}
	if _, err := os.Stat(filepath.Join(ws, ".aios", "context-db", "archive", "sessions", "stale-sess", "meta.json")); err != nil {
		t.Fatalf("stale-sess was not archived: %v", err)
	}
	if _, err := os.Stat(filepath.Join(sessionsRoot, "workspace-memory--default", "meta.json")); err != nil {
		t.Fatalf("space-level session was unexpectedly moved: %v", err)
	}
	keptRaw, err := os.ReadFile(filepath.Join(sessionsRoot, "fresh-sess", "l2-events.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	keptLines := strings.Split(strings.TrimSuffix(string(keptRaw), "\n"), "\n")
	if len(keptLines) != 2 || !strings.Contains(keptLines[0], "ev-4") || !strings.Contains(keptLines[1], "ev-5") {
		t.Fatalf("unexpected kept lines after rotation: %v", keptLines)
	}
	archives, err := filepath.Glob(filepath.Join(sessionsRoot, "fresh-sess", "l2-events.archive-*.jsonl"))
	if err != nil || len(archives) != 1 {
		t.Fatalf("expected 1 rotation archive file, got %v err=%v", archives, err)
	}
	movedRaw, _ := os.ReadFile(archives[0])
	movedLines := strings.Split(strings.TrimSuffix(string(movedRaw), "\n"), "\n")
	if len(movedLines) != 3 || !strings.Contains(movedLines[0], "ev-1") {
		t.Fatalf("unexpected moved lines in archive: %v", movedLines)
	}
}

func TestHygieneConflictAndFlagErrors(t *testing.T) {
	c, _, ws := newTestContext(t)
	oldTS := time.Now().UTC().Add(-15 * 24 * time.Hour).Format("2006-01-02T15:04:05.000Z")
	writeFile(t, filepath.Join(ws, ".aios", "context-db", "sessions", "dup-sess", "meta.json"),
		fmt.Sprintf(`{"sessionId":"dup-sess","status":"running","updatedAt":%q}`, oldTS))
	// Pre-create conflicting archive directory
	if err := os.MkdirAll(filepath.Join(ws, ".aios", "context-db", "archive", "sessions", "dup-sess"), 0755); err != nil {
		t.Fatal(err)
	}
	err := hygiene.Run(c, []string{"hygiene", "--archive-stale-sessions"})
	if se, ok := err.(*subcmd.Error); !ok || se.Code != "AIOS_MEMO_HYGIENE_CONFLICT" {
		t.Fatalf("expected AIOS_MEMO_HYGIENE_CONFLICT, got %T %v", err, err)
	}
	for _, bad := range [][]string{
		{"hygiene", "--unknown"},
		{"hygiene", "--min-age-days", "0"},
		{"hygiene", "--max-events"},
	} {
		if err := hygiene.Run(c, bad); err == nil {
			t.Fatalf("expected usage error for %v", bad)
		}
	}
}
