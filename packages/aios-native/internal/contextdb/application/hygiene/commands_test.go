package hygiene_test

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/rexleimo/aios/packages/aios-native/internal/contextdb"
	"github.com/rexleimo/aios/packages/aios-native/internal/contextdb/application/hygiene"
	"github.com/rexleimo/aios/packages/aios-native/internal/contextdb/sqlite"
	"github.com/rexleimo/aios/packages/aios-native/internal/contextdb/store"
)

func TestHygieneCountsMalformedRowsAndPreservesDryRunData(t *testing.T) {
	ctx := context.Background()
	data, err := store.Open(store.Config{Workspace: t.TempDir(), IndexFactory: func(path string) (contextdb.Index, error) { return sqlite.Open(path) }})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = data.Close() })
	_, err = data.CreateSession(ctx, contextdb.Record{"agent": "fixture", "project": "fixture", "goal": "hygiene", "sessionId": "fixture"})
	if err != nil {
		t.Fatal(err)
	}
	lines := []string{}
	for _, text := range []string{"", "ok", "repeat repeat repeat", "todo: internal", "useful deployment note", "ΟΣ ος ΟΣ"} {
		encoded, err := json.Marshal(contextdb.Record{"text": text})
		if err != nil {
			t.Fatal(err)
		}
		lines = append(lines, string(encoded))
	}
	lines = append(lines, "{malformed", "null")
	eventPath := data.SessionPaths("fixture").Events
	original := strings.Join(lines, "\n") + "\n"
	if err := os.WriteFile(eventPath, []byte(original), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(data.SessionPaths("fixture").Checkpoints, []byte("{broken\nnull\n"), 0644); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"fixture.md", "fixture-context.md", "fixture-extra.json", "orphan.md"} {
		if err := os.WriteFile(filepath.Join(data.Root, "exports", name), []byte("fixture"), 0644); err != nil {
			t.Fatal(err)
		}
	}
	status, err := hygiene.Status(ctx, data)
	if err != nil {
		t.Fatal(err)
	}
	for key, expected := range map[string]int{"sessions": 1, "events": 8, "checkpoints": 2, "exports": 4, "staleExports": 1, "suspectedNoise": 7} {
		if status[key] != expected {
			t.Errorf("%s: got %v, expected %d", key, status[key], expected)
		}
	}
	if !reflect.DeepEqual(status["noiseReasons"], map[string]int{"empty_text": 3, "tiny_text": 1, "low_signal_repetition": 2, "internal_scaffold": 1}) {
		t.Fatalf("noise reasons: %#v", status["noiseReasons"])
	}
	prune, err := hygiene.PruneNoise(ctx, data, true)
	if err != nil || prune["candidates"] != 7 || prune["removed"] != 0 {
		t.Fatalf("prune dry-run: %#v, %v", prune, err)
	}
	compact, err := hygiene.Compact(ctx, data, true)
	if err != nil || !reflect.DeepEqual(compact["plannedActions"], []string{"prune_noise_candidates", "remove_stale_exports"}) {
		t.Fatalf("compact dry-run: %#v, %v", compact, err)
	}
	if _, err := hygiene.PruneNoise(ctx, data, false); err == nil || !strings.Contains(err.Error(), "--dry-run only") {
		t.Fatalf("destructive prune accepted: %v", err)
	}
	if _, err := hygiene.Compact(ctx, data, false); err == nil || !strings.Contains(err.Error(), "--dry-run only") {
		t.Fatalf("destructive compact accepted: %v", err)
	}
	after, err := os.ReadFile(eventPath)
	if err != nil || string(after) != original {
		t.Fatalf("hygiene changed canonical event bytes: %v", err)
	}
}
