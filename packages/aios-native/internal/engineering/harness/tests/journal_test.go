package harness_test

import (
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/harness/journal"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/harness/scheduling"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestActualNodeGoNodeJournal(t *testing.T) {
	root := os.Getenv("TEAM_NATIVE_CROSS_DIR")
	if root == "" {
		t.Skip("Node round-trip host fixture is Windows-owned; pure store tests still run")
	}
	store := journal.Store{SessionDir: filepath.Join(root, ".aios/context-db/sessions/synthetic"), Session: "synthetic"}
	summary, err := store.Summary()
	if err != nil || summary["objective"] != "Node cross-read fixture" {
		t.Fatal(summary, err)
	}
	first, err := store.Read("iteration-0001.json")
	if err != nil || first["summary"] != "Node-owned source write" {
		t.Fatal(first, err)
	}
	outcome, err := scheduling.Normalize(map[string]any{"sessionId": "synthetic", "iteration": 2, "outcome": "success", "summary": "Go-owned source-compatible write", "selfReport": map[string]any{"progressMade": true}}, time.UnixMilli(1700000000000))
	if err != nil {
		t.Fatal(err)
	}
	if err = store.Append(outcome, nil); err != nil {
		t.Fatal(err)
	}
	summary["lastIteration"] = 2
	summary["iterationCount"] = 2
	summary["lastOutcome"] = "success"
	if _, err = store.WriteSummary(summary); err != nil {
		t.Fatal(err)
	}
	if _, err = store.Control(true, "Go-owned synthetic stop"); err != nil {
		t.Fatal(err)
	}
}
