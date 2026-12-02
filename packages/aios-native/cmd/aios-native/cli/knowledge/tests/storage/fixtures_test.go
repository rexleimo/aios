package storage_test

import (
	"bufio"
	"bytes"
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime"
	"sort"
	"strings"
	"testing"
	"time"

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
	repo     string
	identity map[string]any
}

func newHarness(t *testing.T) *harness {
	t.Helper()
	base := t.TempDir()
	_, file, _, _ := runtime.Caller(0)
	repo := filepath.Dir(file)
	for {
		if _, err := os.Stat(filepath.Join(repo, "packages/aios-native/go.mod")); err == nil {
			break
		}
		up := filepath.Dir(repo)
		if up == repo {
			t.Fatal("INFRA: repo root missing")
		}
		repo = up
	}
	for _, key := range []string{
		"AIOS_PROJECT_STATE_DIR",
		"WORKSPACE_MEMORY_SPACE",
		"AIOS_RUNTIME_IDENTITY",
		"AIOS_AGENT_ID",
		"AIOS_MEMO_PUBLISH_SHARED",
	} {
		t.Setenv(key, "")
	}
	t.Setenv("AIOS_HOME", filepath.Join(base, "home"))
	t.Setenv("AIOS_NO_WORKSPACE_REGISTRY", "1")
	platform := "linux-x64"
	if runtime.GOOS == "windows" {
		platform = "win32-x64"
	}
	t.Setenv("AIOS_ICU_LIBRARY_DIR", filepath.Join(repo, "dist/native/icu", platform))
	root := filepath.Join(base, "workspace")
	if err := os.MkdirAll(root, 0755); err != nil {
		t.Fatal(err)
	}
	return &harness{t: t, root: root, repo: repo}
}

