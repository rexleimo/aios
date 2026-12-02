package memo_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"testing"

	"github.com/rexleimo/aios/packages/aios-native/cmd/aios-native/cli/knowledge/memo"
	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
)

type result struct {
	Out       string
	Err       string
	Exit      int
	ErrorCode string
}

type harness struct {
	t        *testing.T
	root     string
	home     string
	identity map[string]any
}

func setup(t *testing.T) *harness {
	t.Helper()
	base := t.TempDir()
	h := &harness{
		t:    t,
		root: filepath.Join(base, "workspace"),
		home: filepath.Join(base, "home"),
	}
	for _, dir := range []string{h.root, h.home} {
		if err := os.MkdirAll(dir, 0755); err != nil {
			t.Fatal(err)
		}
	}
	for _, name := range []string{
		"AIOS_AGENT_ID",
		"WORKSPACE_MEMORY_SPACE",
		"AIOS_PROJECT_STATE_DIR",
		"WORKSPACE_MEMORY_MEMO_ENTRY_MAX_CHARS",
		"WORKSPACE_MEMORY_PINNED_MAX_CHARS",
		"AIOS_MEMO_SUPERSEDE_HINT",
		"AIOS_RUNTIME_IDENTITY",
		"AIOS_AGENT_PRIVATE_TTL_DAYS",
	} {
		t.Setenv(name, "")
	}
	t.Setenv("AIOS_HOME", h.home)
	t.Setenv("HOME", h.home)
	t.Setenv("USERPROFILE", h.home)
	t.Setenv("AIOS_NO_WORKSPACE_REGISTRY", "1")
	_, file, _, _ := runtime.Caller(0)
	repo := filepath.Dir(file)
	for i := 0; i < 8; i++ {
		repo = filepath.Dir(repo)
	}
	if runtime.GOOS == "windows" {
		t.Setenv("AIOS_ICU_LIBRARY_DIR", filepath.Join(repo, "dist", "native", "icu", "win32-x64"))
	}
	return h
}

func (h *harness) run(args ...string) result {
	h.t.Helper()
	var out, stderr bytes.Buffer
	err := memo.Run(context.Background(), args, memo.Config{
		WorkspaceRoot:   h.root,
		Output:          &out,
		Error:           &stderr,
		RuntimeIdentity: h.identity,
	})
	r := result{Out: out.String(), Err: stderr.String()}
	if err != nil {
		r.Exit = 1
		r.Err += err.Error() + "\n"
		exit, ok := err.(interface{ ExitCode() int })
		if !ok {
			h.t.Fatalf("untyped exit error %T", err)
		}
		r.Exit = exit.ExitCode()
		if e, ok := err.(*memo.Error); ok {
			r.ErrorCode = e.Code
		}
	}
	return r
}

func (h *harness) mustRun(args ...string) result {
	h.t.Helper()
	r := h.run(args...)
	if r.Exit != 0 {
		h.t.Fatalf("argv=%q failed: %+v", args, r)
	}
	return r
}

func (h *harness) write(relative, content string) {
	h.t.Helper()
	file := filepath.Join(h.root, filepath.FromSlash(relative))
	if err := os.MkdirAll(filepath.Dir(file), 0755); err != nil {
		h.t.Fatal(err)
	}
	if err := os.WriteFile(file, []byte(content), 0644); err != nil {
		h.t.Fatal(err)
	}
}

var eventIDPattern = regexp.MustCompile(`memo:[^:\s()]+:[0-9]{17}-[0-9a-f]{8}`)
var turnIDPattern = regexp.MustCompile(`^memo:[^:]+:[0-9a-z]+-[0-9a-z]{1,6}$`)
var isoPattern = regexp.MustCompile(`^\d{4}-\d\d-\d\dT\d\d:\d\d:\d\d\.\d{3}Z$`)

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

// Re-exec compiled public Run with no Node/Git on PATH.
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
