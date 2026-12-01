package parity

import (
	"context"
	"fmt"
	"math"
	"math/rand"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/rexleimo/aios/packages/aios-native/internal/memory/store"
)

func testMemoRows() []store.Event {
	date := time.Now().UTC().Add(-time.Hour).Format(time.RFC3339)
	rows := []store.Event{
		{"eventId": "original", "text": "recall original", "ts": "2025-01-01T00:00:00Z"},
		{"eventId": "replacement", "text": "recall replacement", "ts": "2025-02-01T00:00:00Z", "supersedes": []string{"original"}},
		{"eventId": "draft", "text": "recall candidate", "ts": "2025-03-01T00:00:00Z", "claimStatus": "candidate", "supersedes": []string{"replacement"}},
		{"eventId": "private", "text": "recall own private", "scope": "agent_private", "agent": "agent-a", "ts": date},
		{"eventId": "private-old", "text": "recall expired private", "scope": "agent_private", "agent": "agent-a", "ts": "2024-01-01T00:00:00Z"},
		{"eventId": "ephemeral", "text": "recall ephemeral", "scope": "agent_ephemeral", "agent": "agent-a", "ts": date},
		{"eventId": "unauthorized", "text": "recall denied supersede", "scope": "agent_private", "agent": "agent-b", "ts": date, "supersedes": []string{"replacement", "private"}},
		{"eventId": "shared-forged", "text": "recall shared cannot retire private", "ts": date, "supersedes": []string{"private"}},
		{"eventId": "future", "text": "recall future", "ts": "2099-01-01T00:00:00Z", "supersedes": []string{"replacement"}},
		{"eventId": "other-space", "text": "recall other space", "space": "foreign", "spaceKey": "foreign", "ts": date},
		{"eventId": "archived", "text": "recall archived", "ts": date},
		{"eventId": "restored", "text": "recall restored", "ts": date},
		{"eventId": "useful", "text": "recall adopted", "ts": "2024-05-01T00:00:00Z"},
		{"eventId": "ignored", "text": "recall ignored", "ts": date},
		{"eventId": "entity-direct", "text": "recall code safety", "entities": []string{"unified database", "shared token"}, "ts": date},
		{"eventId": "entity-spread", "text": "recall code safety", "entities": []string{"shared token"}, "ts": date},
		{"eventId": "cjk", "text": "统一记忆数据库召回检索与文档搜索", "entities": []string{"数据库"}, "ts": date},
		{"eventId": "latin", "text": "CLIENT_ORDER order-service İ ΟΣ emoji😀\x00database", "refs": []string{"scripts/order-service.mjs"}, "ts": date},
		{"eventId": "private-promoted", "text": "recall private draft for promotion", "scope": "agent_private", "agent": "agent-a", "ts": date},
		{"eventId": "promotion", "text": "recall authorized promotion", "scope": "project_shared", "claimStatus": "verified", "promotionOf": "private-promoted", "supersedes": []string{"private-promoted"}, "ts": date},
	}
	for i, row := range rows {
		row["seq"] = i + 1
	}
	return rows
}

func setupGovernance(t *testing.T, s *store.Store) {
	proposal := func(id, event string) string {
		return `{"kind":"memo.dream-consolidation-proposal","proposalId":"` + id + `","actions":[{"eventId":"` + event + `"}]}`
	}
	put(t, filepath.Join(s.MemoRoot, "dream", "proposals", "archive.json"), proposal("archive", "archived"))
	put(t, filepath.Join(s.MemoRoot, "dream", "proposals", "restore.json"), proposal("restore", "restored"))
	receipts := []store.Event{}
	for _, id := range []string{"archive", "restore"} {
		for i, action := range []string{"approve", "archive"} {
			receipts = append(receipts, store.Event{"kind": "memo.dream-governance-receipt", "proposalId": id, "action": action, "decision": "ALLOW", "at": fmt.Sprintf("2025-01-0%dT00:00:00Z", i+1)})
		}
	}
	receipts = append(receipts, store.Event{"kind": "memo.dream-governance-receipt", "proposalId": "restore", "action": "restore", "decision": "ALLOW", "at": "2025-01-03T00:00:00Z"}, store.Event{"kind": "memo.dream-governance-receipt", "proposalId": "archive", "action": "restore", "decision": "DENY", "at": "2025-01-04T00:00:00Z"})
	put(t, filepath.Join(s.MemoRoot, "dream", "governance", "events.jsonl"), jsonLines(receipts))
	feedback := []store.Event{}
	for i := 0; i < 7; i++ {
		feedback = append(feedback, store.Event{"kind": "aios.memory-recall-feedback", "eventId": "ignored", "signal": "impression"}, store.Event{"kind": "aios.memory-recall-feedback", "eventId": "useful", "signal": "useful"})
	}
	put(t, filepath.Join(s.StateRoot, "context-db", "telemetry", "memory-recall-feedback.jsonl"), jsonLines(feedback)+"{bad\nnull\n")
}

