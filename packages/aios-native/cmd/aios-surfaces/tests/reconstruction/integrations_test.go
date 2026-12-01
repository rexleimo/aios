package reconstruction_test

import (
	"bytes"
	"context"
	"encoding/json"
	"testing"

	v "github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/application/configuration/values"
	"github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/entry"
)

func TestOriginalIntegrationVectors31(t *testing.T) {
	var corpus struct {
		Rows []struct {
			ID, Operation                     string
			Request, Observed, FrozenExpected json.RawMessage
		}
	}
	if err := json.Unmarshal(mustRead(t, "testdata/original-integrations.json"), &corpus); err != nil {
		t.Fatal(err)
	}
	for _, row := range corpus.Rows {
		t.Run(row.ID, func(t *testing.T) {
			request := jsonRequest(t, map[string]any{"operation": row.Operation, "request": row.Request})
			var output bytes.Buffer
			if err := entry.RunSDK(context.Background(), bytes.NewReader(append(request, '\n')), &output); err != nil {
				t.Fatal(err)
			}
			actual, err := v.Parse(bytes.TrimSpace(output.Bytes()))
			if err != nil {
				t.Fatal(err)
			}
			expected, err := v.Parse(row.Observed)
			if err != nil {
				t.Fatal(err)
			}
			if !v.Equal(actual, expected) {
				t.Fatalf("Original Node mismatch\nwant %s\ngot %s", row.Observed, output.Bytes())
			}
			if len(row.FrozenExpected) > 0 {
				frozen, err := v.Parse(row.FrozenExpected)
				if err != nil {
					t.Fatal(err)
				}
				if !v.Equal(actual, frozen) {
					t.Fatalf("UNRESOLVED frozen/original contract conflict; original comparison passed, frozen assertion retained\nfrozen %s\nactual %s", row.FrozenExpected, output.Bytes())
				}
			}
		})
	}
}
