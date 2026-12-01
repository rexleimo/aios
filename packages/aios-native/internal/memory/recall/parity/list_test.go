package parity

import (
	"context"
	"encoding/json"
	"fmt"
	"path/filepath"
	"testing"

	"github.com/rexleimo/aios/packages/aios-native/internal/memory/recall"
	"github.com/rexleimo/aios/packages/aios-native/internal/memory/store"
)

func TestListMemoEventsPublicDifferential(t *testing.T) {
	for _, storage := range []string{"file", "split"} {
		t.Run(storage, func(t *testing.T) {
			s, env := fixture(t, storage, testMemoRows())
			setupGovernance(t, s)
			cases := []Options{
				{}, {Limit: 1}, {Limit: 500}, {Agent: "AGENT-A", Limit: 500},
				{Agent: "agent-a", IncludeInvalid: true, IncludeCandidates: true, IncludeArchived: true, Limit: 500},
				{AsOf: "2025-01-15T00:00:00Z", IncludeArchived: true, Limit: 500},
				{Scope: "agent-private", Agent: "agent-a", IncludeInvalid: true},
				{Scope: "agent_ephemeral", Agent: "agent-a"},
			}
			for i, options := range cases {
				t.Run(fmt.Sprint(i), func(t *testing.T) {
					got, err := recall.ListMemoEvents(context.Background(), s, storage, options)
					if err != nil {
						t.Fatal(err)
					}
					input := optionJSON(options)
					input["storage"] = storage
					var want []store.Event
					oracle(t, s, env, "scripts/lib/memory/memo/storage/views/query.mjs", `await mod.listMemoEvents(input.root,input.options)`, input, &want)
					actual, err := json.Marshal(got)
					if err != nil {
						t.Fatal(err)
					}
					expected, err := json.Marshal(want)
					if err != nil {
						t.Fatal(err)
					}
					if string(actual) != string(expected) {
						t.Fatalf("public list mismatch\nGo: %s\nJS: %s", actual, expected)
					}
					for _, row := range got {
						if _, ranked := row["matchScore"]; ranked {
							t.Fatal("list must not attach search feedback scores")
						}
					}
				})
			}
			put(t, filepath.Join(s.MemoRoot, "config.json"), `{"active":"unsupported"}`)
			if _, err := recall.ListMemoEvents(context.Background(), s, storage, Options{}); err != nil {
				t.Fatalf("explicit selected storage must not re-read strict active config: %v", err)
			}
		})
	}
}
