package transcripts

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/klauspost/compress/zstd"
)

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func writeZstd(t *testing.T, path, content string) {
	t.Helper()
	var buf bytes.Buffer
	enc, err := zstd.NewWriter(&buf)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := enc.Write([]byte(content)); err != nil {
		t.Fatal(err)
	}
	if err := enc.Close(); err != nil {
		t.Fatal(err)
	}
	writeFile(t, path, buf.String())
}

func createOpenCodeFixture(t *testing.T, path string) {
	t.Helper()
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	statements := []string{
		`CREATE TABLE message (id TEXT PRIMARY KEY, session_id TEXT, time_created INTEGER, time_updated INTEGER, data TEXT)`,
		`CREATE TABLE part (id TEXT PRIMARY KEY, message_id TEXT, session_id TEXT, time_created INTEGER, time_updated INTEGER, data TEXT)`,
		`INSERT INTO message VALUES ('m1','s1',1000,1000,'{"role":"user"}')`,
		`INSERT INTO message VALUES ('m2','s1',1001,1001,'{"role":"assistant"}')`,
		`INSERT INTO part VALUES ('p1','m1','s1',1000,1000,'{"type":"text","text":"hello opencode"}')`,
		`INSERT INTO part VALUES ('p2','m2','s1',1001,1001,'{"type":"text","text":"hi user"}')`,
		`INSERT INTO part VALUES ('p3','m2','s1',1002,1002,'{"type":"reasoning","text":"private"}')`,
	}
	for _, stmt := range statements {
		if _, err := db.Exec(stmt); err != nil {
			t.Fatal(err)
		}
	}
}

func fixtureSources(t *testing.T) (string, []SourceSpec) {
	t.Helper()
	root := t.TempDir()
	claude := filepath.Join(root, "claude.jsonl")
	writeFile(t, claude, strings.Join([]string{
		`{"type":"user","sessionId":"claude-s1","timestamp":"2026-01-01T00:00:00Z","message":{"role":"user","content":"hello claude"}}`,
		`{"type":"assistant","sessionId":"claude-s1","timestamp":"2026-01-01T00:00:01Z","message":{"role":"assistant","content":[{"type":"thinking","thinking":"hidden"},{"type":"text","text":"hi back"}]}}`,
	}, "\n")+"\n")
	codexLines := strings.Join([]string{
		`{"timestamp":"2026-01-01T00:00:00Z","type":"session_meta","payload":{"session_id":"codex-s1"}}`,
		`{"timestamp":"2026-01-01T00:00:01Z","type":"response_item","payload":{"type":"message","role":"user","content":[{"type":"input_text","text":"hello codex"}]}}`,
		`{"timestamp":"2026-01-01T00:00:02Z","type":"response_item","payload":{"type":"message","role":"assistant","content":[{"type":"output_text","text":"hi codex"}]}}`,
	}, "\n") + "\n"
	codexPlain := filepath.Join(root, "codex.jsonl")
	writeFile(t, codexPlain, codexLines)
	codexZstd := filepath.Join(root, "rollout.jsonl.zst")
	writeZstd(t, codexZstd, codexLines)
	gemini := filepath.Join(root, "gemini.jsonl")
	writeFile(t, gemini, strings.Join([]string{
		`{"sessionId":"gem-s1","kind":"main"}`,
		`{"$set":{"messages":[{"id":"g1","type":"user","timestamp":"2026-01-01T00:00:00Z","content":[{"text":"hello gemini"}]},{"id":"g2","type":"gemini","timestamp":"2026-01-01T00:00:01Z","content":[{"text":"hi gemini"}]}]}}`,
	}, "\n")+"\n")
	opencode := filepath.Join(root, "opencode.db")
	createOpenCodeFixture(t, opencode)
	return root, []SourceSpec{
		{Client: "claude", Path: claude}, {Client: "codex", Path: codexPlain},
		{Client: "codex", Path: codexZstd}, {Client: "gemini", Path: gemini},
		{Client: "opencode", Path: opencode},
	}
}

