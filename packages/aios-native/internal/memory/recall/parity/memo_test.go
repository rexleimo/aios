package parity

import (
	"context"
	"fmt"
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
		{"eventId": "latin", "text": "CLIENT_ORDER order-service İ ΟΣ emoji😀 database", "refs": []string{"scripts/order-service.mjs"}, "ts": date},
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

func assertPositiveScores(t *testing.T, rows []store.Event) {
	t.Helper()
	for i, row := range rows {
		if score := number(row["matchScore"]); score <= 0 {
			t.Fatalf("row %d (%s) expected positive matchScore, got %.6f", i, str(row["eventId"]), score)
		}
	}
}

func TestMemoFiltersAndRanking(t *testing.T) {
	for _, storage := range []string{"file", "split"} {
		t.Run(storage, func(t *testing.T) {
			s, _ := fixture(t, storage, testMemoRows())
			setupGovernance(t, s)

			// Feedback boosts "useful" above "ignored", and excludes archived/superseded/private/future.
			got, err := SearchMemoEvents(context.Background(), s, Options{Query: "recall", Limit: 100})
			if err != nil {
				t.Fatal(err)
			}
			assertPositiveScores(t, got)
			ids := eventIDSet(got)
			if !ids["useful"] || !ids["ignored"] || !ids["restored"] || ids["archived"] || ids["original"] || ids["future"] {
				t.Fatalf("unexpected default search IDs: %v", eventIDs(got))
			}
			usefulIdx, ignoredIdx := indexOf(got, "useful"), indexOf(got, "ignored")
			if usefulIdx < 0 || ignoredIdx < 0 || usefulIdx >= ignoredIdx {
				t.Fatalf("useful (%d) should rank above ignored (%d)", usefulIdx, ignoredIdx)
			}

			// Entity boost ranks direct entity match above spread-only match.
			entGot, err := SearchMemoEvents(context.Background(), s, Options{Query: "recall code safety unified database"})
			if err != nil {
				t.Fatal(err)
			}
			assertPositiveScores(t, entGot)
			if len(entGot) < 2 || str(entGot[0]["eventId"]) != "entity-direct" {
				t.Fatalf("entity-direct should rank first, got %v", eventIDs(entGot))
			}

			// CJK recall matches Han phrase + bigrams with strong score.
			cjkGot, err := SearchMemoEvents(context.Background(), s, Options{Query: "统一数据库记忆召回"})
			if err != nil {
				t.Fatal(err)
			}
			if len(cjkGot) == 0 || str(cjkGot[0]["eventId"]) != "cjk" || number(cjkGot[0]["matchScore"]) <= 4.0 {
				t.Fatalf("cjk recall mismatch: %#v", cjkGot)
			}

			// Identifier, Turkish/Greek case, and emoji queries match latin event.
			for _, q := range []string{"CLIENT_ORDER order-service", "İ ΟΣ", "emoji😀 database"} {
				res, err := SearchMemoEvents(context.Background(), s, Options{Query: q})
				if err != nil || len(res) == 0 || str(res[0]["eventId"]) != "latin" {
					t.Fatalf("query %q expected latin match, got %v (err=%v)", q, eventIDs(res), err)
				}
			}

			// Limit=1 caps results.
			lim, err := SearchMemoEvents(context.Background(), s, Options{Query: "recall", Limit: 1})
			if err != nil || len(lim) != 1 {
				t.Fatalf("Limit=1 got %d (err=%v)", len(lim), err)
			}
		})
	}
}

func indexOf(rows []store.Event, id string) int {
	for i, row := range rows {
		if str(row["eventId"]) == id {
			return i
		}
	}
	return -1
}

func TestPrivateTTLAndTemporalAuthority(t *testing.T) {
	rows := testMemoRows()
	for _, tc := range []struct {
		ttl     string
		include bool
	}{{"0", true}, {"1", false}, {"bad", false}, {"-2", false}} {
		t.Run(tc.ttl, func(t *testing.T) {
			s, env := fixture(t, "file", rows)
			env["AIOS_AGENT_PRIVATE_TTL_DAYS"] = tc.ttl
			var err error
			s, err = store.Open(store.Config{Workspace: s.WorkspaceRoot, Env: env})
			if err != nil {
				t.Fatal(err)
			}
			got, err := SearchMemoEvents(context.Background(), s, Options{Query: "recall", Limit: 100, Agent: "agent-a"})
			if err != nil {
				t.Fatal(err)
			}
			assertPositiveScores(t, got)
			found := eventIDSet(got)["private-old"]
			if found != tc.include {
				t.Errorf("TTL=%q old private included=%v want %v", tc.ttl, found, tc.include)
			}
		})
	}
}

func TestLargeRankingCorpus(t *testing.T) {
	rows := []store.Event{}
	for i := 0; i < 257; i++ {
		text := strings.Repeat("recall ", i%9+1) + strings.Repeat("noise ", i%19)
		row := store.Event{"eventId": fmt.Sprintf("event-%03d", i), "text": text, "ts": fmt.Sprintf("2025-01-%02dT%02d:00:00Z", i%28+1, i%24), "seq": i}
		if i%7 == 0 {
			row["entities"] = []string{"recall"}
		}
		rows = append(rows, row)
	}
	s, _ := fixture(t, "file", rows)
	o := Options{Query: "recall", Limit: 300}
	got, err := SearchMemoEvents(context.Background(), s, o)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 257 {
		t.Fatalf("expected 257 results, got %d", len(got))
	}
	assertPositiveScores(t, got)
	// Determinism check across repeated runs.
	got2, err := SearchMemoEvents(context.Background(), s, o)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(eventIDs(got), eventIDs(got2)) {
		t.Fatal("non-deterministic ranking on 257-row corpus")
	}
}

func TestRankingDeterminismAcrossSizes(t *testing.T) {
	random := rand.New(rand.NewSource(57310))
	for _, size := range []int{31, 64, 128, 513} {
		t.Run(fmt.Sprint(size), func(t *testing.T) {
			rows := []store.Event{}
			for i := 0; i < size; i++ {
				row := store.Event{"eventId": fmt.Sprintf("id-%04d", i), "text": strings.Repeat("memory recall ", 1+random.Intn(12)) + strings.Repeat("padding ", random.Intn(55)), "ts": fmt.Sprintf("2025-01-%02dT%02d:00:00Z", 1+random.Intn(28), random.Intn(24)), "seq": i}
				if random.Intn(4) == 0 {
					row["entities"] = []string{"recall"}
				}
				rows = append(rows, row)
			}
			s, _ := fixture(t, "file", rows)
			for _, q := range []string{"memory recall", "memory recall extra", "recall"} {
				got, err := SearchMemoEvents(context.Background(), s, Options{Query: q, Limit: size})
				if err != nil {
					t.Fatal(err)
				}
				if len(got) != size {
					t.Fatalf("size=%d query=%q got %d rows", size, q, len(got))
				}
				assertPositiveScores(t, got)
			}
		})
	}
}

func TestArchiveIdentifierTypes(t *testing.T) {
	s, _ := fixture(t, "file", []store.Event{
		{"text": "recall unnamed", "ts": "2025-01-01T00:00:00Z"},
		{"eventId": "1", "text": "recall numeric-looking id", "ts": "2025-01-01T00:00:00Z"},
	})
	put(t, filepath.Join(s.MemoRoot, "dream", "proposals", "p.json"), `{"kind":"memo.dream-consolidation-proposal","proposalId":"p","actions":[{},{"eventId":null},{"eventId":1}]}`)
	put(t, filepath.Join(s.MemoRoot, "dream", "governance", "events.jsonl"), jsonLines([]store.Event{{"kind": "memo.dream-governance-receipt", "proposalId": "p", "action": "archive", "decision": "ALLOW", "at": "2025-01-02T00:00:00Z"}}))
	got, err := SearchMemoEvents(context.Background(), s, Options{Query: "recall"})
	if err != nil {
		t.Fatal(err)
	}
	// Numeric eventId 1 in archive action archives string eventId "1", leaving only the unnamed event.
	if len(got) != 1 || str(got[0]["text"]) != "recall unnamed" {
		t.Fatalf("expected only unnamed event after archiving id 1, got %#v", got)
	}
}
