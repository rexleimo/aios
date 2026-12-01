package reconstruction_test

import (
	"context"
	"encoding/json"
	"testing"

	v "github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/application/configuration/values"
	"github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/entry"
)

func TestOriginalBrowserFacts50(t *testing.T) {
	var corpus struct {
		Selections []struct {
			ID               string
			Input            json.RawMessage
			Targets, Skipped *v.Value
		}
		Volatile []struct {
			ID       string
			Input    json.RawMessage
			Volatile bool
		}
		Normalized []struct {
			ID    string
			Input json.RawMessage
			Entry json.RawMessage
		}
	}
	if err := json.Unmarshal(mustRead(t, "testdata/original-browser-facts-r3.json"), &corpus); err != nil {
		t.Fatal(err)
	}
	port, err := entry.NewConfigurationPort()
	if err != nil {
		t.Fatal(err)
	}
	for _, row := range corpus.Selections {
		t.Run("targets/"+row.ID, func(t *testing.T) {
			raw, err := port.ResolveTargets(context.Background(), row.Input)
			if err != nil {
				t.Fatalf("%s: %v", raw, err)
			}
			actual, err := v.Parse(raw)
			if err != nil {
				t.Fatal(err)
			}
			for key, wanted := range map[string]*v.Value{"targets": row.Targets, "skipped": row.Skipped} {
				if !v.Equal(actual.Get(key), wanted) {
					expected, _ := wanted.Encode("", false)
					t.Fatalf("Original %s expected %s; got %s", key, expected, raw)
				}
			}
		})
	}
	for _, row := range corpus.Volatile {
		t.Run("volatility/"+row.ID, func(t *testing.T) {
			raw, err := port.IsVolatileRoot(context.Background(), row.Input)
			if err != nil {
				t.Fatal(err)
			}
			actual, err := v.Parse(raw)
			if err != nil {
				t.Fatal(err)
			}
			if actual.Get("volatile").Bool != row.Volatile {
				t.Fatalf("Original volatile=%v; got %s", row.Volatile, raw)
			}
		})
	}
	for _, row := range corpus.Normalized {
		t.Run("normalize/"+row.ID, func(t *testing.T) {
			raw, err := port.NormalizeMCPEntry(context.Background(), row.Input)
			if err != nil {
				t.Fatal(err)
			}
			actual, err := v.Parse(raw)
			if err != nil {
				t.Fatal(err)
			}
			expected, err := v.Parse(row.Entry)
			if err != nil {
				t.Fatal(err)
			}
			if !v.Equal(actual.Get("entry"), expected) {
				t.Fatalf("Original expected %s; got %s", row.Entry, raw)
			}
		})
	}
}
