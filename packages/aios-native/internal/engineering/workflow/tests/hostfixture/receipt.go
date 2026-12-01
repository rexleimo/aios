package hostfixture

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	p "github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow/plan"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow/storage/lease"
	j "github.com/rexleimo/aios/packages/aios-native/internal/interception/jsonvalue"
	"github.com/rexleimo/aios/packages/aios-native/internal/process"
)

func (peer *Peer) Capture(t *testing.T, program string) j.Value {
	t.Helper()
	runtime, entry := os.Getenv("AIOS_WORKFLOW_REX_RUNTIME"), os.Getenv("AIOS_WORKFLOW_REX_ENTRY")
	args := []string{entry, "receipt", "--root", peer.Root, "--", runtime, program}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	var out, stderr bytes.Buffer
	command, cleanup, err := process.Start(ctx, process.Spec{Path: runtime, Args: args, Cwd: peer.Root}, &out, &stderr)
	if err != nil {
		t.Fatal(err)
	}
	identity, alive, identityErr := lease.Identity(command.Process.Pid)
	waitErr := command.Wait()
	cleanup()
	peer.Processes = append(peer.Processes, p.Object("pid", command.Process.Pid, "creationIdentity", identity, "aliveAtIdentityRead", alive, "identityReadSucceeded", identityErr == nil, "waitCompleted", true, "ownedCleanupReturned", true))
	result, parseErr := j.Parse(out.Bytes())
	peer.Calls = append(peer.Calls, p.Object("executable", runtime, "argv", args, "root", peer.Root, "stdout", out.String(), "stderr", stderr.String(), "joined", true))
	if waitErr != nil || parseErr != nil {
		t.Fatalf("public receipt capture failed: %v %v %s", waitErr, parseErr, stderr.String())
	}
	return result
}
func (peer *Peer) ReceiptPair(t *testing.T) (j.Value, j.Value) {
	t.Helper()
	program := filepath.Join(peer.Root, "scenario.mjs")
	source := []byte("import fs from 'node:fs';\nprocess.exit(fs.existsSync(new URL('./green', import.meta.url)) ? 0 : 1);\n")
	if err := os.WriteFile(program, source, 0600); err != nil {
		t.Fatal(err)
	}
	red := peer.Capture(t, program)
	if err := os.WriteFile(filepath.Join(peer.Root, "green"), []byte("owned inert fixture\n"), 0600); err != nil {
		t.Fatal(err)
	}
	green := peer.Capture(t, program)
	peer.Assertions = append(peer.Assertions, p.Object("id", "inert-scenario-source", "path", program, "sha256", p.Hash(source), "passed", true))
	return red, green
}