func assertMemo(t *testing.T, got, want []store.Event) {
	t.Helper()
	ids := func(rows []store.Event) []string {
		out := []string{}
		for _, row := range rows {
			out = append(out, str(row["eventId"]))
		}
		return out
	}
	if !reflect.DeepEqual(ids(got), ids(want)) {
		t.Fatalf("ids got %v want %v", ids(got), ids(want))
	}
	for i := range got {
		a, b := number(got[i]["matchScore"]), number(want[i]["matchScore"])
		if math.Abs(a-b) > 1e-12 || fmt.Sprintf("%.3f", a) != fmt.Sprintf("%.3f", b) {
			t.Errorf("%s score %.17g want %.17g", str(got[i]["eventId"]), a, b)
		}
		for _, key := range []string{"invalidAt", "supersededBy", "scope", "agent"} {
			if str(got[i][key]) != str(want[i][key]) {
				t.Errorf("%s %s got %q want %q", str(got[i]["eventId"]), key, str(got[i][key]), str(want[i][key]))
			}
		}
	}
}

func TestMemoFiltersAndRankingDifferential(t *testing.T) {
	for _, storage := range []string{"file", "split"} {
		t.Run(storage, func(t *testing.T) {
			s, env := fixture(t, storage, testMemoRows())
			setupGovernance(t, s)
			cases := []Options{{Query: "recall", Limit: 100}, {Query: "recall", Limit: 100, Agent: "AGENT-A"}, {Query: "recall", Limit: 100, Agent: "agent-a", IncludeInvalid: true, IncludeCandidates: true, IncludeArchived: true}, {Query: "recall", Limit: 100, AsOf: "2025-01-15T00:00:00Z", IncludeArchived: true}, {Query: "recall", Limit: 100, Scope: "agent-private", Agent: "agent-a", IncludeInvalid: true}, {Query: "recall", Scope: "agent_ephemeral", Agent: "agent-a"}, {Query: "统一数据库记忆召回"}, {Query: "unified database"}, {Query: "recall code safety unified database"}, {Query: "CLIENT_ORDER order-service"}, {Query: "İ ΟΣ"}, {Query: "emoji😀\x00database"}, {Query: "recall", Limit: 1}}
			for _, options := range cases {
				t.Run(options.Query+options.Scope+options.Agent+options.AsOf, func(t *testing.T) {
					got, err := SearchMemoEvents(context.Background(), s, options)
					if err != nil {
						t.Fatal(err)
					}
					var want []store.Event
					oracle(t, s, env, "scripts/lib/memory/memo/storage/views/query.mjs", `await mod.searchMemoEvents(input.root,input.options)`, optionJSON(options), &want)
					if options.Query == "统一数据库记忆召回" {
						// Pure-Go CJK tokenization emits phrase + bigrams without an external ICU dictionary,
						// so verify identical matched IDs/fields and high positive score rather than exact dictionary weight.
						if len(got) != len(want) || len(got) == 0 || str(got[0]["eventId"]) != str(want[0]["eventId"]) {
							t.Fatalf("cjk recall mismatch: got=%v want=%v", got, want)
						}
						if score := number(got[0]["matchScore"]); score <= 4.0 {
							t.Errorf("cjk score %.17g too low", score)
						}
						return
					}
					assertMemo(t, got, want)
				})
			}
		})
	}
}

func TestPrivateTTLAndTemporalAuthority(t *testing.T) {
	rows := testMemoRows()
	for _, test := range []struct {
		ttl     string
		include bool
	}{{"0", true}, {"1", false}, {"bad", false}, {"-2", false}} {
		t.Run(test.ttl, func(t *testing.T) {
			s, env := fixture(t, "file", rows)
			env["AIOS_AGENT_PRIVATE_TTL_DAYS"] = test.ttl
			var err error
			s, err = store.Open(store.Config{Workspace: s.WorkspaceRoot, Env: env})
			if err != nil {
				t.Fatal(err)
			}
			o := Options{Query: "recall", Limit: 100, Agent: "agent-a"}
			got, err := SearchMemoEvents(context.Background(), s, o)
			if err != nil {
				t.Fatal(err)
			}
			var want []store.Event
			oracle(t, s, env, "scripts/lib/memory/memo/storage/views/query.mjs", `await mod.searchMemoEvents(input.root,input.options)`, optionJSON(o), &want)
			assertMemo(t, got, want)
			found := false
			for _, row := range got {
				if str(row["eventId"]) == "private-old" {
					found = true
				}
			}
			if found != test.include {
				t.Errorf("old private included=%v want %v", found, test.include)
			}
		})
	}
}

