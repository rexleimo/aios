//go:build windows || linux

package supervisor_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/rexleimo/aios/packages/aios-native/internal/process"
)

type ready struct {
	PID   int
	Nonce string
}

func TestMain(m *testing.M) {
	if process.Worker() {
		return
	}
	if len(os.Args) > 2 && os.Args[1] == "--join-fixture" {
		fixture(os.Args[2:])
		return
	}
	os.Exit(m.Run())
}
func fixture(args []string) {
	mode, dir, nonce := args[0], args[1], args[2]
	if mode == "leaf" {
		raw, _ := json.Marshal(ready{os.Getpid(), nonce})
		if _, err := fmt.Println("READY", nonce); err != nil {
			os.Exit(4)
		}
		_ = os.WriteFile(filepath.Join(dir, "ready.json"), raw, 0600)
		until := time.Now().Add(30 * time.Second)
		for {
			if time.Now().After(until) {
				return
			}
			time.Sleep(time.Second)
		}
	}
	child := exec.Command(os.Args[0], "--join-fixture", "leaf", dir, nonce)
	child.Stdout, child.Stderr = os.Stdout, os.Stderr
	if args[3] == "detached" {
		detach(child)
	}
	if child.Start() != nil {
		os.Exit(3)
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "release")); err == nil {
			break
		}
		time.Sleep(time.Millisecond)
	}
	if mode == "exit" {
		return
	}
	if mode == "exit23" {
		os.Exit(23)
	}
	for {
		time.Sleep(time.Second)
	}
}
func awaitReady(t *testing.T, dir, nonce string) ready {
	t.Helper()
	until := time.Now().Add(5 * time.Second)
	for {
		raw, err := os.ReadFile(filepath.Join(dir, "ready.json"))
		var r ready
		if err == nil && json.Unmarshal(raw, &r) == nil && r.Nonce == nonce && r.PID > 0 {
			return r
		}
		if time.Now().After(until) {
			t.Fatal("creation/argv handshake missing", nonce)
		}
		time.Sleep(time.Millisecond)
	}
}

type inputTracker struct {
	io.ReadCloser
	active atomic.Int32
}

func (r *inputTracker) Read(b []byte) (int, error) {
	r.active.Add(1)
	defer r.active.Add(-1)
	return r.ReadCloser.Read(b)
}

type outputTracker struct {
	bytes.Buffer
	active atomic.Int32
}

func (w *outputTracker) Write(b []byte) (int, error) {
	w.active.Add(1)
	defer w.active.Add(-1)
	return w.Buffer.Write(b)
}

func TestOwnedKernelJoinsBeforeReturn(t *testing.T) {
	for _, mode := range []string{"exit", "exit23", "cancel", "deadline"} {
		for _, group := range []string{"group", "detached"} {
			t.Run(mode+"/"+group, func(t *testing.T) {
				dir := t.TempDir()
				nonce := fmt.Sprintf("owned-%d-%d", os.Getpid(), time.Now().UnixNano())
				foreignDir := t.TempDir()
				foreign := exec.Command(os.Args[0], "--join-fixture", "leaf", foreignDir, nonce+"-foreign")
				foreign.Stdout = io.Discard
				if err := foreign.Start(); err != nil {
					t.Fatal(err)
				}
				defer func() { _ = foreign.Process.Kill(); _ = foreign.Wait() }()
				sentinel := awaitReady(t, foreignDir, nonce+"-foreign")
				sentinelHandle, err := retain(sentinel.PID)
				if err != nil {
					t.Fatal(err)
				}
				defer sentinelHandle.Close()
				ctx, cancel := context.WithCancel(context.Background())
				defer cancel()
				if mode == "deadline" {
					ctx, cancel = context.WithTimeout(context.Background(), 2*time.Second)
					defer cancel()
				}
				reader, writer := io.Pipe()
				defer writer.Close()
				input := &inputTracker{ReadCloser: reader}
				var out, errout outputTracker
				spec := process.Spec{Path: os.Args[0], Args: []string{"--join-fixture", mode, dir, nonce, group}, Cwd: dir, Env: os.Environ()}
				run, err := process.StartOwned(ctx, spec, input, &out, &errout)
				if err != nil {
					t.Fatal(err)
				}
				defer run.Close()
				child := awaitReady(t, dir, nonce)
				handle, err := retain(child.PID)
				if err != nil {
					t.Fatal(err)
				}
				defer handle.Close()
				if ended, err := handle.Ended(); err != nil || ended {
					t.Fatal("descendant not alive before release", ended, err)
				}
				if err := os.WriteFile(filepath.Join(dir, "release"), []byte(nonce), 0600); err != nil {
					t.Fatal(err)
				}
				if mode == "cancel" {
					cancel()
				}
				started := time.Now()
				result, waitErr := run.Wait()
				if time.Since(started) > 8*time.Second {
					t.Fatal("join exceeded bounded completion; fixture guard is not cleanup evidence")
				}
				if mode == "exit" && waitErr != nil {
					t.Fatalf("normal wait: %v %+v stderr=%s", waitErr, result, errout.String())
				}
				if mode != "exit" && waitErr == nil {
					t.Fatal("failure/cancellation status lost", result)
				}
				if mode == "exit23" && result.ChildExit != 23 {
					t.Fatal("exit status lost", result)
				}
				if !result.OwnedTreeGone || !result.ReadersJoined || !result.InputJoined || result.State == "unprovable" || result.CleanupError != nil {
					t.Fatalf("cleanup failed %+v stderr=%s", result, errout.String())
				}
				if input.active.Load() != 0 || out.active.Load() != 0 || errout.active.Load() != 0 {
					t.Fatal("copier still active")
				}
				if !strings.Contains(out.String(), "READY "+nonce) {
					t.Fatalf("raw output lost: %q", out.String())
				}
				ended, err := handle.Ended()
				if err != nil || !ended {
					t.Fatal("retained owned identity not terminated and reaped", ended, err, result)
				}
				foreignEnded, err := sentinelHandle.Ended()
				if err != nil || foreignEnded {
					t.Fatal("independent sentinel changed", foreignEnded, err)
				}
				repeated, repeatedErr := run.Wait()
				repeatedValue := repeated
				repeatedValue.JobProof = result.JobProof
				if repeatedValue != result || !reflect.DeepEqual(repeated.JobProof, result.JobProof) || (repeatedErr == nil) != (waitErr == nil) {
					t.Fatal("repeat Wait changed settlement", repeated, repeatedErr)
				}
				t.Logf("nonce=%s descendant=%d state=%s retainedIdentityJoined=%v sentinel=%d alive; readers/input joined before repeat Wait", nonce, child.PID, result.State, ended, sentinel.PID)
			})
		}
	}
}
