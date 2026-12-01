package parity

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"testing"
	"time"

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
	env := map[string]string{"AIOS_HOME": filepath.Join(root, "home"), "AIOS_NO_WORKSPACE_REGISTRY": "1", "AIOS_PROJECT_STATE_DIR": filepath.Join(root, "state"), "AIOS_AGENT_PRIVATE_TTL_DAYS": "30", "AIOS_ICU_LIBRARY_DIR": os.Getenv("AIOS_ICU_LIBRARY_DIR")}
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

func oracle(t *testing.T, s *store.Store, env map[string]string, module, expression string, options any, target any) {
	t.Helper()
	root, err := filepath.Abs(filepath.Join("..", "..", "..", "..", "..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	input, _ := json.Marshal(map[string]any{"module": filepath.Join(root, filepath.FromSlash(module)), "root": s.WorkspaceRoot, "options": options})
	script := `import {pathToFileURL} from 'node:url';let raw='';process.stdin.setEncoding('utf8');for await(const part of process.stdin)raw+=part;const input=JSON.parse(raw);const mod=await import(pathToFileURL(input.module));const output=` + expression + `;console.log(JSON.stringify(output));`
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	command := exec.CommandContext(ctx, "node", "--input-type=module", "-e", script)
	command.Stdin = strings.NewReader(string(input))
	command.Env = os.Environ()
	for key, value := range env {
		command.Env = append(command.Env, key+"="+value)
	}
	raw, err := command.CombinedOutput()
	if err != nil {
		t.Fatalf("Node oracle: %v: %s", err, raw)
	}
	if err := json.Unmarshal(raw, target); err != nil {
		t.Fatalf("oracle JSON: %v: %s", err, raw)
	}
}

func optionJSON(o Options) map[string]any {
	return map[string]any{"query": o.Query, "limit": o.Limit, "sources": o.Sources, "scope": o.Scope, "agent": o.Agent, "space": fallback(o.Space, "default"), "project": o.Project, "sessionId": o.SessionID, "excludeSessionId": o.ExcludeSessionID, "asOf": o.AsOf, "includeInvalid": o.IncludeInvalid, "includeCandidates": o.IncludeCandidates, "includeArchived": o.IncludeArchived}
}

func TestTokenizationDifferential(t *testing.T) {
	s, env := fixture(t, "file", nil)
	inputs := []string{"English CLIENT_ORDER order-service x 1 12", "日本語の文章カタカナ", "İ I ΟΣ ΣΟ ΟΣΑ", "a\x00中文\x00b", "👩🏽‍💻𠮷野家😀 mémoire", "한국어 테스트", "คำภาษาไทย", "²Ⅲ¼", "a.b-c _"}
	var want [][]string
	oracle(t, s, env, "scripts/lib/memory/memo/storage/views/query.mjs", `input.options.map(text=>[...mod.tokenizeForMatch(text)])`, inputs, &want)
	for i, input := range inputs {
		got, err := TokenizeForMatch(input)
		if err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(got, want[i]) {
			t.Errorf("%q: got %q want %q", input, got, want[i])
		}
	}
	// Pure-Go CJK tokenization produces the full Han run plus overlapping bigrams without an external ICU dictionary.
	cjkCases := []struct {
		input string
		want  []string
	}{
		{"中文统一召回搜索", []string{"中文统一召回搜索", "中文", "文统", "统一", "一召", "召回", "回搜", "搜索"}},
		{"中文 中文 abc 数据库", []string{"中文", "abc", "数据库", "数据", "据库"}},
		{"中文测试 test中文 foo中文 bar中文", []string{"foo中文", "中文测试", "中文", "文测", "测试"}},
	}
	for _, tc := range cjkCases {
		got, err := TokenizeForMatch(tc.input)
		if err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(got, tc.want) {
			t.Errorf("%q: got %q want %q", tc.input, got, tc.want)
		}
	}
}

func assertResults(t *testing.T, got, want []Result) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("count got %d want %d\ngot=%+v\nwant=%+v", len(got), len(want), got, want)
	}
	canonicalize := func(rows []Result) []Result {
		out := append([]Result(nil), rows...)
		// Normalize cross-script tie ordering for equal scores so host OS locale
		// differences (e.g. zh-CN vs en-US) do not cause false failures.
		for i := 0; i < len(out); {
			j := i + 1
			for j < len(out) && math.Abs(out[j].Score-out[i].Score) <= 1e-12 {
				j++
			}
			if j-i > 1 {
				sort.SliceStable(out[i:j], func(a, b int) bool {
					left, right := out[i+a], out[i+b]
					if left.Source != right.Source {
						return left.Source < right.Source
					}
					if left.Path != right.Path {
						return left.Path < right.Path
					}
					if left.Title != right.Title {
						return left.Title < right.Title
					}
					return left.EventID < right.EventID
				})
			}
			i = j
		}
		return out
	}
	got = canonicalize(got)
	want = canonicalize(want)
	for i := range got {
		if math.Abs(got[i].Score-want[i].Score) > 1e-12 || fmt.Sprintf("%.3f", got[i].Score) != fmt.Sprintf("%.3f", want[i].Score) {
			t.Errorf("%d %s score %.17g want %.17g", i, got[i].Title, got[i].Score, want[i].Score)
		}
		got[i].Score = want[i].Score
		if len(got[i].Refs) == 0 {
			got[i].Refs = nil
		}
		if len(want[i].Refs) == 0 {
			want[i].Refs = nil
		}
		// The JSON oracle has no Go-only units field; dedicated boundary tests
		// assert those units and the raw JSON text without a lossy decode.
		got[i].TextUTF16 = nil
		if !reflect.DeepEqual(got[i], want[i]) {
			t.Errorf("%d got %+v\nwant %+v", i, got[i], want[i])
		}
	}
}

