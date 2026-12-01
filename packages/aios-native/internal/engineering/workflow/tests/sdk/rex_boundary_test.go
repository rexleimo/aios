// Permanent destination: tests/sdk/rex_boundary_test.go, after authorized Rex rehome.
package workflowsdk_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	rex "github.com/rexleimo/aios/packages/aios-native/internal/engineering/rex"
)

func TestRexSDKUsesActualIndependentPublicJSON(t *testing.T) {
	runtime, entry := os.Getenv("AIOS_WORKFLOW_REX_RUNTIME"), os.Getenv("AIOS_WORKFLOW_REX_ENTRY")
	if !filepath.IsAbs(runtime) || !filepath.IsAbs(entry) {
		t.Fatal("HARNESS_PREREQUISITE: parent-admitted actual independent Rex runtime/entry required")
	}
	root := t.TempDir()
	client, err := rex.NewClient(rex.Config{Executable: runtime, Args: []string{entry}, Root: root, Timeout: 20 * time.Second})
	if err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		operation string
		params    string
	}{
		{"request.evaluate", `{"request":{"explicitIntent":"read-only"}}`},
		{"manifest.get", `{}`},
		{"catalog.get", `{}`},
		{"standards.measure", `{"metric":"directoryEntries","trackedPaths":["one/source.go"]}`},
		{"standards.config", `{}`},
		{"artifact.normalize", `{"artifactType":"unsupported-kind","artifact":{}}`},
		{"unsupported.operation", `{}`},
	}
	compact := func(raw []byte) []byte {
		var output bytes.Buffer
		if err := json.Compact(&output, raw); err != nil {
			t.Fatal(err)
		}
		return output.Bytes()
	}
	for _, row := range cases {
		t.Run(row.operation, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
			defer cancel()
			input, _ := json.Marshal(map[string]any{"schemaVersion": 1, "operation": row.operation, "params": json.RawMessage(row.params)})
			oracle := exec.CommandContext(ctx, runtime, entry, "api", "--root", root)
			oracle.Dir = root
			oracle.Stdin = bytes.NewReader(input)
			var diagnostic bytes.Buffer
			oracle.Stderr = &diagnostic
			raw, oracleErr := oracle.Output()
			var expected struct {
				OK     bool            `json:"ok"`
				Result json.RawMessage `json:"result"`
				Error  json.RawMessage `json:"error"`
			}
			if json.Unmarshal(raw, &expected) != nil || expected.OK != (oracleErr == nil) {
				t.Fatalf("HARNESS_ORACLE_FAILURE: actual external Rex protocol invalid: %s %s %v", raw, diagnostic.Bytes(), oracleErr)
			}
			actual, callErr := client.Call(ctx, row.operation, json.RawMessage(row.params))
			if expected.OK {
				if callErr != nil || !bytes.Equal(compact(actual), compact(expected.Result)) {
					t.Fatalf("Go changed public Rex result: actual=%s expected=%s err=%v", actual, expected.Result, callErr)
				}
				return
			}
			var remote *rex.RemoteError
			if !errors.As(callErr, &remote) {
				t.Fatalf("Go lost typed public rejection: %v", callErr)
			}
			encoded, _ := json.Marshal(remote)
			if !bytes.Equal(compact(encoded), compact(expected.Error)) {
				t.Fatalf("Go changed typed error: actual=%s expected=%s", encoded, expected.Error)
			}
		})
	}
}
