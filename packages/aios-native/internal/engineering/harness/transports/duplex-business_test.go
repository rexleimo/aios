package transports

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/execution/clients"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/execution/turn"
)

func piBusinessFixture() {
	scan := bufio.NewScanner(os.Stdin)
	for scan.Scan() {
		var request Record
		if json.Unmarshal(scan.Bytes(), &request) != nil {
			os.Exit(3)
		}
		if request["type"] == "extension_ui_response" {
			json.NewEncoder(os.Stdout).Encode(Record{"type": "ui_observed", "reply": request})
			continue
		}
		if request["type"] == "get_state" {
			continue
		}
		if request["type"] == "exit" {
			return
		}
		response := Record{"type": "response", "id": request["id"], "success": true, "echo": request, "data": Record{"text": "Unicode\u2028\u2029"}}
		if request["message"] == "reject" {
			response["success"] = false
			response["error"] = "streaming"
		}
		if request["type"] == "unmatched" {
			json.NewEncoder(os.Stdout).Encode(Record{"type": "response", "id": "unknown", "success": false})
		}
		if request["type"] == "malformed" {
			fmt.Print("not-json\n")
		}
		raw, _ := json.Marshal(response)
		os.Stdout.Write(raw[:len(raw)/2])
		time.Sleep(time.Millisecond)
		os.Stdout.Write(raw[len(raw)/2:])
		fmt.Print("\r\n")
		if request["type"] == "prompt" && request["message"] != "reject" {
			time.Sleep(10 * time.Millisecond)
			fmt.Print("{\"type\":\"agent_settled\"}\n")
		}
		if request["type"] == "emit_ui" {
			fmt.Print("{\"type\":\"extension_ui_request\",\"id\":\"notify\",\"method\":\"notify\"}\n")
			fmt.Print("{\"type\":\"extension_ui_request\",\"id\":\"confirm\",\"method\":\"confirm\"}\n")
		}
	}
}

func businessSession(t *testing.T, options PiOptions) (*PiSession, <-chan Record) {
	t.Helper()
	observationRoot := os.Getenv("TEAM_COHORT05_OBSERVATIONS")
	if observationRoot == "" {
		observationRoot = t.TempDir()
	}
	if err := os.MkdirAll(observationRoot, 0700); err != nil {
		t.Fatal(err)
	}
	events := make(chan Record, 32)
	options.Event = func(r Record) { events <- r }
	s := NewPi(options)
	bin, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	if err = s.StartInvocation(context.Background(), clients.Invocation{Command: bin, Caller: turn.LaunchContext{CWD: t.TempDir(), Env: append(os.Environ(), "TEAM_PI_BUSINESS_FIXTURE=1")}}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		closeErr := s.Close()
		if closeErr != nil {
			t.Error(closeErr)
		}
		status := s.TransportStatus()
		if !status.LocalIOJoined || !status.Closed || !status.Process.OwnedTreeGone || !status.Process.ReadersJoined || !status.Process.InputJoined {
			t.Error(status)
		}
		archive := filepath.Join(observationRoot, strings.ReplaceAll(t.Name(), "/", "-"))
		if err = os.Mkdir(archive, 0700); err != nil {
			t.Error(err)
			return
		}
		for _, name := range []string{"owner.json", "capture.json", "stdout", "stderr"} {
			raw, e := os.ReadFile(filepath.Join(status.Directory, name))
			if e != nil {
				t.Error(e)
				continue
			}
			if e = os.WriteFile(filepath.Join(archive, name), raw, 0600); e != nil {
				t.Error(e)
			}
		}
		proof, waitErr := s.Wait()
		raw, _ := json.Marshal(map[string]any{"status": status, "proof": proof, "waitError": fmt.Sprint(waitErr), "originalCloseError": fmt.Sprint(s.TransportCloseError())})
		if err = os.WriteFile(filepath.Join(archive, "pi-status.json"), raw, 0600); err != nil {
			t.Error(err)
		}
		cleanupErr := s.Cleanup()
		if status.WorkError == "<nil>" && cleanupErr != nil {
			t.Error(cleanupErr)
		}
		if _, err = os.Stat(status.Directory); !os.IsNotExist(err) {
			t.Error("capture cleanup failed", err)
		}
	})
	return s, events
}

