// Reconstructed test bodies, new implementation cohort af466cbb.
// Inputs/expectations come from frozen original case IDs and fresh Node oracles.
package reconstruction_test

import (
	"bytes"
	"context"
	"encoding/json"
	"math"
	"os"
	"testing"

	"github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/application/configuration/mcp"
	v "github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/application/configuration/values"
	"github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/entry"
)

func TestOriginalFormatGrammarTransform82(t *testing.T) {
	raw, err := os.ReadFile("testdata/original-format-oracles.json")
	if err != nil {
		t.Fatal(err)
	}
	var corpus struct {
		Rows []struct {
			ID        string          `json:"id"`
			Operation string          `json:"operation"`
			Request   json.RawMessage `json:"request"`
			Observed  json.RawMessage `json:"observed"`
			Tagged    bool            `json:"requiresTaggedInfinity"`
		}
	}
	if err := json.Unmarshal(raw, &corpus); err != nil {
		t.Fatal(err)
	}
	if len(corpus.Rows) != 82 {
		t.Fatalf("Missing original IDs: %d", len(corpus.Rows))
	}
	seen := map[string]bool{}
	for _, row := range corpus.Rows {
		if seen[row.ID] {
			t.Fatalf("Duplicate original ID %s", row.ID)
		}
		seen[row.ID] = true
		t.Run(row.ID, func(t *testing.T) {
			var output bytes.Buffer
			if row.Tagged {
				actual := mcp.Normalize("gemini", v.NewObject(v.Field("startupTimeoutSec", v.NewNumber(math.Inf(1)))))
				wrapped := v.NewObject(v.Field("ok", v.NewBool(true)), v.Field("value", actual))
				encoded, err := wrapped.Encode("", false)
				if err != nil {
					t.Fatal(err)
				}
				output.Write(encoded)
			} else {
				request, err := json.Marshal(struct {
					Operation string          `json:"operation"`
					Request   json.RawMessage `json:"request"`
				}{row.Operation, row.Request})
				if err != nil {
					t.Fatal(err)
				}
				if err := entry.RunSDK(context.Background(), bytes.NewReader(append(request, '\n')), &output); err != nil {
					t.Fatal(err)
				}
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
				t.Fatalf("Original Node oracle mismatch\nactual: %s\nexpect: %s", output.Bytes(), row.Observed)
			}
			var compact bytes.Buffer
			if err := json.Compact(&compact, row.Observed); err != nil {
				t.Fatal(err)
			}
			if len(row.ID) >= 7 && row.ID[:7] == "FORMAT-" && !bytes.Equal(bytes.TrimSpace(output.Bytes()), compact.Bytes()) {
				t.Fatalf("Exact original format JSON bytes differ\nactual: %s\nexpect: %s", output.Bytes(), compact.Bytes())
			}
		})
	}
}