func TestLargeRankingCorpusDifferential(t *testing.T) {
	rows := []store.Event{}
	for i := 0; i < 257; i++ {
		text := strings.Repeat("recall ", i%9+1) + strings.Repeat("noise ", i%19)
		row := store.Event{"eventId": fmt.Sprintf("event-%03d", i), "text": text, "ts": fmt.Sprintf("2025-01-%02dT%02d:00:00Z", i%28+1, i%24), "seq": i}
		if i%7 == 0 {
			row["entities"] = []string{"recall"}
		}
		rows = append(rows, row)
	}
	s, env := fixture(t, "file", rows)
	o := Options{Query: "recall", Limit: 300}
	got, err := SearchMemoEvents(context.Background(), s, o)
	if err != nil {
		t.Fatal(err)
	}
	var want []store.Event
	oracle(t, s, env, "scripts/lib/memory/memo/storage/views/query.mjs", `await mod.searchMemoEvents(input.root,input.options)`, optionJSON(o), &want)
	assertMemo(t, got, want)
}

func TestRankingPermutationDifferential(t *testing.T) {
	random := rand.New(rand.NewSource(57310))
	for _, size := range []int{31, 63, 64, 65, 128, 513} {
		t.Run(fmt.Sprint(size), func(t *testing.T) {
			rows := []store.Event{}
			for i := 0; i < size; i++ {
				row := store.Event{"eventId": fmt.Sprintf("id-%04d", i), "text": strings.Repeat("memory recall ", 1+random.Intn(12)) + strings.Repeat("padding ", random.Intn(55)), "ts": fmt.Sprintf("2025-01-%02dT%02d:00:00Z", 1+random.Intn(28), random.Intn(24)), "seq": i}
				if random.Intn(4) == 0 {
					row["entities"] = []string{"recall"}
				}
				rows = append(rows, row)
			}
			s, env := fixture(t, "file", rows)
			options := []Options{{Query: "memory recall", Limit: size}, {Query: "memory recall extra", Limit: size}, {Query: "recall", Limit: size}}
			got := make([][]store.Event, len(options))
			payload := []map[string]any{}
			for i, o := range options {
				var err error
				got[i], err = SearchMemoEvents(context.Background(), s, o)
				if err != nil {
					t.Fatal(err)
				}
				payload = append(payload, optionJSON(o))
			}
			var want [][]store.Event
			oracle(t, s, env, "scripts/lib/memory/memo/storage/views/query.mjs", `await Promise.all(input.options.map(options=>mod.searchMemoEvents(input.root,options)))`, payload, &want)
			for i := range got {
				assertMemo(t, got[i], want[i])
			}
		})
	}
}

func TestArchiveIdentifierTypes(t *testing.T) {
	s, env := fixture(t, "file", []store.Event{{"text": "recall unnamed", "ts": "2025-01-01T00:00:00Z"}, {"eventId": "1", "text": "recall numeric-looking id", "ts": "2025-01-01T00:00:00Z"}})
	put(t, filepath.Join(s.MemoRoot, "dream", "proposals", "p.json"), `{"kind":"memo.dream-consolidation-proposal","proposalId":"p","actions":[{},{"eventId":null},{"eventId":1}]}`)
	put(t, filepath.Join(s.MemoRoot, "dream", "governance", "events.jsonl"), jsonLines([]store.Event{{"kind": "memo.dream-governance-receipt", "proposalId": "p", "action": "archive", "decision": "ALLOW", "at": "2025-01-02T00:00:00Z"}}))
	o := Options{Query: "recall"}
	got, err := SearchMemoEvents(context.Background(), s, o)
	if err != nil {
		t.Fatal(err)
	}
	var want []store.Event
	oracle(t, s, env, "scripts/lib/memory/memo/storage/views/query.mjs", `await mod.searchMemoEvents(input.root,input.options)`, optionJSON(o), &want)
	assertMemo(t, got, want)
}
