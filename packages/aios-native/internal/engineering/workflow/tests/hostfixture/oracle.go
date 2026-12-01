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

func OracleSourceRoot() string { return os.Getenv("AIOS_WORKFLOW_SOURCE_ORACLE") }

func (peer *Peer) Oracle(t *testing.T, name, script string, args ...string) j.Value {
	t.Helper()
	program := filepath.Join(peer.Root, name+".mjs")
	if err := os.WriteFile(program, []byte(script), 0600); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	var out, stderr bytes.Buffer
	command, cleanup, err := process.Start(ctx, process.Spec{Path: os.Getenv("AIOS_WORKFLOW_REX_RUNTIME"), Args: append([]string{program}, args...), Cwd: peer.Root}, &out, &stderr)
	if err != nil {
		t.Fatal(err)
	}
	identity, alive, identityErr := lease.Identity(command.Process.Pid)
	err = command.Wait()
	cleanup()
	peer.Processes = append(peer.Processes, p.Object("pid", command.Process.Pid, "creationIdentity", identity, "aliveAtIdentityRead", alive, "identityReadSucceeded", identityErr == nil, "waitCompleted", true, "ownedCleanupReturned", true))
	peer.Assertions = append(peer.Assertions, p.Object("id", "source-oracle", "path", program, "sha256", p.Hash([]byte(script)), "passed", err == nil))
	if err != nil {
		t.Fatalf("source oracle %s failed: %v %s", name, err, stderr.String())
	}
	value, err := j.Parse(out.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	return value
}
