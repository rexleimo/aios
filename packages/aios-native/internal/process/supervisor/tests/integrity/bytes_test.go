package integrity_test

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

	"github.com/rexleimo/aios/packages/aios-native/internal/process"
)

const payloadBytes = 5 * 1024 * 1024

type acknowledgement struct {
	Nonce        string `json:"nonce"`
	PID          int    `json:"pid"`
	StdoutBytes  int    `json:"stdoutBytes"`
	StderrBytes  int    `json:"stderrBytes"`
	StdoutSHA256 string `json:"stdoutSHA256"`
	StderrSHA256 string `json:"stderrSHA256"`
	InputEOF     bool   `json:"inputEOF"`
}

func payload(seed byte) []byte {
	raw := make([]byte, payloadBytes)
	for i := range raw {
		raw[i] = byte(i*31) ^ seed
	}
	return raw
}
func digest(raw []byte) string { return fmt.Sprintf("%x", sha256.Sum256(raw)) }
func TestMain(m *testing.M) {
	if process.Worker() {
		return
	}
	if len(os.Args) > 1 && os.Args[1] == "--byte-integrity-fixture" {
		fixture()
		return
	}
	os.Exit(m.Run())
}
func fixture() {
	mode := os.Getenv("BYTE_MODE")
	if mode == "prewrite" {
		if err := os.WriteFile(filepath.Join(filepath.Dir(os.Getenv("BYTE_ENTERED")), "prewrite-pid"), []byte(fmt.Sprint(os.Getpid())), 0600); err != nil {
			os.Exit(29)
		}
		if err := os.WriteFile(os.Getenv("BYTE_ENTERED"), []byte(os.Getenv("BYTE_NONCE")), 0600); err != nil {
			os.Exit(30)
		}
		if err := signalReady(); err != nil {
			os.Exit(31)
		}
		// Host deliberately leaves input open. No raw output Write is attempted.
		_, _ = io.Copy(io.Discard, os.Stdin)
		return
	}
	out, errout := payload(0x17), payload(0xb3)
	eof := false
	if mode == "natural" {
		input, err := io.ReadAll(os.Stdin)
		if err != nil || !bytes.Equal(input, out) {
			os.Exit(32)
		}
		eof = true
	}
	n, err := os.Stdout.Write(out)
	if err != nil || n != len(out) {
		os.Exit(33)
	}
	m, err := os.Stderr.Write(errout)
	if err != nil || m != len(errout) {
		os.Exit(34)
	}
	ack := acknowledgement{Nonce: os.Getenv("BYTE_NONCE"), PID: os.Getpid(), StdoutBytes: n, StderrBytes: m, StdoutSHA256: digest(out), StderrSHA256: digest(errout), InputEOF: eof}
	raw, err := json.Marshal(ack)
	if err != nil {
		os.Exit(35)
	}
	file, err := os.OpenFile(os.Getenv("BYTE_ACK"), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		os.Exit(36)
	}
	_, writeErr := file.Write(raw)
	closeErr := file.Close()
	if writeErr != nil || closeErr != nil {
		os.Exit(37)
	}
	if mode == "cancel" {
		if err := signalReady(); err != nil {
			os.Exit(38)
		}
		_, _ = io.Copy(io.Discard, os.Stdin)
	}
}

type capture struct {
	mu sync.Mutex
	bytes.Buffer
	active atomic.Int32
}

func (c *capture) Write(raw []byte) (int, error) {
	c.active.Add(1)
	defer c.active.Add(-1)
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.Buffer.Write(raw)
}

type input struct {
	io.ReadCloser
	active atomic.Int32
	closed atomic.Bool
}

