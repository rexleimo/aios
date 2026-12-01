package plugins_test

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	adapter "github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/adapters/guests"
)

func TestActualProviderFirstChunkTimeoutAndJoin(t *testing.T) {
	for _, row := range []struct{ name, source, message string }{
		{"complete", `process.stdin.resume();process.stdin.on('end',()=>{process.stdout.write('\n');setTimeout(()=>process.stdout.write('{"ok":true}\n'),20)});`, ""},
		{"fragment", `process.stdin.resume();process.stdin.on('end',()=>{process.stdout.write('{"ok":');setTimeout(()=>process.stdout.write('true}\n'),500)});`, "provider host returned invalid JSON"},
		{"early-exit", `process.stdin.resume();process.stdin.on('end',()=>{process.stderr.write('fixture stderr');process.exit(7)});`, "provider host exited (code 7) before responding: fixture stderr"},
		{"timeout", `process.stdin.resume();setInterval(()=>{},1000);`, "provider host timed out after 11000ms"},
	} {
		t.Run(row.name, func(t *testing.T) {
			dir := t.TempDir()
			entry := filepath.Join(dir, "external-provider.mjs")
			if err := os.WriteFile(entry, []byte(row.source), 0600); err != nil {
				t.Fatal(err)
			}
			bound, err := adapter.Bind(entry)
			if err != nil {
				t.Fatal(err)
			}
			node, err := adapter.Bind(os.Getenv("AIOS_EXTERNAL_GUEST_NODE"))
			if err != nil {
				t.Fatal(err)
			}
			result, err := (adapter.Provider{Executable: node, Cwd: dir, Env: os.Environ()}).Call(context.Background(), adapter.ProviderRequest{Entry: bound, Method: "models"})
			if row.message == "" {
				if err != nil || string(result.Value) != `{"ok":true}` {
					t.Fatalf("value %s error %v", result.Value, err)
				}
			} else if err == nil || err.Error() != row.message {
				t.Fatalf("got %v want %s", err, row.message)
			}
			if !result.Lifecycle.OwnedTreeGone || !result.Lifecycle.ReadersJoined || !result.Lifecycle.InputJoined || len(result.Lifecycle.Proof) == 0 {
				t.Fatalf("cleanup not proven: %+v", result.Lifecycle)
			}
		})
	}
}
