package leases_test

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	directorylink "github.com/rexleimo/aios/packages/aios-native/cmd/aios-native/cli/surfaces/producers/skills/directory-link"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow/storage/lease"
	fixture "github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow/tests/hostfixture"
)

func TestMain(m *testing.M) { fixture.Main(m) }
func TestStableGuardSurvivesRelease(t *testing.T) {
	root := t.TempDir()
	release, err := lease.Acquire(context.Background(), root)
	if err != nil {
		t.Fatal(err)
	}
	target := filepath.Join(root, ".aios", "planning", ".host.guard")
	before, err := os.Stat(target)
	if err != nil {
		t.Fatal(err)
	}
	if err = release(); err != nil {
		t.Fatal(err)
	}
	after, err := os.Stat(target)
	if err != nil || !os.SameFile(before, after) {
		t.Fatalf("stable OS guard was unlinked: %v", err)
	}
	if _, err = os.Stat(target + ".owner.json"); !os.IsNotExist(err) {
		t.Fatalf("released owner record remains: %v", err)
	}
	release, err = lease.Acquire(context.Background(), root)
	if err != nil {
		t.Fatal(err)
	}
	if err = release(); err != nil {
		t.Fatal(err)
	}
}
func TestCanonicalWorkspaceAliasSerializes(t *testing.T) {
	root := t.TempDir()
	alias := filepath.Join(t.TempDir(), "alias")
	if err := directorylink.Create(root, alias); err != nil {
		t.Fatalf("actual alias prerequisite unavailable: %v", err)
	}
	release, err := lease.Acquire(context.Background(), root)
	if err != nil {
		t.Fatal(err)
	}
	defer release()
	ctx, cancel := context.WithTimeout(context.Background(), 150*time.Millisecond)
	defer cancel()
	if second, err := lease.Acquire(ctx, alias); err == nil {
		_ = second()
		t.Fatal("canonical alias bypassed held guard")
	} else if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatal(err)
	}
}
func TestSharedRexParentSerializesDistinctWorkspaces(t *testing.T) {
	root1, root2, shared := t.TempDir(), t.TempDir(), t.TempDir()
	for _, root := range []string{root1, root2} {
		if err := directorylink.Create(shared, filepath.Join(root, ".rex-harness")); err != nil {
			t.Fatalf("actual shared-parent prerequisite unavailable: %v", err)
		}
	}
	release, err := lease.AcquireAuthority(context.Background(), root1)
	if err != nil {
		t.Fatal(err)
	}
	defer release()
	ctx, cancel := context.WithTimeout(context.Background(), 150*time.Millisecond)
	defer cancel()
	if second, err := lease.AcquireAuthority(ctx, root2); err == nil {
		_ = second()
		t.Fatal("shared Rex state parent escaped coordinator")
	} else if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatal(err)
	}
}
func TestGuardReplacementPreservesSuccessor(t *testing.T) {
	root := t.TempDir()
	release, err := lease.Acquire(context.Background(), root)
	if err != nil {
		t.Fatal(err)
	}
	target := filepath.Join(root, ".aios", "planning", ".host.guard")
	if err = os.Rename(target, target+".former"); err != nil {
		_ = release()
		t.Fatal(err)
	}
	if err = os.WriteFile(target, nil, 0600); err != nil {
		t.Fatal(err)
	}
	successor := []byte(`{"nonce":"successor-owned-record"}`)
	if err = os.WriteFile(target+".owner.json", successor, 0600); err != nil {
		t.Fatal(err)
	}
	if err = release(); err == nil {
		t.Fatal("guard identity replacement was not reported")
	}
	after, err := os.ReadFile(target + ".owner.json")
	if err != nil || string(after) != string(successor) {
		t.Fatalf("former owner removed successor record: %s %v", after, err)
	}
}
func TestActualProcessCreationIdentity(t *testing.T) {
	first, alive, err := lease.Identity(os.Getpid())
	if err != nil || !alive || first == "" {
		t.Fatalf("OS process identity unavailable: %q %v %v", first, alive, err)
	}
	again, alive, err := lease.Identity(os.Getpid())
	if err != nil || !alive || again != first {
		t.Fatal("same live process lost creation identity")
	}
	_, alive, err = lease.Identity(2147483647)
	if err != nil || alive {
		t.Fatalf("absent process was not proven absent: %v %v", alive, err)
	}
}
func TestOwnedGuardChild(t *testing.T) {
	if os.Getenv("WORKFLOW_GUARD_CHILD") != "1" {
		return
	}
	root := os.Getenv("WORKFLOW_GUARD_ROOT")
	release, err := lease.AcquireAuthority(context.Background(), root)
	if err != nil {
		t.Fatal(err)
	}
	defer release()
	fmt.Fprintln(os.Stdout, "GUARD_READY")
	_, _ = bufio.NewReader(os.Stdin).ReadString('\n')
}
func TestKernelGuardRecoversAfterOwnedChildDeath(t *testing.T) {
	root := t.TempDir()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	command := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestOwnedGuardChild$")
	command.Env = append(os.Environ(), "WORKFLOW_GUARD_CHILD=1", "WORKFLOW_GUARD_ROOT="+root)
	input, err := command.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	defer input.Close()
	output, err := command.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err = command.Start(); err != nil {
		t.Fatal(err)
	}
	joined := false
	defer func() {
		if !joined {
			_ = command.Process.Kill()
			_ = command.Wait()
		}
	}()
	line, err := bufio.NewReader(output).ReadString('\n')
	if err != nil || line != "GUARD_READY\n" {
		t.Fatalf("guard child failed before readiness: %q %v", line, err)
	}
	if err = command.Process.Kill(); err != nil {
		t.Fatal(err)
	}
	_ = command.Wait()
	joined = true
	release, err := lease.AcquireAuthority(ctx, root)
	if err != nil {
		t.Fatal(err)
	}
	if err = release(); err != nil {
		t.Fatal(err)
	}
}
