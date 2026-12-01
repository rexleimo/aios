package cleanup_test

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/rexleimo/aios/packages/aios-native/internal/process"
)

const debugRawSize = 5 * 1024 * 1024

type debugWriteAck struct {
	Nonce        string `json:"nonce"`
	PID          int    `json:"pid"`
	StdoutBytes  int    `json:"stdoutBytes"`
	StderrBytes  int    `json:"stderrBytes"`
	StdoutSHA256 string `json:"stdoutSHA256"`
	StderrSHA256 string `json:"stderrSHA256"`
	InputEOF     bool   `json:"inputEOF"`
}

func debugRaw(seed byte) []byte {
	b := make([]byte, debugRawSize)
	for i := range b {
		b[i] = byte(i*31) ^ seed
	}
	return b
}
func debugDigest(b []byte) string { return fmt.Sprintf("%x", sha256.Sum256(b)) }

// This inert writer acknowledges successful raw Writes, not readiness to write.
// It never performs Debug business or selects another backend.
func TestDebugAcknowledgedIOFixture(t *testing.T) {
	nonce := os.Getenv("DEBUG_RAW_NONCE")
	if nonce == "" {
		return
	}
	out, errout := debugRaw(0x17), debugRaw(0xb3)
	eof := false
	if os.Getenv("DEBUG_RAW_MODE") == "natural" {
		input, err := io.ReadAll(os.Stdin)
		if err != nil || !bytes.Equal(input, out) {
			os.Exit(31)
		}
		eof = true
	}
	n, err := os.Stdout.Write(out)
	if err != nil || n != len(out) {
		os.Exit(32)
	}
	m, err := os.Stderr.Write(errout)
	if err != nil || m != len(errout) {
		os.Exit(33)
	}
	ack := debugWriteAck{nonce, os.Getpid(), n, m, debugDigest(out), debugDigest(errout), eof}
	raw, err := json.Marshal(ack)
	if err != nil {
		os.Exit(34)
	}
	if err = os.WriteFile(os.Getenv("DEBUG_RAW_ACK"), raw, 0600); err != nil {
		os.Exit(35)
	}
	if !eof {
		_, _ = io.Copy(io.Discard, os.Stdin)
	}
	os.Exit(0)
}

type debugRawCapture struct {
	mu     sync.Mutex
	raw    bytes.Buffer
	active atomic.Int32
}

func (c *debugRawCapture) Write(b []byte) (int, error) {
	c.active.Add(1)
	defer c.active.Add(-1)
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.raw.Write(b)
}
func (c *debugRawCapture) snapshot() []byte {
	c.mu.Lock()
	defer c.mu.Unlock()
	return append([]byte(nil), c.raw.Bytes()...)
}

type debugInput struct {
	io.ReadCloser
	active atomic.Int32
	closed atomic.Bool
}

func (r *debugInput) Read(b []byte) (int, error) {
	r.active.Add(1)
	defer r.active.Add(-1)
	return r.ReadCloser.Read(b)
}
func (r *debugInput) Close() error { r.closed.Store(true); return r.ReadCloser.Close() }

func TestDebugAcknowledgedOwnedIO(t *testing.T) {
	for _, mode := range []string{"natural", "cancel-after-write-ack"} {
		t.Run(mode, func(t *testing.T) {
			root := t.TempDir()
			nonce := fmt.Sprintf("debug-raw-%d-%d", os.Getpid(), time.Now().UnixNano())
			ackPath := filepath.Join(root, "write-ack.json")
			env := append(os.Environ(), "DEBUG_RAW_NONCE="+nonce, "DEBUG_RAW_ACK="+ackPath, "DEBUG_RAW_MODE="+mode)
			spec := process.Spec{Path: os.Args[0], Args: []string{"-test.run=^TestDebugAcknowledgedIOFixture$"}, Cwd: root, Env: env}
			var input *debugInput
			var reader io.ReadCloser
			if mode == "natural" {
				spec.Input = debugRaw(0x17)
			} else {
				pipe, writer := io.Pipe()
				defer writer.Close()
				input = &debugInput{ReadCloser: pipe}
				reader = input
			}
			out, errout := &debugRawCapture{}, &debugRawCapture{}
			run, err := process.StartOwned(context.Background(), spec, reader, out, errout)
			if err != nil {
				t.Fatal(err)
			}
			defer run.Close()
			var ack debugWriteAck
			deadline := time.Now().Add(5 * time.Second)
			for {
				raw, err := os.ReadFile(ackPath)
				if err == nil && json.Unmarshal(raw, &ack) == nil {
					break
				}
				if time.Now().After(deadline) {
					t.Fatal("source successful-write acknowledgement absent")
				}
				time.Sleep(time.Millisecond)
			}
			if ack.Nonce != nonce || ack.PID <= 0 || ack.StdoutBytes != debugRawSize || ack.StderrBytes != debugRawSize || ack.StdoutSHA256 != debugDigest(debugRaw(0x17)) || ack.StderrSHA256 != debugDigest(debugRaw(0xb3)) {
				t.Fatal("source acknowledgement mismatch", ack)
			}
			var ended process.Termination
			if mode == "natural" {
				ended, err = run.Wait()
				if err != nil || ended.State != "exited-clean" || !ack.InputEOF {
					t.Fatal(ended, err, ack)
				}
			} else {
				ended, err = run.Cancel("debug-successful-write-ack")
				if ended.State != "cancelled-clean" || ack.InputEOF {
					t.Fatal(ended, err, ack)
				}
			}
			if !ended.ReadersJoined || !ended.InputJoined || !ended.OwnedTreeGone || ended.CleanupError != nil {
				t.Fatal("actual owned lifetime not joined", ended, err)
			}
			rawOut, rawErr := out.snapshot(), errout.snapshot()
			if len(rawOut) != debugRawSize || len(rawErr) != debugRawSize || debugDigest(rawOut) != ack.StdoutSHA256 || debugDigest(rawErr) != ack.StderrSHA256 {
				t.Fatal("acknowledged raw bytes lost", len(rawOut), len(rawErr), ack)
			}
			if out.active.Load() != 0 || errout.active.Load() != 0 {
				t.Fatal("output writer still active after Wait")
			}
			if input != nil && (!input.closed.Load() || input.active.Load() != 0) {
				t.Fatal("streaming input was not closed/joined")
			}
			repeated, repeatedErr := run.Wait()
			repeatedValue := repeated
			repeatedValue.JobProof = ended.JobProof
			if repeatedValue != ended || !reflect.DeepEqual(repeated.JobProof, ended.JobProof) || (repeatedErr == nil) != (err == nil) {
				t.Fatal("repeat Wait changed settled result", repeated, repeatedErr, ended, err)
			}
			if !bytes.Equal(rawOut, out.snapshot()) || !bytes.Equal(rawErr, errout.snapshot()) {
				t.Fatal("late bytes after repeat Wait")
			}
			t.Logf("mode=%s sourceAck=%s retainedOwnedResult=%+v stdoutBytes=%d stderrBytes=%d stdoutSHA256=%s stderrSHA256=%s activeWriters=0 inputJoined=%t repeatWaitStable=true", mode, string(mustDebugJSON(ack)), ended, len(rawOut), len(rawErr), debugDigest(rawOut), debugDigest(rawErr), ended.InputJoined)
		})
	}
}
func mustDebugJSON(v any) []byte {
	b, err := json.Marshal(v)
	if err != nil {
		panic(err)
	}
	return b
}
