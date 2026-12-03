package harness_test

import (
	"bytes"
	"context"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/harness/journal"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/harness/transports"
	"github.com/rexleimo/aios/packages/aios-native/internal/process"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"
)

func fixtureSpec(t *testing.T, mode string) process.Spec {
	t.Helper()
	bin, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	stop := filepath.Join(dir, "owned-fixture-stop")
	t.Cleanup(func() {
		_ = os.WriteFile(stop, []byte("fixture teardown only; never native cleanup evidence"), 0600)
		time.Sleep(30 * time.Millisecond)
	})
	return process.Spec{Path: bin, Args: []string{"--team-fixture=" + mode}, Cwd: dir, Env: append(os.Environ(), "TEAM_STOP_FILE="+stop)}
}
func clean(t *testing.T, p process.Termination) {
	t.Helper()
	if !p.OwnedTreeGone || !p.ReadersJoined || !p.InputJoined || p.State == "unprovable" {
		t.Fatalf("unproved cleanup %+v", p)
	}
}

type observedOutput struct {
	buffer bytes.Buffer
	first  chan struct{}
	once   sync.Once
}

func (out *observedOutput) Write(data []byte) (int, error) {
	n, err := out.buffer.Write(data)
	if n > 0 {
		out.once.Do(func() { close(out.first) })
	}
	return n, err
}

func TestOwnedLifetime(t *testing.T) {
	for _, mode := range []string{"grandchild", "timeout-json", "output"} {
		t.Run(mode, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			stdout := observedOutput{first: make(chan struct{})}
			var stderr bytes.Buffer
			run, err := process.StartOwned(ctx, fixtureSpec(t, mode), nil, &stdout, &stderr)
			if err != nil {
				t.Fatal(err)
			}
			defer run.Close()
			if mode != "grandchild" {
				select {
				case <-stdout.first:
					cancel()
				case <-ctx.Done():
					t.Fatal("fixture produced no raw output before cancellation deadline")
				}
			}
			proof, _ := run.Wait()
			clean(t, proof)
			if stdout.buffer.Len() == 0 {
				t.Fatal("fixture produced no raw output")
			}
			if mode == "grandchild" && proof.ChildExit != 0 {
				t.Fatalf("root failed %+v", proof)
			}
		})
	}
	t.Run("spawn-failure", func(t *testing.T) {
		spec := fixtureSpec(t, "hold")
		spec.Path = filepath.Join(t.TempDir(), "missing.exe")
		run, err := process.StartOwned(context.Background(), spec, nil, &bytes.Buffer{}, &bytes.Buffer{})
		if run != nil {
			defer run.Close()
		}
		if err == nil {
			t.Fatal("missing executable accepted")
		}
	})
	t.Run("uncertain-replay", func(t *testing.T) {
		for _, p := range []journal.RunProof{{}, {Nonce: "old", CreationID: "reused", Owned: true}, {Nonce: "old", CreationID: "old", Owned: true, TreeGone: true, InputJoined: true}} {
			if journal.ReplayAllowed(p) {
				t.Fatal("uncertain run accepted")
			}
		}
	})
	t.Run("live-replacement-not-signalled", func(t *testing.T) {
		stop := filepath.Join(t.TempDir(), "stop")
		spec := fixtureSpec(t, "hold")
		spec.Env = append(spec.Env, "TEAM_STOP_FILE="+stop)
		run, err := process.StartOwned(context.Background(), spec, nil, &bytes.Buffer{}, &bytes.Buffer{})
		if err != nil {
			t.Fatal(err)
		}
		defer run.Close()
		done := make(chan process.Termination, 1)
		go func() { p, _ := run.Wait(); done <- p }()
		if journal.ReplayAllowed(journal.RunProof{Nonce: "old", CreationID: "former"}) {
			t.Fatal("old identity accepted")
		}
		select {
		case <-done:
			t.Fatal("replacement process stopped")
		case <-time.After(40 * time.Millisecond):
		}
		if err = os.WriteFile(stop, []byte("nonce-owned natural stop"), 0600); err != nil {
			t.Fatal(err)
		}
		select {
		case proof := <-done:
			clean(t, proof)
		case <-time.After(3 * time.Second):
			t.Fatal("sentinel failed to stop")
		}
	})
}
func TestPiPublicWireAndCloseWaiter(t *testing.T) {
	session := transports.NewPi(transports.PiOptions{ResponseTimeout: time.Second})
	if err := session.Start(context.Background(), fixtureSpec(t, "rpc")); err != nil {
		t.Fatal(err)
	}
	defer session.Close()
	for _, kind := range []string{"new_session", "steer", "follow_up", "abort", "get_messages", "get_session_stats", "get_last_assistant_text", "get_commands", "compact", "set_model"} {
		r, err := session.Send(context.Background(), transports.Record{"type": kind, "message": "Unicode\u2028\u2029"})
		if err != nil || r["success"] != true {
			t.Fatal(kind, r, err)
		}
	}
	flow, err := session.RunPromptFlow(context.Background(), "synthetic", nil, time.Second)
	if err != nil || flow.Text != "Unicode\u2028\u2029" {
		t.Fatal(flow, err)
	}
	waiting := make(chan error, 2)
	go func() { _, e := session.GetState(context.Background()); waiting <- e }()
	go func() { waiting <- session.WaitSettled(context.Background(), time.Hour) }()
	time.Sleep(10 * time.Millisecond)
	if err = session.Close(); err != nil {
		t.Fatal(err)
	}
	for n := 0; n < 2; n++ {
		select {
		case e := <-waiting:
			if e == nil {
				t.Fatal("closed waiter resolved successfully")
			}
		case <-time.After(time.Second):
			t.Fatal("pending RPC waiter leaked")
		}
	}
	clean(t, session.Termination())
}
func TestPiFramer(t *testing.T) {
	var got []transports.Record
	parseErrors := 0
	framer := &transports.Framer{Record: func(r transports.Record) { got = append(got, r) }, ParseError: func([]byte, error) { parseErrors++ }}
	parts := [][]byte{[]byte("{\"text\":\"a"), []byte("\u2028\u2029b\"}\r\ninvalid\n{\"tail\":true}")}
	for _, p := range parts {
		_, err := framer.Write(p)
		if err != nil {
			t.Fatal(err)
		}
	}
	framer.Flush()
	if len(got) != 2 || parseErrors != 1 {
		t.Fatal(got, parseErrors)
	}
}
