package execution_test

import (
	"bytes"
	"context"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/execution/clients"
	"github.com/rexleimo/aios/packages/aios-native/internal/process"
)

func TestEXEC_A15_A16_OwnerRacesLeaveForeignSiblingAlive(t *testing.T) {
	s := newScenario(t, "wait")
	sibling := exec.Command(fixtureBinary, "--leaf")
	sibling.Dir = s.caller
	sibling.Env = s.env
	if err := sibling.Start(); err != nil {
		t.Fatal(err)
	}
	siblingDone := make(chan error, 1)
	go func() { siblingDone <- sibling.Wait() }()
	t.Cleanup(func() {
		_ = sibling.Process.Kill()
		select {
		case <-siblingDone:
		case <-time.After(5 * time.Second):
			t.Error("synthetic sibling did not join")
		}
	})
	var stdout, stderr bytes.Buffer
	run, err := process.StartOwned(context.Background(), process.Spec{Path: fixtureBinary, Cwd: s.caller, Env: s.env}, nil, &stdout, &stderr)
	if err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	failures := make(chan string, 12)
	for i := 0; i < 4; i++ {
		wg.Add(3)
		go func() {
			defer wg.Done()
			proof, _ := run.Wait()
			if !proof.OwnedTreeGone || !proof.InputJoined || !proof.ReadersJoined {
				failures <- "wait lacked owned barrier"
			}
		}()
		go func() {
			defer wg.Done()
			proof, _ := run.Cancel("synthetic race")
			if !proof.OwnedTreeGone {
				failures <- "cancel lacked owned barrier"
			}
		}()
		go func() { defer wg.Done(); _ = run.Close() }()
	}
	wg.Wait()
	close(failures)
	for failure := range failures {
		t.Error(failure)
	}
	select {
	case <-siblingDone:
		t.Fatal("foreign sibling was terminated by owned cleanup")
	default:
	}
}
func TestEXEC_A08_A16_CaptureNonceAndUnknownOwnershipDenyCleanup(t *testing.T) {
	for _, collection := range []string{"complete", "start-error"} {
		t.Run(collection, func(t *testing.T) {
			dir := t.TempDir()
			file := filepath.Join(dir, "owner.json")
			if err := os.WriteFile(file, []byte(`{"Nonce":"foreign"}`), 0600); err != nil {
				t.Fatal(err)
			}
			capture := &clients.Capture{Directory: dir, Nonce: "expected", Collection: collection}
			for i := 0; i < 2; i++ {
				if capture.Close() == nil {
					t.Fatal("unproven/wrong-nonce cleanup accepted")
				}
				if _, err := os.Stat(file); err != nil {
					t.Fatal("foreign marker removed:", err)
				}
			}
		})
	}
}
func TestEXEC_A14_OwnerRejectsConflictingInputWithoutLaunch(t *testing.T) {
	s := newScenario(t, "record")
	run, err := process.StartOwned(context.Background(), process.Spec{Path: fixtureBinary, Cwd: s.caller, Env: s.env, Input: []byte("finite")}, io.NopCloser(strings.NewReader("stream")), io.Discard, io.Discard)
	if err == nil || run != nil || len(s.calls(t)) != 0 {
		t.Fatal("conflicting finite/stream input reached executable")
	}
}
func TestEXEC_A06_RelativePATHUsesCallerCWD(t *testing.T) {
	s := newScenario(t, "record")
	relative, err := filepath.Rel(s.caller, s.bin)
	if err != nil {
		t.Fatal(err)
	}
	s.set("PATH", relative)
	result, err := (clients.Runner{Process: clients.NativeProcess{}}).Invoke(context.Background(), clients.Input{Client: "codex-cli", Prompt: "P", Caller: s.launch()})
	if err != nil {
		t.Fatal(err)
	}
	defer closeCapture(t, result)
	if result.ExitCode != 0 || len(s.calls(t)) != 1 {
		t.Fatalf("relative PATH relocated away from caller: %+v", result)
	}
}
