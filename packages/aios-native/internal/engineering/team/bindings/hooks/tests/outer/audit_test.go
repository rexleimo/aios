package outer_test

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/execution/turn"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/team/bindings"
)

func TestActualOuterFailureKeepsL3(t *testing.T) {
	t.Setenv("AIOS_PROJECT_STATE_DIR", "")
	root := t.TempDir()
	private := "PRIVATE-OUTER-OUTPUT-not-stored"
	request := turn.CompressionRequest{Workspace: root, Session: "outer", Agent: "aios-groupchat", Event: "post_receive", Text: private}
	if err := (bindings.OuterCompression{CWD: root}).RecordUncontrolled(context.Background(), request, errors.New("synthetic hook failure")); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join(root, ".aios", "interception", "metrics", "outer.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	var row map[string]any
	if err = json.Unmarshal(raw, &row); err != nil {
		t.Fatal(err)
	}
	if row["host_level"] != "L3" || row["client_id"] != "aios-groupchat" || row["agent_id"] != "" || row["mode"] != "tight" || row["uncontrolled"] != true || row["saved_bytes"] != float64(0) || strings.Contains(string(raw), private) {
		t.Fatalf("outer failure audit: %#v", row)
	}
}
