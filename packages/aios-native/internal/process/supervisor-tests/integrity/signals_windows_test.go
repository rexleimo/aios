package integrity_test

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/rexleimo/aios/packages/aios-native/internal/process"
	"golang.org/x/sys/windows"
)

func signalReady() error {
	name := os.Getenv("BYTE_READY_EVENT")
	if name == "" {
		return nil
	}
	p, err := windows.UTF16PtrFromString(name)
	if err != nil {
		return err
	}
	h, err := windows.OpenEvent(windows.EVENT_MODIFY_STATE, false, p)
	if err != nil {
		return err
	}
	defer windows.CloseHandle(h)
	return windows.SetEvent(h)
}
func newEvent(t *testing.T, nonce string) (windows.Handle, string) {
	t.Helper()
	name := `Local\AIOS-byte-integrity-` + nonce
	p, err := windows.UTF16PtrFromString(name)
	if err != nil {
		t.Fatal(err)
	}
	h, err := windows.CreateEvent(nil, 1, 0, p)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = windows.CloseHandle(h) })
	return h, name
}
func retain(t *testing.T, pid int) (windows.Handle, windows.Filetime) {
	t.Helper()
	h, err := windows.OpenProcess(windows.SYNCHRONIZE|windows.PROCESS_QUERY_LIMITED_INFORMATION, false, uint32(pid))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = windows.CloseHandle(h) })
	var created, exit, kernel, user windows.Filetime
	if err = windows.GetProcessTimes(h, &created, &exit, &kernel, &user); err != nil {
		t.Fatal(err)
	}
	return h, created
}
func checkRetained(t *testing.T, h windows.Handle, created windows.Filetime) {
	t.Helper()
	var after, exit, kernel, user windows.Filetime
	if err := windows.GetProcessTimes(h, &after, &exit, &kernel, &user); err != nil || after != created {
		t.Fatal("original creation identity changed", err)
	}
	state, err := windows.WaitForSingleObject(h, 0)
	if err != nil || state != windows.WAIT_OBJECT_0 {
		t.Fatal("original retained HANDLE not signaled", state, err)
	}
	t.Logf("originalHANDLE=%d creationFILETIME=%d retainedWait=WAIT_OBJECT_0", h, uint64(created.HighDateTime)<<32|uint64(created.LowDateTime))
}
func TestAcknowledgedStdoutAndStderrSurviveCancellation(t *testing.T) {
	spec, ackPath, nonce := fixtureSpec(t, "cancel")
	event, name := newEvent(t, nonce)
	spec.Env = append(spec.Env, "BYTE_READY_EVENT="+name)
	reader, writer := io.Pipe()
	defer writer.Close()
	source := &input{ReadCloser: reader}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	var out, errout capture
	run, err := process.StartOwned(ctx, spec, source, &out, &errout)
	if err != nil {
		t.Fatal(err)
	}
	defer run.Close()
	state, err := windows.WaitForSingleObject(event, 5000)
	if err != nil || state != windows.WAIT_OBJECT_0 {
		t.Fatal("writer ack event unavailable", state, err)
	}
	raw, err := os.ReadFile(ackPath)
	if err != nil {
		t.Fatal(err)
	}
	var ack acknowledgement
	if err = json.Unmarshal(raw, &ack); err != nil {
		t.Fatal(err)
	}
	if ack.Nonce != nonce || ack.StdoutBytes != payloadBytes || ack.StderrBytes != payloadBytes {
		t.Fatalf("invalid before-cancel source acknowledgement %s", raw)
	}
	h, created := retain(t, ack.PID)
	live, err := windows.WaitForSingleObject(h, 0)
	if err != nil || live != uint32(windows.WAIT_TIMEOUT) {
		t.Fatal("target not alive before cancellation", live, err)
	}
	cancel()
	proof, waitErr := run.Wait()
	if waitErr == nil {
		t.Fatal("cancellation status lost", proof)
	}
	checkJoined(t, proof, &out, &errout, source)
	checkBytes(t, ackPath, nonce, &out, &errout, false)
	checkRetained(t, h, created)
}
func TestPrewriteCancellationAtOriginal75ms(t *testing.T) {
	spec, ackPath, nonce := fixtureSpec(t, "prewrite")
	event, name := newEvent(t, nonce)
	spec.Env = append(spec.Env, "BYTE_READY_EVENT="+name)
	reader, writer := io.Pipe()
	defer writer.Close()
	source := &input{ReadCloser: reader}
	var out, errout capture
	ctx, cancel := context.WithTimeout(context.Background(), 75*time.Millisecond)
	defer cancel()
	deadline, _ := ctx.Deadline()
	run, err := process.StartOwned(ctx, spec, source, &out, &errout)
	if err != nil {
		t.Fatal("75ms startup precondition failed", err)
	}
	defer run.Close()
	state, err := windows.WaitForSingleObject(event, 0)
	if state == uint32(windows.WAIT_TIMEOUT) && err == nil {
		remaining := time.Until(deadline)
		if remaining > 0 {
			state, err = windows.WaitForSingleObject(event, uint32(remaining/time.Millisecond))
		}
	}
	if err != nil || state != windows.WAIT_OBJECT_0 {
		t.Fatal("prewrite entry not acknowledged before original deadline", state, err)
	}
	entered, err := os.ReadFile(filepath.Join(spec.Cwd, "entered"))
	if err != nil || string(entered) != nonce {
		t.Fatal("prewrite identity marker invalid", err)
	}
	// This fixture's original Process object remains owned by Execution. PID is
	// exported only as a witness while alive; no recovered PID receives signals.
	pidRaw, err := os.ReadFile(filepath.Join(spec.Cwd, "prewrite-pid"))
	if err != nil {
		t.Fatal(err)
	}
	var pid int
	if _, err = fmt.Sscan(string(pidRaw), &pid); err != nil {
		t.Fatal(err)
	}
	h, created := retain(t, pid)
	proof, waitErr := run.Wait()
	if waitErr == nil || ctx.Err() != context.DeadlineExceeded || proof.State != "timed-out-clean" {
		t.Fatalf("75ms cancellation failed %+v %v %v", proof, waitErr, ctx.Err())
	}
	checkJoined(t, proof, &out, &errout, source)
	checkRetained(t, h, created)
	if out.Len() != 0 || errout.Len() != 0 {
		t.Fatal("prewrite fixture emitted raw output")
	}
	if _, err = os.Stat(ackPath); !os.IsNotExist(err) {
		t.Fatal("source Write acknowledgement exists before Write", err)
	}
	t.Log("source reached before-write gate; unchanged 75ms deadline expired before any raw Write; empty output has no writer acknowledgement and joins original retained HANDLE")
}
