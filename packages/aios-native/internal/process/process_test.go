package process

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestMain(m *testing.M) {
	if Worker() {
		return
	}
	if len(os.Args) >= 3 && os.Args[1] == "--process-fixture" {
		switch os.Args[2] {
		case "inspect":
			input, err := io.ReadAll(os.Stdin)
			if err != nil {
				os.Exit(3)
			}
			cwd, _ := os.Getwd()
			_ = json.NewEncoder(os.Stdout).Encode(observation{
				Args: os.Args[3:], Cwd: cwd, Env: os.Getenv("AIOS_PROCESS_VALUE"),
				Inherited: os.Getenv("AIOS_PROCESS_INHERITED"),
				Length:    len(input), Digest: fmt.Sprintf("%x", sha256.Sum256(input)),
			})
		case "tree":
			child := exec.Command(os.Args[0], "--process-fixture", "pulse", os.Args[3])
			child.Stdout, child.Stderr = os.Stdout, os.Stderr
			if child.Start() != nil {
				os.Exit(4)
			}
			_ = child.Wait()
		case "pulse":
			for i := 0; ; i++ {
				_ = os.WriteFile(os.Args[3], []byte(strconv.Itoa(i)), 0600)
				time.Sleep(10 * time.Millisecond)
			}
		case "wait":
			time.Sleep(time.Minute)
		case "exit":
			fmt.Fprint(os.Stderr, "fixture stderr")
			os.Exit(23)
		}
		os.Exit(0)
	}
	os.Exit(m.Run())
}

type observation struct {
	Args      []string
	Cwd       string
	Env       string
	Inherited string
	Length    int
	Digest    string
}

func fixtureSpec(args ...string) Spec {
	return Spec{Path: os.Args[0], Args: append([]string{"--process-fixture"}, args...)}
}

