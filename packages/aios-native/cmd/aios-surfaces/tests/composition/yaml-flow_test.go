package composition_test

import (
	"testing"

	y "github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/application/configuration/formats/yaml"
	v "github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/application/configuration/values"
)

// Frozen Gateway source oracle row23 supplies only input/output facts. This
// exercises the canonical syntax owner directly, without a Gateway editor copy.
func TestHermesLockedYAMLFlowFidelity(t *testing.T) {
	doc := y.Document{Profile: "yaml.lock.2.9.0"}
	paths := [][]string{{"providers", "aios", "base_url"}, {"providers", "aios", "api_key"}, {"providers", "aios", "api_mode"}, {"providers", "aios", "models"}, {"model", "provider"}, {"model", "default"}}
	values := []*v.Value{v.NewString("http://127.0.0.1:49173/v1"), v.NewString("aios-gateway"), v.NewString("chat_completions"), v.NewArray(v.NewString("aios/model/vendor%2Fa")), v.NewString("aios"), v.NewString("aios/model/vendor%2Fa")}
	text := "{}"
	for i, path := range paths {
		edit, err := doc.Insert(text, path[:len(path)-1], path[len(path)-1], values[i])
		if err != nil {
			t.Fatal(err)
		}
		text = edit.Text
	}
	expected := "{\n  providers:\n    {\n      aios:\n        {\n          base_url: http://127.0.0.1:49173/v1,\n          api_key: aios-gateway,\n          api_mode: chat_completions,\n          models: [ aios/model/vendor%2Fa ]\n        }\n    },\n  model: { provider: aios, default: aios/model/vendor%2Fa }\n}\n"
	if text != expected {
		t.Fatalf("original row23 flow text mismatch\nactual=%q\nexpected=%q", text, expected)
	}
	for _, path := range paths {
		edit, err := doc.Remove(text, path[:len(path)-1], path[len(path)-1])
		if err != nil {
			t.Fatal(err)
		}
		text = edit.Text
	}
	for _, path := range [][]string{{"providers", "aios"}, {"providers"}, {"model"}} {
		edit, err := doc.Remove(text, path[:len(path)-1], path[len(path)-1])
		if err != nil {
			t.Fatal(err)
		}
		text = edit.Text
	}
	if text != "{}\n" {
		t.Fatalf("original row23 restoration mismatch: %q", text)
	}
}
