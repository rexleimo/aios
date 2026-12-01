package proxy

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/rexleimo/aios/packages/aios-native/internal/process"
)

func TestMain(m *testing.M) {
	if process.Worker() {
		return
	}
	if len(os.Args) > 2 && os.Args[1] == "--proxy-fixture" {
		fixture(os.Args[2])
		os.Exit(0)
	}
	os.Exit(m.Run())
}

func fixture(mode string) {
	switch mode {
	case "exit":
		fmt.Fprint(os.Stderr, "upstream diagnostic\x00\n")
		os.Exit(23)
	case "wait":
		time.Sleep(time.Minute)
		return
	case "pending-exit":
		_, _ = bufio.NewReader(os.Stdin).ReadBytes('\n')
		os.Exit(23)
	case "relay-tree":
		_ = Run(context.Background(), Config{Spec: fixtureSpec("tree", os.Args[3]), Input: os.Stdin, Output: os.Stdout, Error: os.Stderr})
		return
	case "stdout-eof":
		_ = os.Stdout.Close()
		time.Sleep(time.Minute)
		return
	case "stdin-eof":
		_ = os.Stdin.Close()
		fmt.Fprintln(os.Stdout, `{"jsonrpc":"2.0","method":"ready"}`)
		time.Sleep(time.Minute)
		return
	case "tree":
		child := exec.Command(os.Args[0], "--proxy-fixture", "pulse", os.Args[3])
		child.Stdout, child.Stderr = os.Stdout, os.Stderr
		if child.Start() != nil {
			os.Exit(4)
		}
		_ = child.Wait()
		return
	case "pulse":
		for i := 0; ; i++ {
			_ = os.WriteFile(os.Args[3], []byte(strconv.Itoa(i)), 0600)
			time.Sleep(10 * time.Millisecond)
		}
	case "server":
		fmt.Fprintln(os.Stdout, `{"jsonrpc":"2.0","method":"notifications/progress","params":{"x":1}}`)
		fmt.Fprintln(os.Stdout, `{"jsonrpc":"2.0","id":55,"method":"sampling/createMessage","params":{}}`)
		fmt.Fprintln(os.Stdout, `{"jsonrpc":"2.0","id":999,"result":{"unmatched":true}}`)
	case "invalid":
		fmt.Fprintln(os.Stdout, "{invalid upstream")
	case "stderr":
		_, _ = io.WriteString(os.Stderr, strings.Repeat("diagnostic\x00\xff\n", 400000))
	case "partial":
		for _, part := range [][]byte{[]byte(" \r\n"), []byte(`{"id":1,"result":"`), {0xe2}, {0x82}, {0xac}, []byte(`\ud800"}`)} {
			_, _ = os.Stdout.Write(part)
			time.Sleep(time.Millisecond)
		}
		return
	}
	var delayed []byte
	reader := bufio.NewReader(os.Stdin)
	for {
		line, err := reader.ReadBytes('\n')
		if len(bytes.TrimSpace(line)) != 0 {
			var msg map[string]json.RawMessage
			if json.Unmarshal(line, &msg) != nil {
				os.Exit(5)
			}
			method := string(msg["method"])
			if mode == "raw" {
				_, _ = os.Stdout.Write(line)
			} else if method == `"hold"` {
				delayed = msg["id"]
				if mode == "server-collision" {
					fmt.Fprintf(os.Stdout, "{\"id\":%s,\"method\":\"sampling/createMessage\",\"params\":{}}\n", delayed)
				}
			} else if method == `"notifications/cancelled"` {
				if string(delayed) == "1e0" {
					delayed = []byte("1")
				}
				fmt.Fprintf(os.Stdout, "{\"id\":%s,\"result\":\"cancelled\"}\n", delayed)
				delayed = nil
			} else if method == `"inspect"` {
				cwd, _ := os.Getwd()
				result, _ := json.Marshal(map[string]any{"args": os.Args[3:], "cwd": cwd, "env": os.Getenv("AIOS_PROXY_VALUE")})
				fmt.Fprintf(os.Stdout, "{\"id\":%s,\"result\":%s}\n", msg["id"], result)
			} else if _, request := msg["method"]; request && msg["id"] != nil {
				if msg["params"] == nil {
					msg["params"] = []byte("null")
				}
				fmt.Fprintf(os.Stdout, "{\"id\":%s,\"result\":%s}\n", msg["id"], msg["params"])
			} else if mode == "server" {
				fmt.Fprintf(os.Stdout, "{\"method\":\"accepted\",\"params\":%s}\n", bytes.TrimSpace(line))
			} else if mode == "server-collision" {
				fmt.Fprintf(os.Stdout, "{\"id\":%s,\"result\":\"completed\"}\n", delayed)
			}
		}
		if err != nil {
			return
		}
	}
}

func fixtureSpec(mode string, args ...string) process.Spec {
	return process.Spec{Path: os.Args[0], Args: append([]string{"--proxy-fixture", mode}, args...)}
}

type session struct {
	input  *io.PipeWriter
	output *bufio.Reader
	done   chan error
	cancel context.CancelFunc
	stderr *lockedBuffer
}

type lockedBuffer struct {
	lineWriter
	buf bytes.Buffer
}

func newSession(t *testing.T, cfg Config) *session {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	inR, inW := io.Pipe()
	outR, outW := io.Pipe()
	errout := &lockedBuffer{}
	errout.lineWriter.writer = &errout.buf
	cfg.Input, cfg.Output, cfg.Error = inR, outW, errout
	s := &session{inW, bufio.NewReader(outR), make(chan error, 1), cancel, errout}
	go func() {
		err := Run(ctx, cfg)
		_ = outW.Close()
		s.done <- err
		close(s.done)
	}()
	t.Cleanup(func() {
		cancel()
		_ = inW.Close()
		_ = outR.Close()
		select {
		case <-s.done:
		case <-time.After(3 * time.Second):
			t.Error("relay cleanup left owned work running")
		}
	})
	return s
}

func (s *session) send(t *testing.T, text string) {
	t.Helper()
	if _, err := io.WriteString(s.input, text); err != nil {
		t.Fatal(err)
	}
}

func (s *session) receive(t *testing.T) []byte {
	t.Helper()
	line, err := s.output.ReadBytes('\n')
	if err != nil {
		t.Fatalf("read relay response: %v (%s)", err, line)
	}
	if !json.Valid(line) {
		t.Fatalf("non-JSON protocol output: %q", line)
	}
	return bytes.TrimSpace(line)
}

func (s *session) finish(t *testing.T) error {
	t.Helper()
	_ = s.input.Close()
	select {
	case err := <-s.done:
		return err
	case <-time.After(3 * time.Second):
		t.Fatal("relay did not stop")
		return nil
	}
}

func resultText(t *testing.T, line []byte) string {
	t.Helper()
	var message map[string]json.RawMessage
	if err := json.Unmarshal(line, &message); err != nil {
		t.Fatal(err)
	}
	return strings.TrimSpace(string(message["result"]))
}
