package parity

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/rexleimo/aios/packages/aios-native/internal/memory/recall"
	"github.com/rexleimo/aios/packages/aios-native/internal/memory/store"
)

type Options = recall.Options
type Result = recall.Result

var Search = recall.Search
var SearchMemoEvents = recall.SearchMemoEvents
var TokenizeForMatch = recall.TokenizeForMatch

func str(value any) string {
	if value == nil {
		return ""
	}
	return fmt.Sprint(value)
}

func number(value any) float64 {
	if n, ok := value.(float64); ok {
		return n
	}
	return 0
}

func fallback(value, other string) string {
	if value == "" {
		return other
	}
	return value
}

func put(t *testing.T, path, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0644); err != nil {
		t.Fatal(err)
	}
}

func jsonLines(rows []store.Event) string {
	var result strings.Builder
	for _, row := range rows {
		encoded, _ := json.Marshal(row)
		result.Write(encoded)
		result.WriteByte('\n')
	}
	return result.String()
}

func fixture(t *testing.T, storage string, rows []store.Event) (*store.Store, map[string]string) {
	t.Helper()
	root := t.TempDir()
	env := map[string]string{
		"AIOS_HOME":                   filepath.Join(root, "home"),
		"AIOS_NO_WORKSPACE_REGISTRY":  "1",
		"AIOS_PROJECT_STATE_DIR":      filepath.Join(root, "state"),
		"AIOS_AGENT_PRIVATE_TTL_DAYS": "30",
	}
	s, err := store.Open(store.Config{Workspace: root, Env: env})
	if err != nil {
		t.Fatal(err)
	}
	put(t, filepath.Join(s.MemoRoot, "config.json"), `{"active":"`+storage+`"}`)
	if storage == "file" {
		put(t, filepath.Join(s.MemoRoot, "file", "events.jsonl"), jsonLines(rows))
	} else {
		for i, row := range rows {
			encoded, _ := json.Marshal(row)
			put(t, filepath.Join(s.MemoRoot, "split", "events", fallback(str(row["spaceKey"]), "default"), fmt.Sprintf("%05d.json", i+1)), string(encoded))
		}
	}
	return s, env
}

func TestTokenization(t *testing.T) {
	cases := []struct {
		input string
		want  []string
	}{
		{"English CLIENT_ORDER order-service x 1 12", []string{"english", "client_order", "order-service", "12"}},
		{"İ I ΟΣ ΣΟ ΟΣΑ", []string{"ος", "σο", "οσα"}},
		{"a.b-c _", []string{"a.b-c"}},
		{"中文统一召回搜索", []string{"中文统一召回搜索", "中文", "文统", "统一", "一召", "召回", "回搜", "搜索"}},
		{"中文 中文 abc 数据库", []string{"中文", "abc", "数据库", "数据", "据库"}},
		{"中文测试 test中文 foo中文 bar中文", []string{"foo中文", "中文测试", "中文", "文测", "测试"}},
	}
	for _, tc := range cases {
		got, err := TokenizeForMatch(tc.input)
		if err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(got, tc.want) {
			t.Errorf("%q: got %q want %q", tc.input, got, tc.want)
		}
	}
}

