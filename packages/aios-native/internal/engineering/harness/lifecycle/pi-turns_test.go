package lifecycle

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/execution"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/execution/clients"
	team "github.com/rexleimo/aios/packages/aios-native/internal/engineering/team/bindings"
	"github.com/rexleimo/aios/packages/aios-native/internal/process"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

func TestMain(m *testing.M) {
	if process.Worker() {
		return
	}
	if os.Getenv("PI_TURN_FINITE_FIXTURE") == "1" {
		file, err := os.OpenFile(os.Getenv("PI_TURN_OBSERVER"), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0600)
		if err != nil {
			os.Exit(8)
		}
		defer file.Close()
		observe := json.NewEncoder(file)
		observe.Encode(map[string]any{"pid": os.Getpid(), "args": os.Args[1:]})
		writer := json.NewEncoder(os.Stdout)
		scanner := bufio.NewScanner(os.Stdin)
		for scanner.Scan() {
			if os.Getenv("PI_TURN_FOREIGN") == "1" {
				fmt.Fprintln(os.Stdout, "foreign:"+scanner.Text())
				continue
			}
			var command map[string]any
			if json.Unmarshal(scanner.Bytes(), &command) != nil {
				os.Exit(9)
			}
			observe.Encode(command)
			response := map[string]any{"type": "response", "id": command["id"], "success": true}
			rejected := false
			if command["type"] == "prompt" && os.Getenv("PI_TURN_REJECT_ONCE") != "" {
				marker := os.Getenv("PI_TURN_REJECT_ONCE")
				if _, err := os.Stat(marker); os.IsNotExist(err) {
					os.WriteFile(marker, []byte("rejected"), 0600)
					response["success"] = false
					response["error"] = "finite fixture rejected first prompt"
					rejected = true
				}
			}
			switch command["type"] {
			case "get_last_assistant_text":
				response["data"] = map[string]any{"text": `{"outcome":"success","summary":"finite owned RPC fixture","shouldStop":true,"evidence":["native-stdio-observed"]}`}
			}
			writer.Encode(response)
			if command["type"] == "prompt" && !rejected {
				// Source registers settled waiter after acceptance. Delay is fixture
				// scheduling only; no production timeout or original 75ms is changed.
				time.Sleep(25 * time.Millisecond)
				writer.Encode(map[string]any{"type": "agent_settled"})
			}
		}
		return
	}
	os.Exit(m.Run())
}