func TestExactArgumentsInputAndEnvironment(t *testing.T) {
	t.Setenv("AIOS_PROCESS_INHERITED", "parent-only")
	args := []string{"", "two words", `a\b\`, `quote"inside`, "&|<>^%!", "$(echo wrong);'`", "第一行\n第二行"}
	spec := fixtureSpec(append([]string{"inspect"}, args...)...)
	spec.Cwd = t.TempDir()
	spec.Env = []string{"AIOS_PROCESS_VALUE=explicit value"}
	spec.Input = bytes.Repeat([]byte{0, '\n', '\r', 255, '"', '\\', 17}, 500000)
	var stdout, stderr bytes.Buffer
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	cmd, cleanup, err := Start(ctx, spec, &stdout, &stderr)
	if err != nil {
		t.Fatal(err)
	}
	defer cleanup()
	if err := cmd.Wait(); err != nil {
		t.Fatalf("wait: %v; stderr: %s", err, &stderr)
	}
	var got observation
	if err := json.Unmarshal(stdout.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got.Args, args) || filepath.Clean(got.Cwd) != filepath.Clean(spec.Cwd) || got.Env != "explicit value" || got.Inherited != "" {
		t.Fatalf("unexpected child state: %#v", got)
	}
	if got.Length != len(spec.Input) || got.Digest != fmt.Sprintf("%x", sha256.Sum256(spec.Input)) {
		t.Fatalf("stdin changed: length=%d digest=%s", got.Length, got.Digest)
	}
	cleanup()
}

func TestNilEnvironmentInheritsAndEmptyEnvironmentDoesNot(t *testing.T) {
	t.Setenv("AIOS_PROCESS_INHERITED", "parent-only")
	for _, explicit := range []bool{false, true} {
		t.Run(fmt.Sprint(explicit), func(t *testing.T) {
			spec := fixtureSpec("inspect")
			if explicit {
				spec.Env = []string{}
			}
			var out bytes.Buffer
			cmd, cleanup, err := Start(context.Background(), spec, &out, nil)
			if err != nil {
				t.Fatal(err)
			}
			defer cleanup()
			if err := cmd.Wait(); err != nil {
				t.Fatal(err)
			}
			var got observation
			if err := json.Unmarshal(out.Bytes(), &got); err != nil {
				t.Fatal(err)
			}
			want := "parent-only"
			if explicit {
				want = ""
			}
			if got.Inherited != want {
				t.Fatalf("environment: got %q, want %q", got.Inherited, want)
			}
		})
	}
}

func TestStartFailureAndBounds(t *testing.T) {
	for _, test := range []struct {
		name string
		spec Spec
	}{
		{"missing", Spec{Path: filepath.Join(t.TempDir(), "secret-command-missing"), Args: []string{"secret-argument"}}},
		{"cwd", Spec{Path: os.Args[0], Cwd: filepath.Join(t.TempDir(), "secret-missing-directory")}},
		{"metadata", Spec{Path: os.Args[0], Args: []string{strings.Repeat("x", 4*1024*1024)}}},
		{"input", Spec{Path: os.Args[0], Input: make([]byte, 8*1024*1024+1)}},
	} {
		t.Run(test.name, func(t *testing.T) {
			cmd, cleanup, err := Start(context.Background(), test.spec, nil, nil)
			if err == nil {
				cleanup()
				_ = cmd.Wait()
				t.Fatal("Start accepted invalid spec")
			}
			if cmd != nil || cleanup != nil || strings.Contains(err.Error(), "secret-") {
				t.Fatalf("unsafe failure: cmd=%v cleanup=%t error=%v", cmd != nil, cleanup != nil, err)
			}
		})
	}
}

func TestCancelledBeforeStart(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	cmd, cleanup, err := Start(ctx, fixtureSpec("wait"), nil, nil)
	if !errors.Is(err, context.Canceled) || cmd != nil || cleanup != nil {
		t.Fatalf("cancelled start: cmd=%v cleanup=%t err=%v", cmd != nil, cleanup != nil, err)
	}
}

func TestCancelKillsOwnedDescendants(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	pulse := filepath.Join(t.TempDir(), "pulse")
	cmd, cleanup, err := Start(ctx, fixtureSpec("tree", pulse), nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer cleanup()
	deadline := time.Now().Add(5 * time.Second)
	for {
		if _, err := os.ReadFile(pulse); err == nil {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("descendant did not start")
		}
		time.Sleep(10 * time.Millisecond)
	}
	cancel()
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	select {
	case err := <-done:
		if err == nil {
			t.Fatal("cancelled command succeeded")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("cancelled command did not exit")
	}
	cleanup()
	before, err := os.ReadFile(pulse)
	if err != nil {
		t.Fatal(err)
	}
	time.Sleep(150 * time.Millisecond)
	after, err := os.ReadFile(pulse)
	if err != nil || !bytes.Equal(before, after) {
		t.Fatal("owned descendant kept running after cancellation")
	}
}

func TestExitStatusAndUnreadInput(t *testing.T) {
	spec := fixtureSpec("exit")
	spec.Input = make([]byte, 8*1024*1024)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	var stderr bytes.Buffer
	cmd, cleanup, err := Start(ctx, spec, nil, &stderr)
	if err != nil {
		t.Fatal(err)
	}
	defer cleanup()
	var exit *exec.ExitError
	if err := cmd.Wait(); !errors.As(err, &exit) || exit.ExitCode() != 23 || stderr.String() != "fixture stderr" {
		t.Fatalf("exit status: err=%v stderr=%q", err, &stderr)
	}
}

func TestCancellationWithUnreadInput(t *testing.T) {
	spec := fixtureSpec("wait")
	spec.Input = make([]byte, 8*1024*1024)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	cmd, cleanup, err := Start(ctx, spec, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer cleanup()
	cancel()
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	select {
	case err := <-done:
		if err == nil {
			t.Fatal("cancelled command succeeded")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("unread input prevented cancellation")
	}
}

func TestCancellationDuringStartup(t *testing.T) {
	for i := 0; i < 16; i++ {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Millisecond)
		cmd, cleanup, err := Start(ctx, fixtureSpec("wait"), nil, nil)
		if err != nil {
			if !errors.Is(err, context.DeadlineExceeded) {
				t.Fatalf("startup cancellation: %v", err)
			}
		} else {
			if err := cmd.Wait(); err == nil {
				t.Fatal("cancelled command succeeded")
			}
			cleanup()
			cleanup()
		}
		cancel()
	}
}
