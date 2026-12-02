package integrity_test

import (
	"context"
	"testing"

	"github.com/rexleimo/aios/packages/aios-native/internal/process"
)

func TestPublicCommandRetainsActualSuspendedTarget(t *testing.T) {
	spec, ackPath, nonce := fixtureSpec(t, "natural")
	spec.Input = payload(0x17)
	var stdout, stderr capture
	cmd, cleanup, err := process.Start(context.Background(), spec, &stdout, &stderr)
	if err != nil {
		t.Fatal(err)
	}
	defer cleanup()
	original, creation := retain(t, cmd.Process.Pid)
	if err := cmd.Wait(); err != nil {
		t.Fatal(err)
	}
	cleanup()
	ack := checkBytes(t, ackPath, nonce, &stdout, &stderr, true)
	checkRetained(t, original, creation)
	if cmd.Process.Pid != ack.PID {
		t.Fatalf("public command identifies an extra proxy instead of actual target: commandPID=%d sourceWriterPID=%d", cmd.Process.Pid, ack.PID)
	}
	if cmd.ProcessState.ExitCode() != 0 {
		t.Fatal("actual target exit code lost", cmd.ProcessState)
	}
	t.Logf("publicCmdPID=%d equals actual writerPID=%d; original target HANDLE settled", cmd.Process.Pid, ack.PID)
}
