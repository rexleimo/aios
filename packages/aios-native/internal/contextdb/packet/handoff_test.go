package packet

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/rexleimo/aios/packages/aios-native/internal/contextdb/store"
)

func TestHandoffBlockRespectsClaimGate(t *testing.T) {
	workspace := t.TempDir()
	s, err := store.Open(store.Config{Workspace: workspace})
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(s.Root, "sessions", "source")
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	write := func(packet map[string]any) string {
		t.Helper()
		raw, err := json.Marshal(packet)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "handoff.json"), raw, 0644); err != nil {
			t.Fatal(err)
		}
		return handoffBlock(s, dir, "receiver")
	}

	if got := write(map[string]any{"intent": "open packet"}); !strings.Contains(got, "open packet") {
		t.Fatalf("open packet must render: %q", got)
	}
	if got := write(map[string]any{"intent": "claimed elsewhere", "claimStatus": "claimed", "claimedBy": "other", "receivingCwd": workspace}); got != "" {
		t.Fatalf("claimed-by-other packet must not render: %q", got)
	}
	if got := write(map[string]any{"intent": "wrong cwd", "claimStatus": "claimed", "claimedBy": "receiver", "receivingCwd": filepath.Join(workspace, "elsewhere")}); got != "" {
		t.Fatalf("claimed packet in another workspace must not render: %q", got)
	}
	if got := write(map[string]any{"intent": "legacy claimed", "claimStatus": "claimed", "claimedBy": "receiver"}); got != "" {
		t.Fatalf("claimed packet without receivingCwd must not render: %q", got)
	}
	if got := write(map[string]any{"intent": "claimed here", "claimStatus": "claimed", "claimedBy": "receiver", "receivingCwd": workspace}); !strings.Contains(got, "claimed here") {
		t.Fatalf("claimed packet for owning session must render: %q", got)
	}
	if got := write(map[string]any{"intent": "superseded", "claimStatus": "superseded", "claimedBy": "receiver", "receivingCwd": workspace}); got != "" {
		t.Fatalf("superseded packet must not render: %q", got)
	}
}