func TestNativePiTurnsReuseProcessResetContextAndJoinWithoutForeignSignals(t *testing.T) {
	root := t.TempDir()
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	observation := filepath.Join(root, "rpc-observer.jsonl")
	env := append(os.Environ(), "PI_TURN_FINITE_FIXTURE=1", "PI_TURN_OBSERVER="+observation, "AIOS_PROJECT_STATE_DIR="+filepath.Join(root, ".aios"))
	caller := execution.LaunchContext{CWD: root, Env: env}
	foreignCaller := caller
	foreignCaller.Env = append(append([]string{}, env...), "PI_TURN_FOREIGN=1", "PI_TURN_OBSERVER="+filepath.Join(root, "foreign.jsonl"))
	foreign, err := (clients.NativeProcess{}).OpenSession(context.Background(), clients.Invocation{Command: exe, Args: []string{"foreign-sentinel"}, Caller: foreignCaller})
	if err != nil {
		t.Fatal(err)
	}
	defer foreign.Close()
	invocation := clients.PiRPCInvocation(caller)
	invocation.Command = exe
	p := &PiTurns{ManagedTurns: &ManagedTurns{Compression: team.OuterCompression{CWD: root}, Caller: caller, Workspace: root, ContextWorkspace: root, Timeout: 2 * time.Second}, Invocation: invocation}
	defer p.Close()
	for i := 1; i <= 2; i++ {
		result, err := p.Execute(context.Background(), TurnInput{Session: "finite-pi", Provider: "pi", Objective: "Observe real RPC protocol", Iteration: i, Summary: map[string]any{}})
		if err != nil || result.Fields["outcome"] != "success" || result.Fields["summary"] != "finite owned RPC fixture" {
			t.Fatalf("turn %d: %+v %v", i, result, err)
		}
	}
	retained := p.session
	if err = p.Close(); err != nil {
		t.Fatal("owned RPC cleanup unproven", err)
	}
	status := retained.TransportStatus()
	if !status.Process.OwnedTreeGone || !status.Process.ReadersJoined || !status.Process.InputJoined || !status.LocalIOJoined || !status.Closed {
		t.Fatalf("real native termination barrier missing: %+v", status)
	}
	if _, err = os.Stat(status.Directory); !os.IsNotExist(err) {
		t.Fatal("disposed RPC capture retained", status.Directory, err)
	}
	proof, _ := json.Marshal(status)
	t.Logf("original native RPC disposal proof: %s", proof)
	if _, err = foreign.Write([]byte("alive-after-rpc-close\n")); err != nil {
		t.Fatal(err)
	}
	line := make(chan string, 1)
	go func() { s, _ := bufio.NewReader(foreign).ReadString('\n'); line <- s }()
	select {
	case text := <-line:
		if text != "foreign:alive-after-rpc-close\n" {
			t.Fatal("foreign sentinel changed", text)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("foreign sentinel did not answer")
	}
	if err = foreign.CloseInput(); err != nil {
		t.Fatal(err)
	}
	if _, err = io.Copy(io.Discard, foreign); err != nil {
		t.Fatal(err)
	}
	if err = foreign.Close(); err != nil {
		t.Fatal("foreign own cleanup failed", err)
	}
	foreignStatus := foreign.Status()
	if err = foreign.Cleanup(); err != nil {
		t.Fatal(err)
	}
	if _, err = os.Stat(foreignStatus.Directory); !os.IsNotExist(err) {
		t.Fatal("foreign capture retained after its own join", err)
	}
	raw, err := os.ReadFile(observation)
	if err != nil {
		t.Fatal(err)
	}
	rows := strings.Split(strings.TrimSpace(string(raw)), "\n")
	if len(rows) != 7 {
		t.Fatalf("exact process and six RPC observations required: %s", raw)
	}
	var start struct {
		PID  int
		Args []string
	}
	json.Unmarshal([]byte(rows[0]), &start)
	if start.PID <= 0 || !reflect.DeepEqual(start.Args, []string{"--mode", "rpc", "--no-session"}) {
		t.Fatalf("wrong native argv or identity: %s", rows[0])
	}
	for i, kind := range []string{"new_session", "prompt", "get_last_assistant_text", "new_session", "prompt", "get_last_assistant_text"} {
		var row map[string]any
		json.Unmarshal([]byte(rows[i+1]), &row)
		if row["type"] != kind {
			t.Fatalf("RPC order %d: %s", i, rows[i+1])
		}
		if kind == "prompt" && !strings.Contains(fmt.Sprint(row["message"]), "Observe real RPC protocol") {
			t.Fatal("objective lost at I/O boundary", row)
		}
	}
	t.Logf("actual native pid=%d; exact argv=%v; two new_session/prompt/get_last_assistant_text flows; owned Close barrier and foreign duplex sentinel passed", start.PID, start.Args)
}

var _ io.Reader = (*clients.Session)(nil)

func TestNativePiTransportFailureDisposesBeforeRebuilding(t *testing.T) {
	root := t.TempDir()
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	observed := filepath.Join(root, "rebuild.jsonl")
	caller := execution.LaunchContext{CWD: root, Env: append(os.Environ(), "PI_TURN_FINITE_FIXTURE=1", "PI_TURN_OBSERVER="+observed, "PI_TURN_REJECT_ONCE="+filepath.Join(root, "reject-once"), "AIOS_PROJECT_STATE_DIR="+filepath.Join(root, ".aios"))}
	invocation := clients.PiRPCInvocation(caller)
	invocation.Command = exe
	p := &PiTurns{ManagedTurns: &ManagedTurns{Compression: team.OuterCompression{CWD: root}, Caller: caller, Workspace: root, Timeout: 2 * time.Second}, Invocation: invocation}
	defer p.Close()
	in := TurnInput{Session: "rebuild-pi", Provider: "pi", Objective: "Observe failed transport disposal", Iteration: 1, Summary: map[string]any{}}
	failed, err := p.Execute(context.Background(), in)
	if err != nil || failed.Fields["outcome"] != "infra-retry" || !strings.Contains(fmt.Sprint(failed.Fields["summary"]), "finite fixture rejected first prompt") || p.session != nil {
		t.Fatal("failed process must be disposed before retry", failed, err)
	}
	in.Iteration = 2
	result, err := p.Execute(context.Background(), in)
	if err != nil || result.Fields["outcome"] != "success" {
		t.Fatal(result, err)
	}
	if err = p.Close(); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(observed)
	if err != nil {
		t.Fatal(err)
	}
	pids := []float64{}
	for _, line := range strings.Split(strings.TrimSpace(string(raw)), "\n") {
		var row map[string]any
		json.Unmarshal([]byte(line), &row)
		if pid, ok := row["pid"].(float64); ok {
			pids = append(pids, pid)
		}
	}
	if len(pids) != 2 || pids[0] == pids[1] {
		t.Fatalf("failed session reused or extra client launched: %s", raw)
	}
	t.Logf("finite prompt rejection preserved; original native process joined; replacement pid differs: %v", pids)
}