func write(t *testing.T, file, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(file), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, []byte(text), 0644); err != nil {
		t.Fatal(err)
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

func (h *harness) put(relative, text string) {
	h.t.Helper()
	write(h.t, filepath.Join(h.root, filepath.FromSlash(relative)), text)
}

func (h *harness) mkdir(relative string) {
	h.t.Helper()
	if err := os.MkdirAll(filepath.Join(h.root, filepath.FromSlash(relative)), 0755); err != nil {
		h.t.Fatal(err)
	}
}

func (h *harness) rm(relative string) {
	h.t.Helper()
	if err := os.Remove(filepath.Join(h.root, filepath.FromSlash(relative))); err != nil {
		h.t.Fatal(err)
	}
}

func (h *harness) call(args ...string) result {
	h.t.Helper()
	var out, errout bytes.Buffer
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	err := memo.Run(ctx, args, memo.Config{
		WorkspaceRoot:   h.root,
		Output:          &out,
		Error:           &errout,
		RuntimeIdentity: h.identity,
	})
	r := result{Out: out.String(), Err: errout.String()}
	if err != nil {
		status, ok := err.(interface{ ExitCode() int })
		if !ok {
			h.t.Fatalf("untyped public error: %T %v", err, err)
		}
		r.Exit = status.ExitCode()
		if err.Error() != "" {
			r.Err += err.Error() + "\n"
		}
		if e, ok := err.(*memo.Error); ok {
			r.ErrorCode = e.Code
		}
	}
	return r
}

func (h *harness) mustCall(args ...string) result {
	h.t.Helper()
	r := h.call(args...)
	if r.Exit != 0 {
		h.t.Fatalf("argv=%q failed: %+v", args, r)
	}
	return r
}

const configPath = ".aios/memo/config.json"
const first = `{"eventId":"stored:\ud800:one","text":" first ","space":"Ä space","seq":7,"ts":"2026-01-01T00:00:00.000Z","role":"assistant","scope":"agent_private","agent":"agent-a","claimStatus":"candidate","provenance":{"trust":"runtime_attested","producerType":"agent","principalId":"agent:a","runId":"original-run","capabilities":[]},"entities":["entity"],"confidence":"high","evidenceRef":"proof","supersedes":["old"],"supersedeDenied":[{"eventId":"x","reason":"denied"}],"promotionOf":"candidate:0","turn":{"unknown":{"key":1}},"legacy":{"unknown":[1,2]},"unknownTop":"drop"}`
const second = `{"eventId":"stored:two","text":"second","space":"z","seq":2,"ts":"2026-01-01T00:00:00.000Z","claimStatus":"verified","provenance":{"trust":"legacy_unknown","producerType":"manual"}}`

func (h *harness) seed(storage string) {
	h.put(configPath, `{"active":"`+storage+`","oldConfig":true}`)
	if storage == "file" {
		h.put(".aios/memo/file/events.jsonl", first+"\n"+second+"\n")
	} else {
		h.put(".aios/memo/split/events/default/7.json", first)
		h.put(".aios/memo/split/events/default/2.json", second)
	}
	h.put(".aios/memo/"+storage+"/pinned/ä.md", "  pin text  \n")
	h.put(".aios/memo/"+storage+"/pinned/nested/z.md", " \t\r\n")
	h.put(".aios/memo/"+storage+"/pinned/empty.md", "")
}

func canonical(t *testing.T, root, storage string) map[string]string {
	t.Helper()
	base := filepath.Join(root, ".aios/memo", storage)
	out := map[string]string{}
	err := filepath.WalkDir(base, func(file string, e os.DirEntry, err error) error {
		if os.IsNotExist(err) {
			return nil
		}
		if err != nil {
			return err
		}
		if !e.IsDir() {
			rel, _ := filepath.Rel(base, file)
			out[filepath.ToSlash(rel)] = read(t, file)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func unchanged(t *testing.T, before map[string]string, root, storage string) {
	t.Helper()
	after := canonical(t, root, storage)
	if !reflect.DeepEqual(before, after) {
		t.Fatalf("canonical bytes changed: before=%v after=%v", before, after)
	}
}

func checkActivatedConfig(t *testing.T, workspace, storage string) {
	t.Helper()
	raw := read(t, filepath.Join(workspace, configPath))
	value := normalized(t, raw).(map[string]any)
	if len(value) != 3 || value["schemaVersion"] != float64(1) || value["active"] != storage {
		t.Fatalf("activation must replace config with source schema: %s", raw)
	}
	stamp, ok := value["updatedAt"].(string)
	if !ok {
		t.Fatal("missing activation time")
	}
	parsed, e := time.Parse("2006-01-02T15:04:05.000Z", stamp)
	if e != nil || parsed.Format("2006-01-02T15:04:05.000Z") != stamp || time.Since(parsed) > time.Minute || time.Until(parsed) > time.Minute {
		t.Fatal("invalid activation timestamp")
	}
	if !strings.HasSuffix(raw, "\n") {
		t.Fatal("activation newline missing")
	}
}

func normalized(t *testing.T, raw string) any {
	t.Helper()
	var v any
	if err := text16.Unmarshal([]byte(raw), &v); err != nil {
		t.Fatal(err)
	}
	return v
}

func rows(t *testing.T, root, storage string) []map[string]any {
	t.Helper()
	files := canonical(t, root, storage)
	keys := []string{}
	for name := range files {
		if strings.HasSuffix(name, ".json") || strings.HasSuffix(name, ".jsonl") {
			keys = append(keys, name)
		}
	}
	sort.Strings(keys)
	out := []map[string]any{}
	for _, name := range keys {
		for _, line := range strings.Split(files[name], "\n") {
			if storage == "split" {
				line = files[name]
			}
			if strings.TrimSpace(line) != "" {
				out = append(out, normalized(t, line).(map[string]any))
			}
			if storage == "split" {
				break
			}
		}
	}
	return out
}

func TestStoragePIDHelper(t *testing.T) {
	mode := os.Getenv("AIOS_STORAGE_TEST_PID_HELPER")
	if mode == "" {
		return
	}
	fmt.Println(os.Getpid())
	if mode == "live" {
		_, _ = io.ReadAll(os.Stdin)
	}
	os.Exit(0)
}

func ownedPID(t *testing.T, live bool) int {
	t.Helper()
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	if !live {
		cmd := exec.Command(exe, "-test.run=^TestStoragePIDHelper$")
		cmd.Env = append(os.Environ(), "AIOS_STORAGE_TEST_PID_HELPER=dead")
		out, err := cmd.Output()
		if err != nil {
			t.Fatal(err)
		}
		var pid int
		fmt.Sscan(strings.TrimSpace(string(out)), &pid)
		if pid <= 0 {
			t.Fatalf("INFRA: invalid dead PID output %q", out)
		}
		return pid
	}
	cmd := exec.Command(exe, "-test.run=^TestStoragePIDHelper$")
	cmd.Env = append(os.Environ(), "AIOS_STORAGE_TEST_PID_HELPER=live")
	in, err := cmd.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	out, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err = cmd.Start(); err != nil {
		t.Fatal(err)
	}
	scan := bufio.NewScanner(out)
	if !scan.Scan() {
		in.Close()
		_ = cmd.Wait()
		t.Fatal("INFRA: owned PID handshake")
	}
	var pid int
	fmt.Sscan(strings.TrimSpace(scan.Text()), &pid)
	t.Cleanup(func() {
		in.Close()
		if err := cmd.Wait(); err != nil {
			t.Error(err)
		}
	})
	return pid
}
