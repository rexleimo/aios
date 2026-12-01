package memo_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/rexleimo/aios/packages/aios-native/cmd/aios-native/cli/knowledge/memo"
	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
)

type result struct {
	Out       string `json:"out"`
	Err       string `json:"err"`
	Exit      int    `json:"exit"`
	ErrorCode string `json:"errorCode"`
}
type pair struct {
	t                  *testing.T
	node, goRoot, home string
	identity           map[string]any
}

func setup(t *testing.T) *pair {
	t.Helper()
	base := t.TempDir()
	p := &pair{t: t, node: filepath.Join(base, "node", "workspace"), goRoot: filepath.Join(base, "go", "workspace"), home: filepath.Join(base, "home")}
	for _, dir := range []string{p.node, p.goRoot, p.home} {
		if err := os.MkdirAll(dir, 0755); err != nil {
			t.Fatal(err)
		}
	}
	for _, name := range []string{"AIOS_AGENT_ID", "WORKSPACE_MEMORY_SPACE", "AIOS_PROJECT_STATE_DIR", "WORKSPACE_MEMORY_MEMO_ENTRY_MAX_CHARS", "WORKSPACE_MEMORY_PINNED_MAX_CHARS", "AIOS_MEMO_SUPERSEDE_HINT", "AIOS_RUNTIME_IDENTITY", "AIOS_AGENT_PRIVATE_TTL_DAYS"} {
		t.Setenv(name, "")
	}
	t.Setenv("AIOS_HOME", p.home)
	t.Setenv("HOME", p.home)
	t.Setenv("USERPROFILE", p.home)
	t.Setenv("AIOS_NO_WORKSPACE_REGISTRY", "1")
	_, file, _, _ := runtime.Caller(0)
	root := filepath.Dir(file)
	for i := 0; i < 8; i++ {
		root = filepath.Dir(root)
	}
	if runtime.GOOS == "windows" {
		t.Setenv("AIOS_ICU_LIBRARY_DIR", filepath.Join(root, "dist", "native", "icu", "win32-x64"))
	}
	return p
}
func (p *pair) oracle(args []string, production bool) result {
	p.t.Helper()
	if args == nil {
		args = []string{}
	}
	request, _ := text16.Marshal(map[string]any{"args": args, "workspace": p.node, "identity": p.identity, "production": production})
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "node", "oracle.mjs")
	cmd.Stdin = bytes.NewReader(request)
	cmd.Env = append(os.Environ(), "NODE_NO_WARNINGS=1")
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		p.t.Fatalf("Node oracle %v: %v\n%s\n%s", args, err, stdout.String(), stderr.String())
	}
	var r result
	if err := json.Unmarshal(stdout.Bytes(), &r); err != nil {
		p.t.Fatalf("oracle decode %v: %s stderr=%s", err, stdout.String(), stderr.String())
	}
	return r
}
func (p *pair) native(args []string) result {
	p.t.Helper()
	var out, stderr bytes.Buffer
	err := memo.Run(context.Background(), args, memo.Config{WorkspaceRoot: p.goRoot, Output: &out, Error: &stderr, RuntimeIdentity: p.identity})
	r := result{Out: out.String(), Err: stderr.String()}
	if err != nil {
		r.Exit = 1
		r.Err += err.Error() + "\n"
		exit, ok := err.(interface{ ExitCode() int })
		if !ok {
			p.t.Fatalf("untyped exit error %T", err)
		}
		r.Exit = exit.ExitCode()
		if e, ok := err.(*memo.Error); ok {
			r.ErrorCode = e.Code
		}
	}
	return r
}

var eventIDPattern = regexp.MustCompile(`memo:[^:\s()]+:[0-9]{17}-[0-9a-f]{8}`)
var generatedRowTimePattern = regexp.MustCompile(`- \[\d{4}-\d\d-\d\dT\d\d:\d\d:\d\d\.\d{3}Z\] \((memo:[^:\s()]+:[0-9]{17}-[0-9a-f]{8})\)`)
var turnIDPattern = regexp.MustCompile(`^memo:[^:]+:[0-9a-z]+-[0-9a-z]{1,6}$`)
var isoPattern = regexp.MustCompile(`^\d{4}-\d\d-\d\dT\d\d:\d\d:\d\d\.\d{3}Z$`)

func (p *pair) normalized(r result, root string) result {
	r.Out = strings.ReplaceAll(r.Out, root, "<workspace>")
	r.Err = strings.ReplaceAll(r.Err, root, "<workspace>")
	r.Out = generatedRowTimePattern.ReplaceAllString(r.Out, "- [<generated-time>] ($1)")
	r.Out = eventIDPattern.ReplaceAllString(r.Out, "<event-id>")
	r.Err = eventIDPattern.ReplaceAllString(r.Err, "<event-id>")
	return r
}
func (p *pair) run(args ...string) result {
	p.t.Helper()
	node, native := p.oracle(args, false), p.native(args)
	a, b := p.normalized(node, p.node), p.normalized(native, p.goRoot)
	if a != b {
		p.t.Fatalf("argv=%q\nNode=%+v\nGo=%+v", args, a, b)
	}
	return native
}
func (p *pair) write(relative, content string) {
	p.t.Helper()
	for _, root := range []string{p.node, p.goRoot} {
		file := filepath.Join(root, filepath.FromSlash(relative))
		if err := os.MkdirAll(filepath.Dir(file), 0755); err != nil {
			p.t.Fatal(err)
		}
		if err := os.WriteFile(file, []byte(content), 0644); err != nil {
			p.t.Fatal(err)
		}
	}
}
func read(t *testing.T, file string) string {
	t.Helper()
	raw, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}
func rows(t *testing.T, file string) []map[string]any {
	t.Helper()
	out := []map[string]any{}
	for _, line := range strings.Split(read(t, file), "\n") {
		if strings.TrimSpace(line) == "" {
			continue
		}
		var row map[string]any
		if err := text16.Unmarshal([]byte(line), &row); err != nil {
			t.Fatal(err)
		}
		out = append(out, row)
	}
	return out
}
func requireEqual(t *testing.T, got, want any) {
	t.Helper()
	a, err := text16.Marshal(got)
	if err != nil {
		t.Fatal(err)
	}
	b, err := text16.Marshal(want)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(a, b) {
		t.Fatalf("got=%s\nwant=%s", a, b)
	}
}

// Re-exec compiled public Run with no Node/Git on PATH. The production frontend
// wiring belongs to parent; this verifies the frozen package boundary directly.
func TestMemoChild(t *testing.T) {
	if os.Getenv("AIOS_MEMO_TEST_CHILD") != "1" {
		return
	}
	var args []string
	_ = json.Unmarshal([]byte(os.Getenv("AIOS_MEMO_TEST_ARGS")), &args)
	err := memo.Run(context.Background(), args, memo.Config{WorkspaceRoot: os.Getenv("AIOS_MEMO_TEST_WORKSPACE")})
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(err.(interface{ ExitCode() int }).ExitCode())
	}
	os.Exit(0)
}
