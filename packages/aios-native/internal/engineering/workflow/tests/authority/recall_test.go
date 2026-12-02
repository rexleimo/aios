package authority_test

import (
	"context"
	"strings"
	"testing"

	p "github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow/plan"
	hookrecall "github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow/policy/recall"
	fixture "github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow/tests/hostfixture"
	"github.com/rexleimo/aios/packages/aios-native/internal/memory/store"
)

func TestHookRecallUsesCanonicalGoMemory(t *testing.T) {
	_, peer := fixture.Observed(t)
	ctx := context.Background()
	memory, err := store.Open(store.Config{Workspace: peer.Root})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = memory.ActivateStorage(ctx, "split"); err != nil {
		t.Fatal(err)
	}
	_, err = memory.Append(ctx, map[string]any{
		"storage": "split",
		"space":   "default",
		"text":    "workflow receipt identity was checked through the public boundary",
		"scope":   "project_shared",
		"agent":   "fixture",
	})
	if err != nil {
		t.Fatal(err)
	}

	queries, err := hookrecall.Queries("workflow receipt")
	if err != nil {
		t.Fatal(err)
	}
	peer.Assert(t, "hook-recall-query-ladder", len(queries) > 0 && strings.Contains(queries[0], "workflow"), p.From(queries))

	native := hookrecall.Collect(ctx, hookrecall.Request{
		Root:     peer.Root,
		Message:  "workflow receipt",
		Decision: p.Object("disposition", "direct"),
	})
	peer.Assert(t, "hook-recall-block-hits", native.Hits > 0 && strings.Contains(native.Block, "workflow receipt identity"), p.Object("hits", native.Hits, "block", native.Block))

	declaration := hookrecall.Declaration()
	peer.Assert(t, "hook-memory-declaration", strings.TrimSpace(declaration) != "", p.Object("length", len(declaration)))
}
