package plugins_test

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	adapter "github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/adapters/guests"
	guest "github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/application/plugins/guests"
	"github.com/rexleimo/aios/packages/aios-native/internal/process"
)

func resolveGuestNode(t *testing.T) string {
	t.Helper()
	node := os.Getenv("AIOS_EXTERNAL_GUEST_NODE")
	if node == "" {
		found, err := exec.LookPath("node")
		if err != nil {
			t.Fatalf("external guest Node runtime unavailable: %v", err)
		}
		node = found
	}
	abs, err := filepath.Abs(node)
	if err != nil {
		t.Fatal(err)
	}
	return abs
}

func TestMain(m *testing.M) {
	if process.Worker() {
		return
	}
	os.Exit(m.Run())
}
func interpreter(t *testing.T) adapter.Interpreter {
	t.Helper()
	worker, err := filepath.Abs("../../adapters/guests/worker.mjs")
	if err != nil {
		t.Fatal(err)
	}
	bind := func(file string) adapter.BoundFile {
		b, err := adapter.Bind(file)
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	node := resolveGuestNode(t)
	return adapter.Interpreter{Executable: bind(node), Worker: bind(worker), Graph: bind(filepath.Join(filepath.Dir(worker), "graph.mjs")), Cwd: t.TempDir(), Env: os.Environ()}
}
func TestActualExternalHookPhasesAndJoin(t *testing.T) {
	host := guest.Host{Interpreter: interpreter(t)}
	for _, row := range []struct{ name, source, message string }{
		{"blank", " ", ""},
		{"missing", "const absent = 1;", ""},
		{"function", "function onRequest() { return function() {}; }", "hook result is not cloneable"},
		{"throw", "function onRequest() { throw Error('fixture'); }", "hook onRequest threw"},
		{"codegen", "const value = eval('1');", "plugin hook failed to load"},
		{"compile", "function {", "plugin source is not valid JS"},
	} {
		t.Run(row.name, func(t *testing.T) {
			source, err := guest.AdmitExternal("owned-fixture", row.source)
			if err != nil {
				t.Fatal(err)
			}
			result, err := host.Invoke(context.Background(), guest.Request{Source: source, Hook: "onRequest"})
			if err != nil {
				t.Fatal(err)
			}
			if result.OK != (row.message == "") || result.Error != row.message {
				t.Fatalf("unexpected result: %+v", result)
			}
			if row.name != "blank" && (!result.Lifecycle.OwnedTreeGone || !result.Lifecycle.InputJoined || !result.Lifecycle.ReadersJoined || len(result.Lifecycle.Proof) == 0) {
				t.Fatal("actual owner proof absent")
			}
			if result.OK {
				var graph struct{ Root struct{ Tag string } }
				if err := json.Unmarshal(result.Value, &graph); err != nil || graph.Root.Tag != "undefined" {
					t.Fatalf("undefined collapsed: %s", result.Value)
				}
			}
		})
	}
}
