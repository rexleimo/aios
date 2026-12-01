package parity

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/rexleimo/aios/packages/aios-native/internal/memory"
	"github.com/rexleimo/aios/packages/aios-native/internal/memory/recall"
)

func TestUnicodeMCPStringsSurviveStorageRecallAndCheckpoint(t *testing.T) {
	for _, storage := range []string{"file", "split"} {
		t.Run(storage, func(t *testing.T) {
			s := fixture(t, storage)
			t.Setenv("AIOS_PROJECT_STATE_DIR", s.StateRoot)
			t.Setenv("AIOS_NO_WORKSPACE_REGISTRY", "1")
			service, err := memory.NewService(s.WorkspaceRoot)
			if err != nil {
				t.Fatal(err)
			}
			text := "repairneedle 中文 😀 ΟΣ İ tail"
			arguments, err := json.Marshal(map[string]any{"text": text})
			if err != nil {
				t.Fatal(err)
			}
			result, rpcErr := service.Call(context.Background(), "memory_write", arguments)
			if rpcErr != nil {
				t.Fatal(rpcErr)
			}
			message := responseText(t, result)
			if !strings.HasSuffix(message, " — "+text) {
				t.Fatalf("write response altered text: %q", message)
			}
			rows, err := s.Collect(context.Background(), storage, "default")
			if err != nil || len(rows) != 1 || rows[0]["text"] != text {
				t.Fatalf("stored string changed: %#v: %v", rows, err)
			}
			for _, query := range []string{"repairneedle", "中文", "ΟΣ"} {
				qArgs, _ := json.Marshal(map[string]any{"query": query})
				result, rpcErr := service.Call(context.Background(), "memory_recall", qArgs)
				if rpcErr != nil || !strings.HasSuffix(responseText(t, result), text) {
					t.Fatalf("recall for %q failed: %v (%s)", query, rpcErr, responseText(t, result))
				}
			}
			result, rpcErr = service.Call(context.Background(), "memory_checkpoint", arguments)
			if rpcErr != nil || !strings.Contains(responseText(t, result), text) {
				t.Fatalf("checkpoint response altered text: %v", rpcErr)
			}
			plain, err := os.ReadFile(filepath.Join(s.MemoRoot, storage, "pinned", "default.md"))
			if err != nil || string(plain) != "[checkpoint] "+text+"\n" {
				t.Fatalf("pinned file content mismatch: %q (%v)", string(plain), err)
			}
		})
	}
}

func responseText(t *testing.T, value any) string {
	t.Helper()
	encoded, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	var result struct {
		Content []struct{ Text string } `json:"content"`
		IsError bool                    `json:"isError"`
	}
	if err := json.Unmarshal(encoded, &result); err != nil || result.IsError || len(result.Content) != 1 {
		t.Fatalf("tool result: %s: %v", encoded, err)
	}
	return result.Content[0].Text
}

func TestLegacyJSONAndNestedProvenanceRoundTrip(t *testing.T) {
	for _, storage := range []string{"file", "split"} {
		t.Run(storage, func(t *testing.T) {
			s := fixture(t, storage)
			raw := `{"eventId":"id-unicode-😀","text":"repairneedle 中文 😀","ts":"2020-01-01T00:00:00Z","agent":"ΟΣ","refs":["ref-中文"],"provenance":{"principalId":"principal-1","sourceRef":"source-中文"},"turn":{"step":["ok","\\escaped"]}}`
			file := filepath.Join(s.MemoRoot, "file", "events.jsonl")
			if storage == "split" {
				file = filepath.Join(s.MemoRoot, "split", "events", "default", "legacy.json")
			}
			put(t, file, raw+"\n")
			rows, err := s.Collect(context.Background(), storage, "default")
			if err != nil || len(rows) != 1 {
				t.Fatalf("legacy read: %#v: %v", rows, err)
			}
			if rows[0]["eventId"] != "id-unicode-😀" || rows[0]["text"] != "repairneedle 中文 😀" || rows[0]["agent"] != "ος" {
				t.Fatalf("legacy fields changed: %#v", rows[0])
			}
			if refs := rows[0]["refs"].([]string); !reflect.DeepEqual(refs, []string{"ref-中文"}) {
				t.Fatalf("legacy refs changed: %#v", refs)
			}
			encoded, err := json.Marshal(rows[0]["provenance"])
			if err != nil || !strings.Contains(string(encoded), "principal-1") || !strings.Contains(string(encoded), "source-中文") {
				t.Fatalf("provenance changed: %s: %v", encoded, err)
			}
			results, err := recall.Search(context.Background(), s, recall.Options{Query: "repairneedle", Sources: []string{"memory"}})
			if err != nil || len(results) != 1 {
				t.Fatalf("legacy recall: %#v: %v", results, err)
			}
			if results[0].EventID != "id-unicode-😀" || results[0].Text != "repairneedle 中文 😀" {
				t.Fatalf("recall result mismatch: %+v", results[0])
			}
		})
	}
}

func TestRecallContextDBIndicesUnicode(t *testing.T) {
	s := fixture(t, "file")
	put(t, filepath.Join(s.StateRoot, "context-db", "index", "events.jsonl"), `{"eventId":"event-1","text":"repairneedle 中文 😀","refs":["ref-1"],"agent":"agent-a","sessionId":"session-1"}`)
	put(t, filepath.Join(s.StateRoot, "context-db", "index", "checkpoints.jsonl"), `{"checkpointId":"checkpoint-1","summary":"repairneedle 中文 😀","refs":["ref-2"],"agent":"agent-a","sessionId":"session-1"}`)
	results, err := recall.Search(context.Background(), s, recall.Options{Query: "repairneedle 中文", Sources: []string{"contextdb"}})
	if err != nil || len(results) != 2 {
		t.Fatalf("context index recall: %#v: %v", results, err)
	}
	for _, row := range results {
		if row.Text != "repairneedle 中文 😀" || row.Agent != "agent-a" || row.SessionID != "session-1" {
			t.Fatalf("context result mismatch: %+v", row)
		}
	}
}
