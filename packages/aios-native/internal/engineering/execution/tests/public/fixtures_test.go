package execution_test

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	application "github.com/rexleimo/aios/packages/aios-native/internal/engineering/execution"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/execution/adapters"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/execution/clients"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/execution/turn"
	"github.com/rexleimo/aios/packages/aios-native/internal/process"
)

var fixtureOnce sync.Once
var fixtureBinary, fixtureError string
var fixtureDirectory string

func TestMain(m *testing.M) {
	if process.Worker() {
		return
	}
	if os.Getenv("EXEC_CODEX_RETRY_FIXTURE") == "1" {
		runCodexRetryFixture()
		return
	}
	code := m.Run()
	if fixtureDirectory != "" {
		_ = os.RemoveAll(fixtureDirectory)
	}
	os.Exit(code)
}

func runCodexRetryFixture() {
	input, _ := io.ReadAll(os.Stdin)
	sum := sha256.Sum256(input)
	callsPath := filepath.Join(os.Getenv("EXEC_CASE_ROOT"), "calls.jsonl")
	index := 1
	if existing, err := os.ReadFile(callsPath); err == nil {
		if trimmed := strings.TrimSpace(string(existing)); trimmed != "" {
			index = len(strings.Split(trimmed, "\n")) + 1
		}
	}
	row, _ := json.Marshal(map[string]any{
		"args":        os.Args[1:],
		"index":       index,
		"stdinBytes":  len(input),
		"stdinSHA256": hex.EncodeToString(sum[:]),
	})
	if f, err := os.OpenFile(callsPath, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0600); err == nil {
		_, _ = f.Write(append(row, '\n'))
		_ = f.Close()
	}
	switch os.Getenv("EXEC_CODEX_MODE") {
	case "retry":
		if index == 1 {
			fmt.Fprint(os.Stderr, "upstream_error")
			os.Exit(1)
		}
		fmt.Fprint(os.Stdout, "CODEX_OK")
	case "fallback":
		if slices.Contains(os.Args[1:], "--output-schema") {
			fmt.Fprint(os.Stderr, "unexpected argument '--output-schema'")
			os.Exit(2)
		}
		if slices.Contains(os.Args[1:], "--output-last-message") {
			fmt.Fprint(os.Stderr, "unexpected argument '--output-last-message'")
			os.Exit(2)
		}
		fmt.Fprint(os.Stdout, "CODEX_OK")
	case "fatal":
		fmt.Fprint(os.Stderr, "permission denied")
		os.Exit(7)
	default:
		fmt.Fprint(os.Stdout, "CODEX_OK")
	}
}

type scenario struct {
	root, workspace, caller, bin string
	env                          []string
}

