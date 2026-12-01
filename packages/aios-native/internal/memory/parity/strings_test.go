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
	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
)

func TestIncomingMCPStringsSurviveStorageRecallAndCheckpoint(t *testing.T) {
	for _, storage := range []string{"file", "split"} {
		t.Run(storage, func(t *testing.T) {
			s := fixture(t, storage)
			t.Setenv("AIOS_PROJECT_STATE_DIR", s.StateRoot)
			t.Setenv("AIOS_NO_WORKSPACE_REGISTRY", "1")
			service, err := memory.NewService(s.WorkspaceRoot)
			if err != nil {
				t.Fatal(err)
			}
			text := "repairneedle " + text16.FromUnits([]uint16{0xd800}) + ` \ud800 😀 ` + text16.FromUnits([]uint16{0xdc00}) + " \x00 tail"
			arguments := json.RawMessage(`{"text":"repairneedle \ud800 \\ud800 \ud83d\ude00 \udc00 \u0000 tail"}`)
			result, rpcErr := service.Call(context.Background(), "memory_write", arguments)
			if rpcErr != nil {
				t.Fatal(rpcErr)
			}
			message := responseText(t, result)
			if !strings.HasSuffix(message, " — "+text) {
				t.Fatalf("write response changed units: %x", text16.Units(message))
			}
			rows, err := s.Collect(context.Background(), storage, "default")
			if err != nil || len(rows) != 1 || rows[0]["text"] != text {
				t.Fatalf("stored string changed: %#v: %v", rows, err)
			}
			// An isolated-surrogate query must match its original unit, never U+FFFD.
			for _, query := range []string{"repairneedle", text16.FromUnits([]uint16{0xd800})} {
				arguments, _ := text16.Marshal(map[string]any{"query": query})
				result, rpcErr := service.Call(context.Background(), "memory_recall", arguments)
				if rpcErr != nil || !strings.HasSuffix(responseText(t, result), text) {
					t.Fatalf("recall changed incoming units: %v", rpcErr)
				}
			}
			result, rpcErr = service.Call(context.Background(), "memory_checkpoint", arguments)
			if rpcErr != nil || !strings.Contains(responseText(t, result), text) {
				t.Fatalf("checkpoint response changed units: %v", rpcErr)
			}
			plain, err := os.ReadFile(filepath.Join(s.MemoRoot, storage, "pinned", "default.md"))
			if err != nil || string(plain) != text16.UTF8("[checkpoint] "+text+"\n") {
				t.Fatalf("plain file must use replacement UTF-8: %x: %v", plain, err)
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
	if err := text16.Unmarshal(encoded, &result); err != nil || result.IsError || len(result.Content) != 1 {
		t.Fatalf("tool result: %s: %v", encoded, err)
	}
	return result.Content[0].Text
}

func TestLegacyJSONAndNestedProvenanceRetainUnits(t *testing.T) {
	for _, storage := range []string{"file", "split"} {
		t.Run(storage, func(t *testing.T) {
			s := fixture(t, storage)
			raw := `{"eventId":"id\ud800","text":"repairneedle \ud800 \udc00","ts":"2020-01-01T00:00:00Z","agent":"ΟΣ","refs":["ref\udc00"],"provenance":{"principalId":"principal\ud800","sourceRef":"source\udc00"},"turn":{"\ud800":["\udc00","\\ud800"]}}`
			file := filepath.Join(s.MemoRoot, "file", "events.jsonl")
			if storage == "split" {
				file = filepath.Join(s.MemoRoot, "split", "events", "default", "legacy.json")
			}
			put(t, file, raw+"\n")
			rows, err := s.Collect(context.Background(), storage, "default")
			if err != nil || len(rows) != 1 {
				t.Fatalf("legacy read: %#v: %v", rows, err)
			}
			var original map[string]any
			if err := text16.Unmarshal([]byte(raw), &original); err != nil {
				t.Fatal(err)
			}
			for _, key := range []string{"eventId", "text", "turn"} {
				if !reflect.DeepEqual(rows[0][key], original[key]) {
					t.Fatalf("legacy field %s changed", key)
				}
			}
			if refs := rows[0]["refs"].([]string); len(refs) != 1 || refs[0] != original["refs"].([]any)[0] {
				t.Fatal("legacy refs changed units")
			}
			encoded, err := text16.Marshal(rows[0]["provenance"])
			if err != nil || !strings.Contains(string(encoded), `principal\ud800`) || !strings.Contains(string(encoded), `source\udc00`) {
				t.Fatalf("provenance changed: %s: %v", encoded, err)
			}
			results, err := recall.Search(context.Background(), s, recall.Options{Query: "repairneedle", Sources: []string{"memory"}})
			if err != nil || len(results) != 1 {
				t.Fatalf("legacy recall: %#v: %v", results, err)
			}
			encoded, err = json.Marshal(results[0])
			var result map[string]any
			if err != nil || text16.Unmarshal(encoded, &result) != nil {
				t.Fatalf("result JSON: %s: %v", encoded, err)
			}
			for _, key := range []string{"text", "eventId", "refs"} {
				if !reflect.DeepEqual(result[key], original[key]) {
					t.Fatalf("result field %s changed", key)
				}
			}
		})
	}
}

func TestRecallContextDBIndicesRetainUnits(t *testing.T) {
	s := fixture(t, "file")
	put(t, filepath.Join(s.StateRoot, "context-db", "index", "events.jsonl"), `{"eventId":"event\ud800","text":"repairneedle \ud800 \udc00","refs":["ref\udc00"],"agent":"agent\ud800","sessionId":"session\udc00"}`)
	put(t, filepath.Join(s.StateRoot, "context-db", "index", "checkpoints.jsonl"), `{"checkpointId":"checkpoint\ud800","summary":"repairneedle \ud800 \udc00","refs":["ref\udc00"],"agent":"agent\ud800","sessionId":"session\udc00"}`)
	results, err := recall.Search(context.Background(), s, recall.Options{Query: text16.FromUnits([]uint16{0xd800}), Sources: []string{"contextdb"}})
	if err != nil || len(results) != 2 {
		t.Fatalf("context index recall: %#v: %v", results, err)
	}
	for _, row := range results {
		if !reflect.DeepEqual(row.TextUTF16, text16.Units("repairneedle "+text16.FromUnits([]uint16{0xd800, ' ', 0xdc00}))) {
			t.Fatalf("context snippet changed: %x", row.TextUTF16)
		}
		encoded, err := json.Marshal(row)
		if err != nil || !strings.Contains(string(encoded), `agent\ud800`) || !strings.Contains(string(encoded), `session\udc00`) || !strings.Contains(string(encoded), `ref\udc00`) {
			t.Fatalf("context result changed: %s: %v", encoded, err)
		}
	}
}
