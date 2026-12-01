package nativesource_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	agents "github.com/rexleimo/aios/packages/aios-native/cmd/aios-native/cli/surfaces/producers/native-source/agents"
	catalog "github.com/rexleimo/aios/packages/aios-native/cmd/aios-native/cli/surfaces/producers/native-source/catalog"
	emit "github.com/rexleimo/aios/packages/aios-native/cmd/aios-native/cli/surfaces/producers/native-source/emit"
	v "github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/application/configuration/values"
)

type oracleOperation struct {
	Kind    string          `json:"kind"`
	Target  string          `json:"targetPath"`
	Content json.RawMessage `json:"content"`
}
type contractCase struct {
	Name  string
	Input json.RawMessage
	OK    bool
	Value json.RawMessage
	Error string
}
type sourceContracts struct {
	Selections []struct {
		Input string
		OK    bool
		Value []string
	}
	Manifests, Validations []contractCase
	CompatibilityExport    string
}

func contracts(t *testing.T) sourceContracts {
	t.Helper()
	raw, err := os.ReadFile("testdata/source-contracts.json")
	if err != nil {
		t.Fatal(err)
	}
	var out sourceContracts
	if err = json.Unmarshal(raw, &out); err != nil {
		t.Fatal(err)
	}
	return out
}
func sameJSON(t *testing.T, actual, expected []byte) {
	t.Helper()
	var a, b any
	if err := json.Unmarshal(actual, &a); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(expected, &b); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(a, b) {
		t.Fatalf("canonical normalized values differ\ngot:%s\nwant:%s", actual, expected)
	}
}
func TestOriginalNodeClientSelectionAndManifestContracts(t *testing.T) {
	oracle := original(t)
	expected := contracts(t)
	manifest, err := catalog.Load(oracle.Root)
	if err != nil {
		t.Fatal(err)
	}
	for _, item := range expected.Selections {
		t.Run("selection/"+item.Input, func(t *testing.T) {
			selected, err := manifest.Select(item.Input, "native")
			if (err == nil) != item.OK {
				t.Fatalf("selection behavior differs from original Node: %q error%v expectedOK%v", item.Input, err, item.OK)
			}
			if item.OK {
				ids := []string{}
				for _, client := range selected {
					ids = append(ids, client.ID)
				}
				if !sameStrings(ids, item.Value) {
					t.Fatalf("selected canonical order differs: %v != %v", ids, item.Value)
				}
			}
		})
	}
	for _, item := range expected.Manifests {
		t.Run("manifest/"+item.Name, func(t *testing.T) {
			if err := os.WriteFile(filepath.Join(oracle.Root, "config/native-sync-manifest.json"), item.Input, 0600); err != nil {
				t.Fatal(err)
			}
			actual, err := catalog.Load(oracle.Root)
			if (err == nil) != item.OK {
				t.Fatalf("manifest behavior differs from original Node: %v expectedOK%v", err, item.OK)
			}
			if !item.OK {
				return
			}
			want, err := v.Parse(item.Value)
			if err != nil {
				t.Fatal(err)
			}
			for id, entry := range actual.Entries {
				expected := want.Get("clients").Get(id)
				if entry.Tier != catalog.String(expected, "tier") || entry.MetadataRoot != catalog.String(expected, "metadataRoot") {
					t.Fatal("manifest client fields differ")
				}
				outputs, err := catalog.Strings(expected.Get("outputs"))
				if err != nil {
					t.Fatal(err)
				}
				if !sameStrings(entry.Outputs, outputs) {
					t.Fatalf("manifest normalized outputs differ: %v != %v", entry.Outputs, outputs)
				}
			}
		})
	}
}
func TestOriginalNodeAgentValidationAndCompatibilityContracts(t *testing.T) {
	expected := contracts(t)
	for _, item := range expected.Validations {
		t.Run(item.Name, func(t *testing.T) {
			input, err := v.Parse(item.Input)
			if err != nil {
				t.Fatal(err)
			}
			actual, err := agents.Validate(input)
			if (err == nil) != item.OK {
				t.Fatalf("agent validation differs from original Node: %v expectedOK%v", err, item.OK)
			}
			if item.OK {
				raw, err := actual.Encode("", false)
				if err != nil {
					t.Fatal(err)
				}
				sameJSON(t, raw, item.Value)
			}
		})
	}
	oracle := original(t)
	manifest, err := catalog.Load(oracle.Root)
	if err != nil {
		t.Fatal(err)
	}
	source, err := agents.Load(oracle.Root, manifest.Clients)
	if err != nil {
		t.Fatal(err)
	}
	if actual := agents.Compatibility(source); actual != expected.CompatibilityExport {
		t.Fatal("compatibility export exact bytes differ from original Node")
	}
}

type oracleNative struct {
	Client   string   `json:"client"`
	Selected []string `json:"selectedClients"`
	Rendered struct {
		Operations []oracleOperation `json:"operations"`
		Targets    []string          `json:"managedTargets"`
	} `json:"rendered"`
}
type oracleResults struct {
	Root   string            `json:"root"`
	Native []oracleNative    `json:"native"`
	Agents []json.RawMessage `json:"agents"`
	Routes []json.RawMessage `json:"routes"`
}

func sameStrings(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func TestCanonicalNativeEmittersMatchOriginalNode(t *testing.T) {
	oracle := original(t)
	manifest, err := catalog.Load(oracle.Root)
	if err != nil {
		t.Fatal(err)
	}
	for index, expected := range oracle.Native {
		t.Run(expected.Client+"/"+string(rune('A'+index)), func(t *testing.T) {
			var client catalog.Client
			selected := []catalog.Client{}
			for _, id := range expected.Selected {
				for _, item := range manifest.Clients {
					if item.ID == id {
						selected = append(selected, item)
					}
					if item.ID == expected.Client {
						client = item
					}
				}
			}
			operations, targets, err := emit.Render(oracle.Root, client, selected, map[string]string{})
			if err != nil {
				t.Fatal(err)
			}
			if !sameStrings(targets, expected.Rendered.Targets) {
				t.Fatalf("managed target order differs: got%v want%v", targets, expected.Rendered.Targets)
			}
			if len(operations) != len(expected.Rendered.Operations) {
				t.Fatalf("operation count %d != %d", len(operations), len(expected.Rendered.Operations))
			}
			for i, want := range expected.Rendered.Operations {
				got := operations[i]
				if got.Kind != want.Kind || got.TargetPath != want.Target {
					t.Fatalf("operation identity differs: %+v %+v", got, want)
				}
				parsed, err := v.Parse(want.Content)
				if err != nil {
					t.Fatal(err)
				}
				a, err := got.Content.Encode("", false)
				if err != nil {
					t.Fatal(err)
				}
				b, err := parsed.Encode("", false)
				if err != nil {
					t.Fatal(err)
				}
				if string(a) != string(b) {
					t.Fatalf("%s exact original producer content differs\ngot:%s\nwant:%s", got.TargetPath, a, b)
				}
			}
		})
	}
}
