package supervisor_test

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/rexleimo/aios/packages/aios-native/internal/process"
	"golang.org/x/sys/windows"
)

func probeEvent(name string, create bool) (windows.Handle, error) {
	p, err := windows.UTF16PtrFromString(name)
	if err != nil {
		return 0, err
	}
	if create {
		return windows.CreateEvent(nil, 1, 0, p)
	}
	return windows.OpenEvent(windows.EVENT_MODIFY_STATE|windows.SYNCHRONIZE, false, p)
}
func probeWait(t *testing.T, h windows.Handle, boundary string) {
	t.Helper()
	state, err := windows.WaitForSingleObject(h, 5000)
	if err != nil || state != windows.WAIT_OBJECT_0 {
		t.Fatalf("boundary=%s not observed: %v %v", boundary, state, err)
	}
}
func TestOutputBoundaryFixture(t *testing.T) {
	at := -1
	for i, arg := range os.Args {
		if arg == "--output-boundary-fixture" {
			at = i
			break
		}
	}
	if at < 0 {
		return
	}
	args := os.Args[at+1:]
	role, dir, nonce := args[0], args[1], args[2]
	name := func(boundary string) string { return `Local\AIOS-output-` + nonce + "-" + boundary }
	open := func(boundary string) windows.Handle {
		h, err := probeEvent(name(boundary), false)
		if err != nil {
			fmt.Fprintln(os.Stderr, "probe open owned event", boundary, err)
			os.Exit(5)
		}
		return h
	}
	if role == "parent" {
		child := exec.Command(os.Args[0], "-test.run=^TestOutputBoundaryFixture$", "--", "--output-boundary-fixture", "leaf", dir, nonce)
		child.Stdout, child.Stderr = os.Stdout, os.Stderr
		detach(child)
		if err := child.Start(); err != nil {
			fmt.Fprintln(os.Stderr, "probe create owned leaf", err)
			os.Exit(6)
		}
		stop := open("parent-stop")
		defer windows.CloseHandle(stop)
		_, _ = windows.WaitForSingleObject(stop, 30000)
		return
	}
	readySignal, permit, written := open("ready"), open("permit-write"), open("write-completed")
	defer windows.CloseHandle(readySignal)
	defer windows.CloseHandle(permit)
	defer windows.CloseHandle(written)
	raw, _ := json.Marshal(ready{os.Getpid(), nonce})
	if err := os.WriteFile(filepath.Join(dir, "ready.json"), raw, 0600); err != nil {
		fmt.Fprintln(os.Stderr, "probe ready publication", err)
		os.Exit(7)
	}
	_ = windows.SetEvent(readySignal)
	state, err := windows.WaitForSingleObject(permit, 30000)
	if err != nil || state != windows.WAIT_OBJECT_0 {
		return
	}
	text := "READY " + nonce + "\n"
	n, err := io.WriteString(os.Stdout, text)
	if err != nil || n != len(text) {
		os.Exit(8)
	}
	ack, _ := json.Marshal(map[string]any{"nonce": nonce, "pid": os.Getpid(), "writtenBytes": n, "writeReturnedSuccess": true})
	if err := os.WriteFile(filepath.Join(dir, "write-completed.json"), ack, 0600); err != nil {
		os.Exit(9)
	}
	_ = windows.SetEvent(written)
	stop := open("parent-stop")
	defer windows.CloseHandle(stop)
	_, _ = windows.WaitForSingleObject(stop, 30000)
}

func TestOutputBoundaryControlledCancellation(t *testing.T) {
	for _, phase := range []string{"ready-before-write", "write-before-forward"} {
		t.Run(phase, func(t *testing.T) {
			dir := t.TempDir()
			nonce := fmt.Sprintf("%d-%d", os.Getpid(), time.Now().UnixNano())
			name := func(boundary string) string { return `Local\AIOS-output-` + nonce + "-" + boundary }
			events := map[string]windows.Handle{}
			for _, boundary := range []string{"ready", "permit-write", "write-completed", "parent-stop"} {
				h, err := probeEvent(name(boundary), true)
				if err != nil {
					t.Fatal(err)
				}
				events[boundary] = h
				defer windows.CloseHandle(h)
			}
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			reader, writer := io.Pipe()
			defer writer.Close()
			input := &inputTracker{ReadCloser: reader}
			var out, stderr outputTracker
			run, err := process.StartOwned(ctx, process.Spec{Path: os.Args[0], Args: []string{"-test.run=^TestOutputBoundaryFixture$", "--", "--output-boundary-fixture", "parent", dir, nonce}, Cwd: dir, Env: os.Environ()}, input, &out, &stderr)
			if err != nil {
				t.Fatal(err)
			}
			defer func() {
				cancel()
				proof, err := run.Wait()
				if t.Failed() {
					t.Logf("diagnostic owned terminal proof=%+v wait=%v stdout=%q stderr=%q", proof, err, out.String(), stderr.String())
				}
				_ = run.Close()
			}()
			probeWait(t, events["ready"], "ready-file-published")
			identity := awaitReady(t, dir, nonce)
			handle, err := retain(identity.PID)
			if err != nil {
				t.Fatal(err)
			}
			defer handle.Close()
			if ended, err := handle.Ended(); err != nil || ended {
				t.Fatal("retained live leaf prerequisite failed", ended, err)
			}
			if phase == "write-before-forward" {
				if err := windows.SetEvent(events["permit-write"]); err != nil {
					t.Fatal(err)
				}
				probeWait(t, events["write-completed"], "kernel-stdout-write-returned-success")
			}
			cancel()
			proof, waitErr := run.Wait()
			if waitErr == nil || proof.CleanupError != nil || !proof.OwnedTreeGone || !proof.ReadersJoined || !proof.InputJoined || proof.State == "unprovable" {
				t.Fatalf("owned cancellation/join failed: %+v %v stderr=%s", proof, waitErr, stderr.String())
			}
			if input.active.Load() != 0 || out.active.Load() != 0 || stderr.active.Load() != 0 {
				t.Fatal("owned copiers still active")
			}
			ended, err := handle.Ended()
			if err != nil || !ended {
				t.Fatal("original retained leaf HANDLE not signaled", ended, err)
			}
			ack, ackErr := os.ReadFile(filepath.Join(dir, "write-completed.json"))
			if phase == "ready-before-write" {
				if !os.IsNotExist(ackErr) || strings.Contains(out.String(), "READY "+nonce) {
					t.Fatalf("pre-write cancellation produced impossible output or ack: %q %s %v", out.String(), ack, ackErr)
				}
			} else {
				if ackErr != nil {
					t.Fatal(ackErr)
				}
				got := strings.Contains(out.String(), "READY "+nonce)
				if !got {
					t.Fatalf("successful kernel stdout write was lost: output=%q writeAck=%s", out.String(), ack)
				}
			}
			t.Logf("boundary=%s nonce=%s retainedHANDLESignaled=%v output=%q writeAck=%s state=%s readersJoined=%v inputJoined=%v", phase, nonce, ended, out.String(), ack, proof.State, proof.ReadersJoined, proof.InputJoined)
		})
	}
}
