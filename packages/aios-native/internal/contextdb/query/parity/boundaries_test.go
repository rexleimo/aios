package parity

import (
	"context"
	"fmt"
	"testing"

	"github.com/rexleimo/aios/packages/aios-native/internal/contextdb/query"
)

func TestSemanticCandidateProtocol(t *testing.T) {
	o := start(t)
	s := newStore(t, o)
	seed(t, o, s, "s1", "project-a", sampleEvents(), sampleCheckpoints())
	for _, provider := range []string{"token", "off"} {
		o.env["CONTEXTDB_SEMANTIC"], o.env["CONTEXTDB_SEMANTIC_PROVIDER"] = "1", provider
		s := newStore(t, o)
		for _, checkpoint := range []bool{false, true} {
			for _, limit := range []int{3, 18} {
				t.Run(provider+fmt.Sprint(checkpoint, limit), func(t *testing.T) {
					o.requests = nil
					input := R{"query": " database ", "semantic": true, "limit": limit, "project": "project-a", "sessionId": "s1", "role": "user", "kinds": []string{" request "}, "refs": []string{" docs/a.md "}, "statuses": []string{" blocked "}}
					var got R
					var err error
					name := "searchEvents"
					if checkpoint {
						name = "searchCheckpoints"
						got, err = query.SearchCheckpoints(context.Background(), s, input)
					} else {
						got, err = query.SearchEvents(context.Background(), s, input)
					}
					if err != nil {
						t.Fatal(err)
					}
					if len(o.requests) == 0 {
						t.Fatal("sidecar not read")
					}
					first := o.requests[0]
					if first["limit"] != float64(max(limit*10, 100)) || first["query"] != "database" || first["project"] != "project-a" || first["sessionId"] != "s1" {
						t.Fatalf("candidate request: %+v", first)
					}
					if checkpoint && first["role"] != "" {
						t.Fatal("event role leaked into checkpoint prefilter")
					}
					if provider == "off" && (len(o.requests) != 2 || o.requests[1]["limit"] != float64(limit)) {
						t.Fatalf("fallback read protocol: %+v", o.requests)
					}
					o.compare(s, name, input, got)
				})
			}
		}
	}
}
func TestLegacyEventLookupFallback(t *testing.T) {
	o := start(t)
	s := newStore(t, o)
	events := []R{{"seq": 3, "ts": "2026-11-27T08:00:00Z", "role": "user", "kind": "legacy", "text": "first physical row", "refs": []string{}, "extra": "preserved"}, {"seq": 1, "ts": "2026-11-27T08:00:00Z", "role": "assistant", "kind": "legacy", "text": "second physical row", "refs": []string{}, "turn": R{"turnId": "untrimmed "}, "extra": "fallback"}}
	seed(t, o, s, "legacy", "project-a", events, nil)
	for _, id := range []string{"legacy#02", "legacy#0001", "legacy#1"} {
		input := R{"eventId": id}
		got, err := query.GetEvent(context.Background(), s, input)
		if err != nil {
			t.Fatal(err)
		}
		o.compare(s, "getEventById", input, got)
	}
}

func TestLegacyRecallLatestRows(t *testing.T) {
	o := start(t)
	s := newStore(t, o)
	seed(t, o, s, "legacy", "project-a", sampleEvents(), nil)
	for _, raw := range []string{"false", "0", "true", `"legacy"`, `[]`, `{}`} {
		put(t, s.SessionPaths("legacy").Checkpoints, raw+"\n")
		got, err := query.RecallSessions(context.Background(), s, R{})
		if err != nil {
			t.Fatal(err)
		}
		o.compare(s, "recallSessions", R{}, got)
	}
	put(t, s.SessionPaths("legacy").Checkpoints, "{bad\n")
	_, err := query.RecallSessions(context.Background(), s, R{})
	_, want := o.call("public", R{"name": "recallSessions", "input": R{"workspaceRoot": s.WorkspaceRoot}})
	if err == nil || want == nil || err.Error() != want.Error() {
		t.Fatalf("strict latest-row error: %v want %v", err, want)
	}
}
