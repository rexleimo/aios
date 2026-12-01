package rex

import (
	"bytes"
	"context"
	"encoding/json"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime"
	"testing"
	"time"
)

func externalRex(t *testing.T) (*Client, string, string) {
	t.Helper()
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("cannot resolve test source")
	}
	root := ResolveRoot("", filepath.Clean(filepath.Join(filepath.Dir(file), "../../../../..")))
	if !HasPublicAPI(root) {
		t.Fatalf("external rex-harness public API not found from repository root %q", root)
	}
	node, err := exec.LookPath("node")
	if err != nil {
		t.Fatal("real Rex integration requires the repository's Node toolchain:", err)
	}
	client, err := NewClient(Config{
		Executable: node, Args: []string{filepath.Join(root, "rex-harness/bin/rex-harness.mjs")},
		Root: t.TempDir(), Timeout: 15 * time.Second,
	})
	if err != nil {
		t.Fatal(err)
	}
	return client, node, root
}

func TestGoEvaluationMatchesExternalRexPublicAPI(t *testing.T) {
	client, node, root := externalRex(t)
	request := map[string]any{
		"explicitIntent": "read-only",
		"observations": []any{map[string]any{
			"kind": "change.behavior-requested", "evidenceRefs": []string{"intent:original-public-reference"},
		}},
	}
	got, err := client.Call(context.Background(), "request.evaluate", map[string]any{"request": request})
	if err != nil {
		t.Fatal(err)
	}
	input, _ := json.Marshal(request)
	script := `import fs from 'node:fs'; import {pathToFileURL} from 'node:url';
const rex = await import(pathToFileURL(process.argv[1]).href);
console.log(JSON.stringify(rex.evaluateSoftwareRequest(JSON.parse(fs.readFileSync(0,'utf8')))));`
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	command := exec.CommandContext(ctx, node, "--input-type=module", "-e", script, filepath.Join(root, "rex-harness/src/index.mjs"))
	command.Stdin = bytes.NewReader(input)
	want, err := command.Output()
	if err != nil {
		t.Fatal("public JS comparison failed:", err)
	}
	var actual, expected any
	if json.Unmarshal(got, &actual) != nil || json.Unmarshal(want, &expected) != nil || !reflect.DeepEqual(actual, expected) {
		t.Fatal("Go transport changed the external product's canonical decision")
	}
}

func TestGoReceivesActualManifestAndTypedRejection(t *testing.T) {
	client, _, _ := externalRex(t)
	result, err := client.Call(context.Background(), "manifest.get", nil)
	if err != nil {
		t.Fatal(err)
	}
	var manifest map[string]json.RawMessage
	if json.Unmarshal(result, &manifest) != nil || len(manifest["capabilities"]) == 0 {
		t.Fatal("Rex manifest lost capability declarations")
	}
	_, err = client.Call(context.Background(), "operation.that.does.not.exist", nil)
	if _, ok := err.(*RemoteError); !ok {
		t.Fatalf("real Rex rejection lost its type: %v", err)
	}
}