func nextEvent(t *testing.T, events <-chan Record, kind string) Record {
	t.Helper()
	deadline := time.NewTimer(time.Second)
	defer deadline.Stop()
	for {
		select {
		case r := <-events:
			if r["type"] == kind {
				return r
			}
		case <-deadline.C:
			t.Fatal("missing event", kind)
			return nil
		}
	}
}

func TestPiRealDuplexBusinessMethodsAndEOF(t *testing.T) {
	s, _ := businessSession(t, PiOptions{})
	ctx := context.Background()
	for _, request := range []Record{{"type": "new_session"}, {"type": "steer", "message": "a"}, {"type": "follow_up", "message": "b"}, {"type": "abort"}, {"type": "get_messages"}, {"type": "get_session_stats"}, {"type": "get_commands"}, {"type": "compact", "customInstructions": "keep"}, {"type": "set_model", "provider": "fixture", "modelId": "finite"}, {"type": "unmatched", "id": 42}} {
		r, err := s.Send(ctx, request)
		if err != nil {
			t.Fatal(err)
		}
		actual := r["echo"].(map[string]any)
		for key, value := range request {
			if fmt.Sprint(actual[key]) != fmt.Sprint(value) {
				t.Fatal(request, r)
			}
		}
	}
	flow, err := s.RunPromptFlow(ctx, "hello", Record{"images": []any{}, "streamingBehavior": "steer"}, time.Second)
	if err != nil || flow.Text != "Unicode\u2028\u2029" {
		t.Fatal(flow, err)
	}
	if _, err = s.RunPromptFlow(ctx, "reject", nil, time.Second); err == nil || !strings.Contains(err.Error(), "prompt rejected: streaming") {
		t.Fatal(err)
	}
	if err = s.CloseInput(); err != nil {
		t.Fatal(err)
	}
	proof, err := s.Wait()
	if err != nil || proof.ChildExit != 0 {
		t.Fatal(proof, err)
	}
	if !s.TransportStatus().CallerEOF {
		t.Fatal("actual stdout EOF not observed")
	}
}

func TestPiRealDuplexUIAndTimeouts(t *testing.T) {
	for _, approved := range []bool{false, true} {
		t.Run(fmt.Sprint(approved), func(t *testing.T) {
			options := PiOptions{ResponseTimeout: 250 * time.Millisecond}
			if approved {
				options.Approver = func(context.Context, Record) (Record, error) { return Record{"confirmed": true}, nil }
			}
			s, events := businessSession(t, options)
			if _, err := s.Send(context.Background(), Record{"type": "emit_ui"}); err != nil {
				t.Fatal(err)
			}
			actual := nextEvent(t, events, "ui_observed")["reply"]
			want := Record{"type": "extension_ui_response", "id": "confirm", "cancelled": true}
			if approved {
				delete(want, "cancelled")
				want["confirmed"] = true
			}
			if !reflect.DeepEqual(actual, want) {
				t.Fatal(actual, want)
			}
			if _, err := s.GetState(context.Background()); err == nil || !strings.Contains(err.Error(), "response timeout") {
				t.Fatal(err)
			}
			if err := s.WaitSettled(context.Background(), 10*time.Millisecond); err == nil || !strings.Contains(err.Error(), "settled timeout") {
				t.Fatal(err)
			}
		})
	}
}

func TestPiRealDuplexCloseJoinsApprovalAndPendingWork(t *testing.T) {
	entered, exited := make(chan struct{}), make(chan struct{})
	s, _ := businessSession(t, PiOptions{Approver: func(ctx context.Context, _ Record) (Record, error) {
		close(entered)
		<-ctx.Done()
		close(exited)
		return nil, ctx.Err()
	}})
	if _, err := s.Send(context.Background(), Record{"type": "emit_ui"}); err != nil {
		t.Fatal(err)
	}
	select {
	case <-entered:
	case <-time.After(time.Second):
		t.Fatal("approval not entered")
	}
	pending := make(chan error, 2)
	go func() { _, err := s.GetState(context.Background()); pending <- err }()
	go func() { pending <- s.WaitSettled(context.Background(), time.Hour) }()
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	select {
	case <-exited:
	default:
		t.Fatal("approval callback not joined")
	}
	for i := 0; i < 2; i++ {
		select {
		case err := <-pending:
			if err == nil {
				t.Fatal("pending work succeeded after close")
			}
		case <-time.After(time.Second):
			t.Fatal("pending work not joined")
		}
	}
	if s.TransportCloseError() == nil {
		t.Fatal("original process work error was discarded")
	}
}