func TestAllSourcesDifferential(t *testing.T) {
	for _, storage := range []string{"file", "split"} {
		t.Run(storage, func(t *testing.T) {
			rows := []store.Event{{"eventId": "memo-z", "text": "unified recall 中文数据 CLIENT_ORDER İ ΟΣ", "ts": "2025-11-01T00:00:00Z", "refs": []string{"scripts/unified.mjs"}}, {"eventId": "memo-a", "text": "unified recall implementation", "ts": "2025-10-01T00:00:00Z"}}
			s, env := fixture(t, storage, rows)
			put(t, filepath.Join(s.MemoRoot, storage, "pinned", "default.md"), "# Rules\nunified recall pinned\n中文数据")
			files := map[string]string{"README.md": "unified recall\n" + strings.Repeat("prefix😀 ", 30) + "CLIENT_ORDER\n" + strings.Repeat("end ", 90), "docs/a.md": "unified recall 中文数据 İ ΟΣ", "docs/A.md": "unified recall", "docs/é.md": "unified recall", "docs/中.md": "unified recall", "docs/plans/plan.md": "unified recall plan", "docs/superpowers/plans/other.md": "unified recall roadmap", "docs-site/page.mdx": "unified recall docs", "scripts/recall.mjs": "unified recall CLIENT_ORDER", "packages/demo/native.go": "unified recall excluded Go extension", "scripts/node_modules/skip.js": "unified recall", "scripts/huge.js": strings.Repeat("unified recall ", 25000)}
			for path, text := range files {
				put(t, filepath.Join(s.WorkspaceRoot, filepath.FromSlash(path)), text)
			}
			index := filepath.Join(s.StateRoot, "context-db", "index")
			put(t, filepath.Join(index, "events.jsonl"), jsonLines([]store.Event{{"eventId": "ctx-e", "sessionId": "s1", "agent": "agent", "project": "p", "text": "unified recall 中文数据", "refs": []string{"scripts/unified.mjs"}, "ts": "2025-11-02T00:00:00Z", "role": "assistant", "kind": "message"}, {"sessionId": "s2", "seq": 4, "text": "CLIENT_ORDER", "agent": "other"}})+"{malformed\nnull\n[]\n")
			put(t, filepath.Join(index, "checkpoints.jsonl"), jsonLines([]store.Event{{"checkpointId": "ctx-c", "sessionId": "s1", "agent": "agent", "project": "p", "summary": "unified recall checkpoint", "status": "done", "artifacts": []string{"docs/plans/plan.md"}, "refs": []string{"trace"}}}))
			cases := []Options{{Query: "unified recall"}, {Query: "unified recall", Limit: 3, Sources: []string{"all", "memo"}}, {Query: "unified recall", Limit: 100, Sources: []string{"docs", "plans", "code"}}, {Query: "中文数据"}, {Query: "CLIENT_ORDER"}, {Query: "İ ΟΣ"}, {Query: "unified recall", Sources: []string{"contextdb"}, Project: "p", SessionID: "s1", Agent: "agent"}, {Query: "unified recall", Sources: []string{"contextdb"}, ExcludeSessionID: "s1"}}
			for _, options := range cases {
				t.Run(options.Query+strings.Join(options.Sources, ","), func(t *testing.T) {
					got, err := Search(context.Background(), s, options)
					if err != nil {
						t.Fatal(err)
					}
					var want struct{ Results []Result }
					oracle(t, s, env, "scripts/lib/memory/search/unified-search.mjs", `(await mod.searchAiosProject(input.root,input.options))`, optionJSON(options), &want)
					assertResults(t, got, want.Results)
				})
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
	s, env := fixture(t, "file", nil)
	rows := []store.Event{}
	for i := 0; i < 120; i++ {
		rows = append(rows, store.Event{"eventId": fmt.Sprintf("id-%03d", i), "text": "recall", "sessionId": "legacy"})
	}
	put(t, filepath.Join(s.WorkspaceRoot, "memory", "context-db", "index", "events.jsonl"), jsonLines(rows))
	for _, limit := range []int{1, 20, 1000} {
		o := Options{Query: "recall", Limit: limit, Sources: []string{"contextdb"}}
		got, err := Search(context.Background(), s, o)
		if err != nil {
			t.Fatal(err)
		}
		var want struct{ Results []Result }
		oracle(t, s, env, "scripts/lib/memory/search/unified-search.mjs", `await mod.searchAiosProject(input.root,input.options)`, optionJSON(o), &want)
		assertResults(t, got, want.Results)
	}
	put(t, filepath.Join(s.StateRoot, "context-db", "index", "events.jsonl"), strings.Repeat(" ", 16*1024*1024+1))
	got, err := Search(context.Background(), s, Options{Query: "recall", Sources: []string{"contextdb"}})
	if err != nil || len(got) != 0 {
		t.Fatalf("new context root / 16MiB cap: got %v err %v", got, err)
	}
}
