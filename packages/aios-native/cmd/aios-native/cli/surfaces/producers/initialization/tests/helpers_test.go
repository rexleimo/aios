package initialization_test

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	native "github.com/rexleimo/aios/packages/aios-native/internal/process"
)

type sourceReply struct {
	Result    json.RawMessage                              `json:"result"`
	Commands  struct{ SaveGuard, Rewrite, Offload string } `json:"commands"`
	RawBase64 string                                       `json:"rawBase64"`
	Error     *struct {
		Name, Message       string
		Code, Path, Syscall any
	} `json:"error"`
}

func put(t *testing.T, p string, raw []byte) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(p), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, raw, 0600); err != nil {
		t.Fatal(err)
	}
}
func read(t *testing.T, p string) []byte {
	t.Helper()
	raw, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}
func oracle(t *testing.T, input map[string]any) sourceReply {
	t.Helper()
	node, root := os.Getenv("LIFECYCLE_ORACLE_NODE"), os.Getenv("INIT_ORACLE_ROOT")
	if node == "" || root == "" {
		t.Fatal("frozen original oracle inputs required")
	}
	file := filepath.Join(t.TempDir(), "input.json")
	raw, err := json.Marshal(input)
	if err != nil {
		t.Fatal(err)
	}
	put(t, file, raw)
	script, err := filepath.Abs("oracle.mjs")
	if err != nil {
		t.Fatal(err)
	}
	// Do not inherit the runner's shared state redirect: each original helper
	// must act only on this fixture's workspace, like the canonical Go owner.
	env := []string{}
	for _, pair := range os.Environ() {
		if strings.HasPrefix(pair, "AIOS_PROJECT_STATE_DIR=") {
			continue
		}
		env = append(env, pair)
	}
	if override, ok := input["env"].(map[string]string); ok {
		for key, value := range override {
			env = append(env, key+"="+value)
		}
	}
	var out, stderr bytes.Buffer
	child, err := native.StartOwned(context.Background(), native.Spec{Path: node, Args: []string{script, root, file}, Cwd: input["workspace"].(string), Env: env}, nil, &out, &stderr)
	if err != nil {
		t.Fatal(err)
	}
	r, waitErr := child.Wait()
	closeErr := child.Close()
	if waitErr != nil || closeErr != nil || r.ChildExit != 0 || !r.ReadersJoined || !r.InputJoined || !r.OwnedTreeGone || r.CleanupError != nil {
		t.Fatalf("original oracle failed: %+v %v %v %s %s", r, waitErr, closeErr, out.String(), stderr.String())
	}
	var reply sourceReply
	if err = json.Unmarshal(out.Bytes(), &reply); err != nil {
		t.Fatalf("source envelope: %v %s", err, out.String())
	}
	return reply
}