func newScenario(t *testing.T, mode string) scenario {
	t.Helper()
	fixtureOnce.Do(func() {
		if external := os.Getenv("EXECUTION_FIXTURE_BINARY"); external != "" {
			fixtureBinary = external
			if info, err := os.Stat(external); err != nil || !info.Mode().IsRegular() {
				fixtureError = "invalid precompiled synthetic fixture"
			}
			return
		}
		var err error
		fixtureDirectory, err = os.MkdirTemp("", "aios-execution-go-fixture-")
		if err != nil {
			fixtureError = err.Error()
			return
		}
		_, file, _, _ := runtime.Caller(0)
		raw, err := os.ReadFile(filepath.Join(filepath.Dir(file), "../fixtures/client.go.txt"))
		if err != nil {
			fixtureError = err.Error()
			return
		}
		source := filepath.Join(fixtureDirectory, "client.go")
		_ = os.WriteFile(source, raw, 0600)
		fixtureBinary = filepath.Join(fixtureDirectory, "client.exe")
		goCommand := filepath.Join(runtime.GOROOT(), "bin", "go")
		if runtime.GOOS == "windows" {
			goCommand += ".exe"
		}
		ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
		defer cancel()
		command := exec.CommandContext(ctx, goCommand, "build", "-o", fixtureBinary, source)
		command.Env = append(os.Environ(), "GOPROXY=off", "GOSUMDB=off", "GOWORK=off")
		output, err := command.CombinedOutput()
		if err != nil {
			fixtureError = err.Error() + ": " + string(output)
		}
	})
	if fixtureError != "" {
		t.Fatal(fixtureError)
	}
	root := t.TempDir()
	s := scenario{root: root, workspace: filepath.Join(root, "workspace"), caller: filepath.Join(root, "caller"), bin: filepath.Join(root, "bin")}
	for _, dir := range []string{s.workspace, s.caller, s.bin, filepath.Join(root, "home")} {
		if err := os.MkdirAll(dir, 0700); err != nil {
			t.Fatal(err)
		}
	}
	raw, err := os.ReadFile(fixtureBinary)
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"codex", "claude", "gemini", "opencode", "hermes", "grok", "codebuddy", "pi", "zcode", "qoder"} {
		if runtime.GOOS == "windows" {
			name += ".exe"
		}
		if err := os.WriteFile(filepath.Join(s.bin, name), raw, 0700); err != nil {
			t.Fatal(err)
		}
	}
	s.env = []string{"PATH=" + s.bin, "PATHEXT=.COM;.EXE;.BAT;.CMD", "HOME=" + filepath.Join(root, "home"), "USERPROFILE=" + filepath.Join(root, "home"), "TEMP=" + root, "TMP=" + root, "EXEC_FIXTURE_ROOT=" + root, "EXEC_FIXTURE_MODE=" + mode, "EXEC_FIXTURE_MARKER=synthetic", "AIOS_CODEMAP_AUTO_INSTALL=0", "AIOS_INTERCEPTION_LOG=0", "AIOS_OPENCODE_CLI_GENERATION=2"}
	for _, key := range []string{"SystemRoot", "WINDIR", "COMSPEC", "AIOS_ICU_LIBRARY_DIR"} {
		if value := os.Getenv(key); value != "" {
			s.env = append(s.env, key+"="+value)
		}
	}
	return s
}
func fixtureRoot() string {
	if root := os.Getenv("EXECUTION_TEST_FIXTURE_DIR"); root != "" {
		return root
	}
	_, file, _, _ := runtime.Caller(0)
	return filepath.Join(filepath.Dir(file), "../fixtures")
}
func (s scenario) launch() turn.LaunchContext { return turn.LaunchContext{CWD: s.caller, Env: s.env} }
func (s *scenario) set(key, value string) {
	next := []string{}
	for _, pair := range s.env {
		if !strings.HasPrefix(pair, key+"=") {
			next = append(next, pair)
		}
	}
	s.env = append(next, key+"="+value)
}
func (s scenario) calls(t *testing.T) []map[string]any {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(s.root, "calls.jsonl"))
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		t.Fatal(err)
	}
	out := []map[string]any{}
	for _, line := range bytes.Split(bytes.TrimSpace(raw), []byte{'\n'}) {
		if len(line) == 0 {
			continue
		}
		row := map[string]any{}
		if err := json.Unmarshal(line, &row); err != nil {
			t.Fatal(err)
		}
		out = append(out, row)
	}
	return out
}
func closeCapture(t *testing.T, result clients.Result) {
	t.Helper()
	if result.Capture != nil {
		if err := result.Capture.Close(); err != nil {
			t.Fatal(err)
		}
	}
}

type policyPort struct {
	view                                 turn.WorkflowView
	failure, prepareFailure, errorIngest error
	ingested                             int
	protocol                             string
	prepared                             string
	outcome                              turn.ProviderOutcome
}

func (p *policyPort) EvaluateApply(ctx context.Context, in turn.WorkflowRequest) (turn.WorkflowView, error) {
	if in.Source != "ctx-agent" {
		return turn.WorkflowView{}, os.ErrInvalid
	}
	return p.view, p.failure
}
func (p *policyPort) PrepareAgent(ctx context.Context, raw json.RawMessage, directive, user string) (turn.PreparedAgent, error) {
	if p.prepared == "" {
		p.prepared = user
	}
	return turn.PreparedAgent{Prompt: p.prepared}, p.prepareFailure
}
func (p *policyPort) Ingest(ctx context.Context, raw json.RawMessage, output string, code int) (turn.ProviderOutcome, error) {
	p.ingested++
	p.protocol = output
	return p.outcome, p.errorIngest
}
func makeExecutor(t *testing.T, s scenario, flow turn.WorkflowPort) (*application.Executor, application.Dependencies, *bytes.Buffer, *bytes.Buffer) {
	t.Helper()
	output, stderr := &bytes.Buffer{}, &bytes.Buffer{}
	deps, owner := adapters.Dependencies(s.workspace, s.launch(), output, stderr, flow)
	t.Cleanup(func() {
		if err := owner.Close(); err != nil {
			t.Error(err)
		}
	})
	executor, err := application.New(deps)
	if err != nil {
		t.Fatal(err)
	}
	return executor, deps, output, stderr
}
func defaults(s scenario) turn.Options {
	o := turn.Defaults()
	o.Agent = "codex-cli"
	o.Workspace = s.workspace
	o.Project = "fixture"
	o.Prompt = "FIXED_USER_REQUEST"
	o.Route = "single"
	o.Bootstrap = false
	return o
}