func TestAllSourcesSearch(t *testing.T) {
	for _, storage := range []string{"file", "split"} {
		t.Run(storage, func(t *testing.T) {
			rows := []store.Event{
				{"eventId": "memo-z", "text": "unified recall 中文数据 CLIENT_ORDER İ ΟΣ", "ts": "2025-11-01T00:00:00Z", "refs": []string{"scripts/unified.mjs"}},
				{"eventId": "memo-a", "text": "unified recall implementation", "ts": "2025-10-01T00:00:00Z"},
			}
			s, _ := fixture(t, storage, rows)
			put(t, filepath.Join(s.MemoRoot, storage, "pinned", "default.md"), "# Rules\nunified recall pinned\n中文数据")
			files := map[string]string{
				"README.md":                       "unified recall\n" + strings.Repeat("prefix😀 ", 30) + "CLIENT_ORDER\n" + strings.Repeat("end ", 90),
				"docs/a.md":                       "unified recall 中文数据 İ ΟΣ",
				"docs/plans/plan.md":              "unified recall plan",
				"docs/superpowers/plans/other.md": "unified recall roadmap",
				"docs-site/page.mdx":              "unified recall docs",
				"scripts/recall.mjs":              "unified recall CLIENT_ORDER",
				"packages/demo/native.go":         "unified recall excluded Go extension",
				"scripts/node_modules/skip.js":    "unified recall",
				"scripts/huge.js":                 strings.Repeat("unified recall ", 25000),
			}
			for path, text := range files {
				put(t, filepath.Join(s.WorkspaceRoot, filepath.FromSlash(path)), text)
			}
			index := filepath.Join(s.StateRoot, "context-db", "index")
			put(t, filepath.Join(index, "events.jsonl"), jsonLines([]store.Event{
				{"eventId": "ctx-e", "sessionId": "s1", "agent": "agent", "project": "p", "text": "unified recall 中文数据", "refs": []string{"scripts/unified.mjs"}, "ts": "2025-11-02T00:00:00Z", "role": "assistant", "kind": "message"},
				{"sessionId": "s2", "seq": 4, "text": "CLIENT_ORDER", "agent": "other"},
			})+"{malformed\nnull\n[]\n")
			put(t, filepath.Join(index, "checkpoints.jsonl"), jsonLines([]store.Event{
				{"checkpointId": "ctx-c", "sessionId": "s1", "agent": "agent", "project": "p", "summary": "unified recall checkpoint", "status": "done", "artifacts": []string{"docs/plans/plan.md"}, "refs": []string{"trace"}},
			}))

			// Default search returns ranked hits across memory, contextdb, docs, plans, and code; skips node_modules and huge files.
			all, err := Search(context.Background(), s, Options{Query: "unified recall", Limit: 50})
			if err != nil {
				t.Fatal(err)
			}
			sourcesSeen := map[string]bool{}
			for i, r := range all {
				sourcesSeen[r.Source] = true
				if i > 0 && all[i-1].Score < r.Score-1e-12 {
					t.Fatalf("results not sorted by score at %d", i)
				}
				if strings.Contains(r.Path, "node_modules") || strings.Contains(r.Path, "huge.js") {
					t.Fatalf("excluded file appeared in results: %+v", r)
				}
			}
			for _, src := range []string{"memory", "contextdb", "docs", "plans", "code"} {
				if !sourcesSeen[src] {
					t.Errorf("expected source %q in unified search results, saw %v", src, sourcesSeen)
				}
			}

			// Limit=3 caps unified results.
			capped, err := Search(context.Background(), s, Options{Query: "unified recall", Limit: 3, Sources: []string{"all", "memo"}})
			if err != nil || len(capped) != 3 {
				t.Fatalf("Limit=3 got %d (err=%v)", len(capped), err)
			}

			// Source subset filter isolates docs/plans/code.
			subset, err := Search(context.Background(), s, Options{Query: "unified recall", Limit: 100, Sources: []string{"docs", "plans", "code"}})
			if err != nil || len(subset) == 0 {
				t.Fatalf("subset search failed: %v", err)
			}
			for _, r := range subset {
				if r.Source != "docs" && r.Source != "plans" && r.Source != "code" {
					t.Fatalf("unexpected source %q in subset search", r.Source)
				}
			}

			// Unicode queries return hits.
			for _, q := range []string{"中文数据", "CLIENT_ORDER", "İ ΟΣ"} {
				res, err := Search(context.Background(), s, Options{Query: q})
				if err != nil || len(res) == 0 {
					t.Fatalf("query %q returned %d hits (err=%v)", q, len(res), err)
				}
			}

			// ContextDB filters: SessionID includes s1, ExcludeSessionID excludes s1.
			ctxInc, err := Search(context.Background(), s, Options{Query: "unified recall", Sources: []string{"contextdb"}, Project: "p", SessionID: "s1", Agent: "agent"})
			if err != nil || len(ctxInc) != 2 {
				t.Fatalf("contextdb s1 filter got %d (err=%v)", len(ctxInc), err)
			}
			ctxExc, err := Search(context.Background(), s, Options{Query: "unified recall", Sources: []string{"contextdb"}, ExcludeSessionID: "s1"})
			if err != nil || len(ctxExc) != 0 {
				t.Fatalf("contextdb exclude s1 got %d (err=%v)", len(ctxExc), err)
			}
		})
	}
}

func TestErrorsLimitsAndCancellation(t *testing.T) {
	s, _ := fixture(t, "file", nil)
	for _, options := range []Options{{Query: ""}, {Query: "x", Sources: []string{"invalid"}}} {
		if _, err := Search(context.Background(), s, options); err == nil {
			t.Fatal("invalid request accepted")
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := Search(ctx, s, Options{Query: "recall"}); err != context.Canceled {
		t.Fatalf("cancel: %v", err)
	}
	put(t, filepath.Join(s.MemoRoot, "file", "events.jsonl"), "{bad json\n")
	if _, err := Search(context.Background(), s, Options{Query: "recall", Sources: []string{"memory"}}); err == nil {
		t.Fatal("malformed canonical events accepted")
	}
}

func TestContextLegacyRootAndSourceCaps(t *testing.T) {
	s, _ := fixture(t, "file", nil)
	rows := []store.Event{}
	for i := 0; i < 120; i++ {
		rows = append(rows, store.Event{"eventId": fmt.Sprintf("id-%03d", i), "text": "recall", "sessionId": "legacy"})
	}
	put(t, filepath.Join(s.WorkspaceRoot, "memory", "context-db", "index", "events.jsonl"), jsonLines(rows))
	for _, tc := range []struct{ limit, wantMax int }{{1, 1}, {20, 20}, {1000, 120}} {
		got, err := Search(context.Background(), s, Options{Query: "recall", Limit: tc.limit, Sources: []string{"contextdb"}})
		if err != nil {
			t.Fatal(err)
		}
		if len(got) == 0 || len(got) > tc.wantMax {
			t.Fatalf("limit=%d got %d results (want 1..%d)", tc.limit, len(got), tc.wantMax)
		}
	}
	put(t, filepath.Join(s.StateRoot, "context-db", "index", "events.jsonl"), strings.Repeat(" ", 16*1024*1024+1))
	got, err := Search(context.Background(), s, Options{Query: "recall", Sources: []string{"contextdb"}})
	if err != nil || len(got) != 0 {
		t.Fatalf("new context root / 16MiB cap: got %v err %v", got, err)
	}
}
