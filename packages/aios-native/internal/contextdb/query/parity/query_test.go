package parity

import (
	"context"
	"encoding/json"
	"fmt"
	"path/filepath"
	"testing"

	"github.com/rexleimo/aios/packages/aios-native/internal/contextdb/query"
	"github.com/rexleimo/aios/packages/aios-native/internal/contextdb/store"
)

func sampleEvents() []R {
	return []R{
		{"seq": 1, "ts": "2026-11-25T08:00:00Z", "role": "user", "kind": "request", "text": "recall database error 中文检索 İ ΟΣ", "refs": []string{"docs/a.md", "trace"}, "turn": R{"turnId": "T1", "parentTurnId": "T0", "turnType": "main", "environment": "test", "workItemRefs": []string{"WI-1"}, "outcome": "correction"}},
		{"seq": 2, "ts": "2026-11-26T08:00:00Z", "role": "assistant", "kind": "analysis", "text": "database error database error details", "refs": []string{"docs/b.md"}},
		{"seq": 3, "ts": "2026-11-26T08:00:00Z", "role": "tool", "kind": "result", "text": "database recall output", "refs": []string{}},
		{"seq": 4, "ts": "2026-11-27T08:00:00Z", "role": "assistant", "kind": "result", "text": "unrelated recent result", "refs": []string{}},
	}
}
func sampleCheckpoints() []R {
	return []R{
		{"seq": 1, "ts": "2026-11-26T08:00:00Z", "status": "blocked", "summary": "recall database error checkpoint 中文检索", "nextActions": []string{"fix database error"}, "artifacts": []string{"docs/a.md"}, "telemetry": R{"verification": R{"result": "failed", "evidence": "test log"}, "retryCount": 2, "failureCategory": "Timeout", "elapsedMs": 125, "cost": R{"inputTokens": 10, "outputTokens": 5, "usd": 0.001}}},
		{"seq": 2, "ts": "2026-11-27T08:00:00Z", "status": "done", "summary": "database fixed", "nextActions": []string{}, "artifacts": []string{"docs/b.md"}, "telemetry": R{"verification": R{"result": "passed"}}},
	}
}
func TestPublicQueriesDifferential(t *testing.T) {
	o := start(t)
	s := newStore(t, o)
	seed(t, o, s, "s1", "project-a", sampleEvents(), sampleCheckpoints())
	seed(t, o, s, "s2", "project-b", sampleEvents(), sampleCheckpoints())
	ctx := context.Background()
	for _, config := range []struct{ enabled, provider string }{{"0", "token"}, {"1", "token"}, {"1", "off"}, {"1", "unknown"}} {
		o.env["CONTEXTDB_SEMANTIC"], o.env["CONTEXTDB_SEMANTIC_PROVIDER"] = config.enabled, config.provider
		s := newStore(t, o)
		for _, kind := range []string{"events", "checkpoints", "memory"} {
			for i, input := range []R{{}, {"query": "database", "limit": 2}, {"query": "database", "limit": 1, "semantic": true, "explain": true}, {"query": "中文检索", "semantic": true, "explain": true}, {"query": "İ ΟΣ", "explain": true}, {"query": "database", "project": "project-a", "sessionId": "s1", "role": "user", "kinds": []string{" request "}, "refs": []string{" docs/a.md ", "trace"}, "statuses": []string{"blocked"}, "scope": "all", "explain": true}, {"query": "absent", "semantic": true, "limit": 3}, {"query": " ", "semantic": true, "explain": true}, {"query": "database", "limit": -2}, {"query": "database", "limit": 2.9}, {"query": "database", "limit": json.Number("2.9")}, {"query": "database", "scope": "invalid"}} {
				t.Run(config.enabled+config.provider+kind+fmt.Sprint(i), func(t *testing.T) {
					var got R
					var err error
					name := "searchEvents"
					switch kind {
					case "events":
						got, err = query.SearchEvents(ctx, s, input)
					case "checkpoints":
						name = "searchCheckpoints"
						got, err = query.SearchCheckpoints(ctx, s, input)
					case "memory":
						name = "searchMemory"
						got, err = query.SearchMemory(ctx, s, input)
					}
					if err != nil {
						t.Fatal(err)
					}
					o.compare(s, name, input, got)
				})
			}
		}
	}
	for _, input := range []R{{}, {"project": "project-a", "limit": 3}, {"sessionId": "s1", "limit": 1}, {"sessionId": "absent"}} {
		got, err := query.Timeline(ctx, s, input)
		if err != nil {
			t.Fatal(err)
		}
		o.compare(s, "buildTimeline", input, got)
	}
	for _, id := range []string{"s1#1", "s1#0001", "s1#4", "s1#999"} {
		input := R{"eventId": id}
		got, err := query.GetEvent(ctx, s, input)
		if err != nil {
			t.Fatal(err)
		}
		o.compare(s, "getEventById", input, got)
	}
	for _, id := range []string{"invalid", "s1#0", "s1#-1"} {
		input := R{"eventId": id}
		_, err := query.GetEvent(ctx, s, input)
		_, want := o.call("public", R{"name": "getEventById", "input": R{"workspaceRoot": s.WorkspaceRoot, "eventId": id}})
		if err == nil || want == nil || err.Error() != want.Error() {
			t.Fatalf("invalid id %s: %v want %v", id, err, want)
		}
	}
}
func TestRecallSessionsDifferential(t *testing.T) {
	o := start(t)
	s := newStore(t, o)
	seed(t, o, s, "s1", "project-a", sampleEvents(), sampleCheckpoints())
	seed(t, o, s, "s2", "project-a", sampleEvents(), nil)
	seed(t, o, s, "s3", "project-b", nil, nil)
	meta, err := store.ReadJSON(s.SessionPaths("s1").Meta)
	if err != nil {
		t.Fatal(err)
	}
	meta["updatedAt"] = "2026-11-24T12:00:00.000Z"
	writeJSON(t, s.SessionPaths("s1").Meta, meta)
	put(t, filepath.Join(s.Root, "sessions", "broken", "meta.json"), "{bad")
	for i, input := range []R{{}, {"query": "database", "explainScore": true}, {"query": "中文检索", "limit": 1, "highlightLimit": 2, "explainScore": true}, {"query": "database", "sessionId": "s2", "excludeSessionId": "s1", "project": "project-a", "explainScore": true}, {"query": "!", "highlightLimit": 1}, {"query": "absent"}, {"project": "absent"}, {"query": "database", "limit": 100, "highlightLimit": 100}} {
		t.Run(fmt.Sprint(i), func(t *testing.T) {
			got, err := query.RecallSessions(context.Background(), s, input)
			if err != nil {
				t.Fatal(err)
			}
			o.compare(s, "recallSessions", input, got)
		})
	}
}