func (r *input) Read(raw []byte) (int, error) {
	r.active.Add(1)
	defer r.active.Add(-1)
	return r.ReadCloser.Read(raw)
}
func (r *input) Close() error { r.closed.Store(true); return r.ReadCloser.Close() }
func fixtureSpec(t *testing.T, mode string) (process.Spec, string, string) {
	t.Helper()
	dir := t.TempDir()
	nonce := fmt.Sprintf("%s-%d", filepath.Base(dir), os.Getpid())
	ack := filepath.Join(dir, "writer-ack.json")
	return process.Spec{Path: os.Args[0], Args: []string{"--byte-integrity-fixture"}, Cwd: dir, Env: append(os.Environ(), "BYTE_MODE="+mode, "BYTE_NONCE="+nonce, "BYTE_ACK="+ack, "BYTE_ENTERED="+filepath.Join(dir, "entered"))}, ack, nonce
}
func checkJoined(t *testing.T, proof process.Termination, out, errout *capture, in *input) {
	t.Helper()
	if proof.CleanupError != nil || proof.State == "unprovable" || !proof.OwnedTreeGone || !proof.ReadersJoined || !proof.InputJoined {
		t.Fatalf("unproved lifecycle %+v", proof)
	}
	if out.active.Load() != 0 || errout.active.Load() != 0 || (in != nil && (in.active.Load() != 0 || !in.closed.Load())) {
		t.Fatal("input/output still active after terminal proof")
	}
}
func checkBytes(t *testing.T, ackPath, nonce string, out, errout *capture, eof bool) acknowledgement {
	t.Helper()
	raw, err := os.ReadFile(ackPath)
	if err != nil {
		t.Fatal("successful writer acknowledgement unavailable", err)
	}
	var ack acknowledgement
	if err = json.Unmarshal(raw, &ack); err != nil {
		t.Fatal(err)
	}
	if ack.Nonce != nonce || ack.PID <= 0 || ack.StdoutBytes != payloadBytes || ack.StderrBytes != payloadBytes || ack.InputEOF != eof {
		t.Fatalf("writer acknowledgement invalid %+v", ack)
	}
	for _, row := range []struct {
		name      string
		got, want []byte
		ack       string
	}{{"stdout", out.Bytes(), payload(0x17), ack.StdoutSHA256}, {"stderr", errout.Bytes(), payload(0xb3), ack.StderrSHA256}} {
		if !bytes.Equal(row.got, row.want) || digest(row.got) != row.ack {
			t.Fatalf("%s byte integrity failed: got=%d want=%d ack=%s hash=%s", row.name, len(row.got), len(row.want), row.ack, digest(row.got))
		}
	}
	t.Logf("writerAck=%s stdoutSHA256=%s stderrSHA256=%s rawBytesEach=%d inputEOF=%v", raw, ack.StdoutSHA256, ack.StderrSHA256, payloadBytes, ack.InputEOF)
	return ack
}
func TestNaturalEOFAndExactBackpressureBytes(t *testing.T) {
	for _, streaming := range []bool{false, true} {
		t.Run(fmt.Sprint(streaming), func(t *testing.T) {
			spec, ack, nonce := fixtureSpec(t, "natural")
			var source *input
			if streaming {
				source = &input{ReadCloser: io.NopCloser(bytes.NewReader(payload(0x17)))}
			} else {
				spec.Input = payload(0x17)
			}
			var out, errout capture
			var reader io.ReadCloser
			if source != nil {
				reader = source
			}
			run, err := process.StartOwned(context.Background(), spec, reader, &out, &errout)
			if err != nil {
				t.Fatal(err)
			}
			defer run.Close()
			proof, waitErr := run.Wait()
			if waitErr != nil || proof.ChildExit != 0 {
				t.Fatalf("natural EOF lost: %+v %v", proof, waitErr)
			}
			checkJoined(t, proof, &out, &errout, source)
			checkBytes(t, ack, nonce, &out, &errout, true)
			repeated, repeatedErr := run.Wait()
			repeatedValue := repeated
			repeatedValue.JobProof = proof.JobProof
			if repeatedValue != proof || !reflect.DeepEqual(repeated.JobProof, proof.JobProof) || repeatedErr != waitErr {
				t.Fatal("repeat Wait changed terminal result")
			}
		})
	}
}