func TestSyncAllFourClientsIncrementalRebuildAndQuery(t *testing.T) {
	root, sources := fixtureSources(t)
	derived := filepath.Join(root, "derived")
	ctx := context.Background()
	summary, err := Sync(ctx, root, Options{Sources: sources, DerivedRoot: derived})
	if err != nil {
		t.Fatal(err)
	}
	// claude 2, codex plain 2, codex zstd 2, gemini 2, opencode 2
	if summary.Appended != 10 || summary.Losses != 0 {
		t.Fatalf("unexpected first sync: %+v", summary)
	}
	for _, client := range []string{"claude", "codex", "gemini", "opencode"} {
		rows, err := Query(derived, QueryOptions{Client: client})
		if err != nil || len(rows) == 0 {
			t.Fatalf("query %s: %v %#v", client, err, rows)
		}
		if client == "opencode" {
			rows, _ = Query(derived, QueryOptions{Client: client, Query: "hello opencode"})
			if len(rows) != 1 || rows[0].Role != "user" {
				t.Fatalf("opencode text query: %#v", rows)
			}
		}
	}
	again, err := Sync(ctx, root, Options{Sources: sources, DerivedRoot: derived})
	if err != nil || again.Appended != 0 {
		t.Fatalf("second sync should be incremental no-op: %+v %v", again, err)
	}
	// Append one new Claude record and ensure only it is appended.
	claude := sources[0].Path
	f, err := os.OpenFile(claude, os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = f.WriteString(`{"type":"user","sessionId":"claude-s1","message":{"role":"user","content":"second turn"}}` + "\n")
	_ = f.Close()
	third, err := Sync(ctx, root, Options{Sources: sources, DerivedRoot: derived})
	if err != nil || third.Appended != 1 {
		t.Fatalf("incremental append failed: %+v %v", third, err)
	}
	before, _ := Query(derived, QueryOptions{})
	if len(before) != 11 {
		t.Fatalf("expected 11 records, got %d", len(before))
	}
	// Derived files are rebuildable: delete and rebuild gives the same projection.
	for _, name := range []string{"projection.jsonl", "losses.jsonl", "cursors.json"} {
		if err := os.Remove(filepath.Join(derived, name)); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := Sync(ctx, root, Options{Sources: sources, DerivedRoot: derived}); err != nil {
		t.Fatal(err)
	}
	after, _ := Query(derived, QueryOptions{})
	if len(after) != len(before) {
		t.Fatalf("rebuild mismatch: %d vs %d", len(before), len(after))
	}
	// Query filtering and limit.
	limited, err := Query(derived, QueryOptions{Client: "claude", Limit: 1})
	if err != nil || len(limited) != 1 {
		t.Fatalf("limit query: %#v %v", limited, err)
	}
	bySession, _ := Query(derived, QueryOptions{SessionID: "gem-s1"})
	if len(bySession) != 2 {
		t.Fatalf("gemini session query: %#v", bySession)
	}
	for _, row := range before {
		if strings.Contains(row.Text, "hidden") || strings.Contains(row.Text, "private") {
			t.Fatalf("non-text block leaked: %#v", row)
		}
	}
}

func TestOversizeAndTruncatedRecordsAreExplicitLosses(t *testing.T) {
	root := t.TempDir()
	source := filepath.Join(root, "claude.jsonl")
	big := strings.Repeat("x", 400)
	writeFile(t, source, strings.Join([]string{
		`{"type":"user","sessionId":"s","message":{"role":"user","content":"ok"}}`,
		`{"type":"user","sessionId":"s","message":{"role":"user","content":"` + big + `"}}`,
		`{"type":"user","sessionId":"s","message":{"role":"user","content":"cut off`,
	}, "\n"))
	derived := filepath.Join(root, "derived")
	summary, err := Sync(context.Background(), root, Options{
		Sources: []SourceSpec{{Client: "claude", Path: source}}, DerivedRoot: derived, MaxRecordBytes: 100,
	})
	if err != nil {
		t.Fatal(err)
	}
	if summary.Appended != 1 || summary.Losses != 2 {
		t.Fatalf("expected 1 record and 2 losses: %+v", summary)
	}
	losses, err := Losses(derived)
	if err != nil {
		t.Fatal(err)
	}
	reasons := map[string]bool{}
	for _, loss := range losses {
		reasons[loss.Reason] = true
	}
	if !reasons["record_too_large"] || !reasons["truncated_line"] {
		t.Fatalf("missing explicit loss reasons: %#v", losses)
	}
}

func TestDerivedProjectionStaysOutOfGitStatus(t *testing.T) {
	root := t.TempDir()
	cmd := exec.Command("git", "init", "-q", root)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Skipf("git unavailable: %v %s", err, out)
	}
	source := filepath.Join(t.TempDir(), "claude.jsonl")
	writeFile(t, source, `{"type":"user","sessionId":"s","message":{"role":"user","content":"git check"}}`+"\n")
	if _, err := Sync(context.Background(), root, Options{Sources: []SourceSpec{{Client: "claude", Path: source}}}); err != nil {
		t.Fatal(err)
	}
	status := exec.Command("git", "-C", root, "status", "--porcelain")
	out, err := status.CombinedOutput()
	if err != nil {
		t.Fatal(err)
	}
	if strings.TrimSpace(string(out)) != "" {
		t.Fatalf("projection dirtied git status: %s", out)
	}
}

func TestGeminiRepeatedSetDeduplicatesByMessageID(t *testing.T) {
	root := t.TempDir()
	source := filepath.Join(root, "gemini.jsonl")
	line1 := `{"$set":{"messages":[{"id":"m1","type":"user","content":[{"text":"one"}]}]}}`
	line2 := `{"$set":{"messages":[{"id":"m1","type":"user","content":[{"text":"one"}]},{"id":"m2","type":"gemini","content":[{"text":"two"}]}]}}`
	writeFile(t, source, line1+"\n")
	derived := filepath.Join(root, "derived")
	opts := Options{Sources: []SourceSpec{{Client: "gemini", Path: source}}, DerivedRoot: derived}
	if _, err := Sync(context.Background(), root, opts); err != nil {
		t.Fatal(err)
	}
	f, _ := os.OpenFile(source, os.O_APPEND|os.O_WRONLY, 0o644)
	_, _ = f.WriteString(line2 + "\n")
	_ = f.Close()
	summary, err := Sync(context.Background(), root, opts)
	if err != nil {
		t.Fatal(err)
	}
	if summary.Appended != 1 {
		t.Fatalf("expected only new gemini message, got %+v", summary)
	}
	rows, _ := Query(derived, QueryOptions{Client: "gemini"})
	if len(rows) != 2 {
		t.Fatalf("unexpected gemini rows: %#v", rows)
	}
}

func TestRealLocalSamplesWhenPresent(t *testing.T) {
	home, _ := os.UserHomeDir()
	check := func(client, path string) {
		if path == "" {
			return
		}
		if _, err := os.Stat(path); err != nil {
			t.Logf("%s real sample missing: %s", client, path)
			return
		}
		derived := filepath.Join(t.TempDir(), client)
		_, err := Sync(context.Background(), "", Options{
			Sources:     []SourceSpec{{Client: client, Path: path}},
			DerivedRoot: derived,
			Now:         time.Now,
		})
		if err != nil {
			t.Fatalf("%s real sample parse failed: %v", client, err)
		}
		rows, err := Query(derived, QueryOptions{Client: client})
		if err != nil {
			t.Fatal(err)
		}
		if len(rows) == 0 {
			losses, _ := Losses(derived)
			t.Fatalf("%s real sample produced no records; losses=%#v", client, losses)
		}
		t.Logf("%s real sample parsed %d records", client, len(rows))
	}
	claude := firstMatch(filepath.Join(home, ".claude", "projects"), ".jsonl")
	check("claude", claude)
	gemini := firstMatch(filepath.Join(home, ".gemini", "tmp"), ".jsonl")
	check("gemini", gemini)
	codex := firstMatch("E:/codex-data/sessions", ".jsonl")
	if codex == "" {
		codex = firstMatch(filepath.Join(home, ".codex", "sessions"), ".jsonl")
	}
	check("codex", codex)
	codexZst := smallestMatch("E:/codex-data/sessions", ".jsonl.zst")
	if codexZst != "" {
		derived := filepath.Join(t.TempDir(), "codex-zst")
		if _, err := Sync(context.Background(), "", Options{Sources: []SourceSpec{{Client: "codex", Path: codexZst}}, DerivedRoot: derived}); err != nil {
			t.Fatalf("codex zstd real sample failed: %v", err)
		}
		rows, _ := Query(derived, QueryOptions{Client: "codex"})
		if len(rows) == 0 {
			t.Fatalf("codex zstd sample produced no records")
		}
		t.Logf("codex zstd real sample parsed %d records", len(rows))
	}
	dbPath := filepath.Join(home, ".local", "share", "opencode", "opencode.db")
	if _, err := os.Stat(dbPath); err == nil {
		db, err := openReadOnlyDB(context.Background(), dbPath)
		if err != nil {
			t.Fatal(err)
		}
		defer db.Close()
		var maxRow sql.NullInt64
		if err := db.QueryRow(`SELECT max(rowid) FROM part`).Scan(&maxRow); err != nil {
			t.Fatal(err)
		}
		prev := Cursor{Client: "opencode", Kind: "sqlite", Seq: maxRow.Int64 - 60}
		records, _, _, err := syncOpenCode(context.Background(), "opencode", dbPath, prev, DefaultMaxRecordBytes, time.Now)
		if err != nil {
			t.Fatalf("opencode real sample failed: %v", err)
		}
		if len(records) == 0 {
			t.Fatalf("opencode real sample produced no text records in tail window")
		}
		t.Logf("opencode real sample parsed %d records", len(records))
	} else {
		t.Logf("opencode real sample missing: %s", dbPath)
	}
}

func firstMatch(root, suffix string) string {
	_ = filepath.WalkDir(root, func(path string, entry os.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return nil
		}
		if strings.HasSuffix(strings.ToLower(entry.Name()), suffix) {
			root = path
			return filepath.SkipAll
		}
		return nil
	})
	if strings.HasSuffix(strings.ToLower(root), suffix) {
		return root
	}
	return ""
}

func smallestMatch(root, suffix string) string {
	best, bestSize := "", int64(-1)
	_ = filepath.WalkDir(root, func(path string, entry os.DirEntry, err error) error {
		if err != nil || entry.IsDir() || !strings.HasSuffix(strings.ToLower(entry.Name()), suffix) {
			return nil
		}
		if info, infoErr := entry.Info(); infoErr == nil && (bestSize < 0 || info.Size() < bestSize) {
			best, bestSize = path, info.Size()
		}
		return nil
	})
	return best
}

func TestProjectionRoundTripJSON(t *testing.T) {
	row := Record{EventID: "id", Client: "claude", SessionID: "s", Role: "user", Text: "x"}
	raw, err := json.Marshal(row)
	if err != nil || !strings.Contains(string(raw), `"eventId":"id"`) {
		t.Fatalf("record json: %s %v", raw, err)
	}
}
