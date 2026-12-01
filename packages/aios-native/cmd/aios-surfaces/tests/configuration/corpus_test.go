package configuration_test

import (
	"encoding/json"
	"errors"
	"os"
	"testing"

	"github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/application/configuration/values"
	"github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/wire/sdk"
	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
)

func TestImmutableSourceDocumentCorpus(t *testing.T) { runCorpus(t, "testdata/source-corpus.json", 63) }
func TestExpandedSourceDocumentCorpus(t *testing.T)  { runCorpus(t, "testdata/yaml-expanded.json", 20) }
func runCorpus(t *testing.T, file string, count int) {
	raw, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	var rows []struct {
		ID       string              `json:"id"`
		Format   string              `json:"format"`
		Profile  string              `json:"profile"`
		Input    sdk.DocumentRequest `json:"input"`
		Expected string              `json:"expectedJSON"`
	}
	if err := text16.Unmarshal(raw, &rows); err != nil {
		t.Fatal(err)
	}
	if len(rows) != count {
		t.Fatalf("incomplete fixed source corpus: %d", len(rows))
	}
	for _, row := range rows {
		t.Run(row.ID, func(t *testing.T) {
			request := row.Input
			request.Format, request.Profile = row.Format, row.Profile
			result, err := sdk.EditDocument(request)
			var observed *values.Value
			if err == nil {
				observed = values.NewObject(values.Field("ok", values.NewBool(true)), values.Field("value", result))
			} else {
				name := "Error"
				var fault *values.Fault
				if errors.As(err, &fault) {
					name = fault.Name
				}
				observed = values.NewObject(values.Field("ok", values.NewBool(false)), values.Field("name", values.NewString(name)), values.Field("error", values.NewString(err.Error())))
			}
			encoded, err := observed.Encode("", false)
			if err != nil {
				t.Fatal(err)
			}
			if string(encoded) != row.Expected {
				var want, got any
				_ = json.Unmarshal([]byte(row.Expected), &want)
				_ = json.Unmarshal(encoded, &got)
				t.Fatalf("native source mismatch\nactual: %s\nexpect: %s", encoded, row.Expected)
			}
		})
	}
}
