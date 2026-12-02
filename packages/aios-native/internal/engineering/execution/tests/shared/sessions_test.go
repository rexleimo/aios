package shared_test

import (
	"bufio"
	"context"
	"encoding/json"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/execution/clients"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/execution/turn"
	"github.com/rexleimo/aios/packages/aios-native/internal/process"
	"io"
	"os"
	"strings"
	"testing"
	"time"
)

func TestMain(m *testing.M) {
	if process.Worker() {
		return
	}
	if os.Getenv("EXEC_DUPLEX_FIXTURE") == "1" {
		switch os.Getenv("EXEC_DUPLEX_MODE") {
		case "immediate":
			return
		case "pressure":
			_, _ = io.WriteString(os.Stdout, "READY\n")
			time.Sleep(30 * time.Second)
			return
		default:
			scanner := bufio.NewScanner(os.Stdin)
			for scanner.Scan() {
				raw, _ := json.Marshal(map[string]string{"line": scanner.Text()})
				_, _ = os.Stdout.Write(append(raw, '\n'))
			}
			return
		}
	}
	os.Exit(m.Run())
}
func openDuplex(t *testing.T, ctx context.Context, mode string) *clients.Session {
	t.Helper()
	binary := os.Getenv("EXECUTION_DUPLEX_FIXTURE_BINARY")
	env := append(os.Environ(), "EXEC_DUPLEX_MODE="+mode)
	if binary == "" {
		exe, err := os.Executable()
		if err != nil {
			t.Fatal(err)
		}
		binary = exe
		env = append(env, "EXEC_DUPLEX_FIXTURE=1")
	}
	s, e := (clients.NativeProcess{}).OpenSession(ctx, clients.Invocation{Command: binary, Args: []string{"--mode", "rpc"}, Caller: turn.LaunchContext{CWD: t.TempDir(), Env: env}})
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() {
		e := s.Cleanup()
		raw, _ := json.Marshal(s.Status())
		t.Logf("SESSION_FINAL status=%s cleanupError=%v", raw, e)
	})
	return s
}
func requireSessionJoined(t *testing.T, s *clients.Session) {
	t.Helper()
	p, e := s.Wait()
	if !p.OwnedTreeGone || !p.ReadersJoined || !p.InputJoined || p.State == "unprovable" {
		t.Fatalf("original process barrier missing:%+v %v", p, e)
	}
	st := s.Status()
	if !st.LocalIOJoined || !st.Closed {
		t.Fatalf("caller IO not joined:%+v", st)
	}
}
func TestEXEC_A10_A15_DuplexOrderedFramesEOFAndOriginalJoin(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	s := openDuplex(t, ctx, "")
	reader := bufio.NewReader(s)
	for _, word := range []string{"first", "second"} {
		if _, e := io.WriteString(s, word+"\n"); e != nil {
			t.Fatal(e)
		}
		line, e := reader.ReadString(10)
		if e != nil {
			t.Fatal(e)
		}
		var row map[string]string
		if e = json.Unmarshal([]byte(line), &row); e != nil || row["line"] != word {
			t.Fatalf("frame=%q error=%v", line, e)
		}
	}
	if e := s.CloseInput(); e != nil {
		t.Fatal(e)
	}
	rest, e := io.ReadAll(reader)
	if e != nil || len(rest) != 0 {
		t.Fatalf("EOF lost:%q %v", rest, e)
	}
	if e = s.Close(); e != nil {
		t.Fatal(e)
	}
	requireSessionJoined(t, s)
	if !s.Status().CallerEOF {
		t.Fatal("normal caller EOF missing")
	}
	raw, e := os.ReadFile(s.Status().Directory + "/capture.json")
	if e != nil {
		t.Fatal(e)
	}
	t.Logf("DURABLE_ORIGINAL_CAPTURE %s", raw)
}
func TestEXEC_A15_DuplexCancellationJoinsBlockedWriterAndReader(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	s := openDuplex(t, ctx, "pressure")
	reader := bufio.NewReader(s)
	line, e := reader.ReadString(10)
	if e != nil || line != "READY\n" {
		t.Fatalf("actual ready missing:%q %v", line, e)
	}
	done := make(chan error, 1)
	go func() { _, e := io.WriteString(s, strings.Repeat("x", 1024*1024)); done <- e }()
	cancel()
	closeErr := s.Close()
	if closeErr == nil {
		t.Fatal("cancelled work became successful")
	}
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("original writer did not join")
	}
	requireSessionJoined(t, s)
}
func TestEXEC_A15_DuplexUnexpectedPeerExitReleasesInputAndEOF(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 2500*time.Millisecond)
	defer cancel()
	s := openDuplex(t, ctx, "immediate")
	raw, e := io.ReadAll(s)
	p, waitErr := s.Wait()
	if e != nil || waitErr != nil || ctx.Err() != nil || len(raw) != 0 || p.ChildExit != 0 {
		t.Fatalf("natural peer exit did not settle:%+v read=%v wait=%v context=%v", p, e, waitErr, ctx.Err())
	}
	if e = s.Close(); e != nil {
		t.Fatal(e)
	}
	requireSessionJoined(t, s)
}
