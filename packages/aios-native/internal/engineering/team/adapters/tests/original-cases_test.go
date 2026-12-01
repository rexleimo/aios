package adapters_test

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	teamcli "github.com/rexleimo/aios/packages/aios-native/cmd/aios-native/cli/engineering/team"
)

// These are the unchanged original finite requests. SDK output and a separate
// original Node process are retained; no derived observer boolean is invented.
func TestIndependentOriginalFilePolicyRequestsThroughPublicSDK(t *testing.T) {
	data, err := os.ReadFile(filepath.Join(os.Getenv("TEAM_COMPLETION_SANDBOX"), "original-cases.json"))
	if err != nil {
		t.Fatal(err)
	}
	var input struct {
		Rows []struct {
			ScenarioID, Directory string
			Request               json.RawMessage
			Assertions            []struct {
				Path, Operator string
				Expected       any
			}
		}
	}
	if err := json.Unmarshal(data, &input); err != nil {
		t.Fatal(err)
	}
	if len(input.Rows) != 3 {
		t.Fatal("three immutable requests required", len(input.Rows))
	}
	for _, row := range input.Rows {
		t.Run(row.ScenarioID, func(t *testing.T) {
			attempt, err := os.MkdirTemp(filepath.Join(row.Directory, "raw"), "sdk-")
			if err != nil {
				t.Fatal(err)
			}
			workspace := filepath.Join(attempt, "workspace")
			if err := os.Mkdir(workspace, 0700); err != nil {
				t.Fatal(err)
			}
			app := defaultApp(t, workspace)
			originalRequest, err := os.ReadFile(filepath.Join(row.Directory, "original-request.json"))
			if err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(attempt, "request.raw"), originalRequest, 0600); err != nil {
				t.Fatal(err)
			}
			var output bytes.Buffer
			err = teamcli.SDK(context.Background(), bytes.NewReader(originalRequest), &output, app.Team)
			if err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(attempt, "go-sdk-output.json"), output.Bytes(), 0600); err != nil {
				t.Fatal(err)
			}
			var request struct{ Inputs json.RawMessage }
			if err := json.Unmarshal(originalRequest, &request); err != nil {
				t.Fatal(err)
			}
			want := original(t, "file-policy-oracle.mjs", map[string]any{"inputs": request.Inputs})
			if err := os.WriteFile(filepath.Join(attempt, "original-node-output.json"), want, 0600); err != nil {
				t.Fatal(err)
			}
			t.Logf("ORIGINAL_SDK_OBSERVATION scenario=%s raw=%s", row.ScenarioID, attempt)
			var actual, expected map[string]any
			if err := json.Unmarshal(output.Bytes(), &actual); err != nil {
				t.Fatal(err)
			}
			if err := json.Unmarshal(want, &expected); err != nil {
				t.Fatal(err)
			}
			for _, rule := range row.Assertions {
				if rule.Operator != "equals" || rule.Path != "ok" {
					t.Fatal("unsupported original assertion", rule)
				}
				if actual[rule.Path] != rule.Expected || expected[rule.Path] != rule.Expected {
					t.Fatalf("original %s: native %v Node %v expected %v", rule.Path, actual[rule.Path], expected[rule.Path], rule.Expected)
				}
			}
			if !reflect.DeepEqual(actual, expected) {
				t.Fatalf("complete original file-policy output differs: native %s Node %s", output.Bytes(), want)
			}
		})
	}
}
