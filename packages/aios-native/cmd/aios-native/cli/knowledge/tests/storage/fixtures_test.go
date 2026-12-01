package storage_test

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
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
	Out       string `json:"out"`
	Err       string `json:"err"`
	Exit      int    `json:"exit"`
	ErrorCode string `json:"errorCode"`
}
type pair struct {
	t                  *testing.T
	node, native, repo string
	identity           map[string]any
}

func newPair(t *testing.T) *pair {
	t.Helper()
	base := t.TempDir()
	_, file, _, _ := runtime.Caller(0)
	repo := filepath.Dir(file)
	for {
		if _, err := os.Stat(filepath.Join(repo, "scripts/lib/memory/memo/storage.mjs")); err == nil {
			break
		}
		up := filepath.Dir(repo)
		if up == repo {
			t.Fatal("INFRA: source root missing")
		}
		repo = up
	}
	for _, key := range []string{"AIOS_PROJECT_STATE_DIR", "WORKSPACE_MEMORY_SPACE", "AIOS_RUNTIME_IDENTITY", "AIOS_AGENT_ID", "AIOS_MEMO_PUBLISH_SHARED"} {
		t.Setenv(key, "")
	}
	t.Setenv("AIOS_HOME", filepath.Join(base, "home"))
	t.Setenv("AIOS_NO_WORKSPACE_REGISTRY", "1")
	platform := "linux-x64"
	if runtime.GOOS == "windows" {
		platform = "win32-x64"
	}
	t.Setenv("AIOS_ICU_LIBRARY_DIR", filepath.Join(repo, "dist/native/icu", platform))
	p := &pair{t, filepath.Join(base, "node"), filepath.Join(base, "native"), repo, nil}
	for _, dir := range []string{p.node, p.native} {
		if err := os.MkdirAll(dir, 0755); err != nil {
			t.Fatal(err)
		}
	}
	return p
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
func (p *pair) put(relative, text string) {
	p.t.Helper()
	for _, root := range []string{p.node, p.native} {
		write(p.t, filepath.Join(root, filepath.FromSlash(relative)), text)
	}
}
func (p *pair) mkdir(relative string) {
	p.t.Helper()
	for _, root := range []string{p.node, p.native} {
		if err := os.MkdirAll(filepath.Join(root, filepath.FromSlash(relative)), 0755); err != nil {
			p.t.Fatal(err)
		}
	}
}
func (p *pair) rm(relative string) {
	p.t.Helper()
	for _, root := range []string{p.node, p.native} {
		if err := os.Remove(filepath.Join(root, filepath.FromSlash(relative))); err != nil {
			p.t.Fatal(err)
		}
	}
}
func (p *pair) oracle(args []string) result {
	p.t.Helper()
	input, _ := json.Marshal(map[string]any{"workspace": p.node, "args": args, "identity": p.identity})
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "node", "oracle.mjs")
	cmd.Stdin = bytes.NewReader(input)
	var out, errout bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &errout
	if err := cmd.Run(); err != nil {
		p.t.Fatalf("INFRA: independent Node oracle: %v %s", err, errout.String())
	}
	if errout.Len() != 0 {
		p.t.Fatalf("INFRA: unexpected oracle stderr %s", errout.String())
	}
	var r result
	if err := json.Unmarshal(out.Bytes(), &r); err != nil {
		p.t.Fatalf("INFRA: oracle JSON: %v %s", err, out.String())
	}
	return r
}
func (p *pair) call(args []string) result {
	p.t.Helper()
	var out, errout bytes.Buffer
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	err := memo.Run(ctx, args, memo.Config{WorkspaceRoot: p.native, Output: &out, Error: &errout, RuntimeIdentity: p.identity})
	r := result{Out: out.String(), Err: errout.String()}
	if err != nil {
		status, ok := err.(interface{ ExitCode() int })
		if !ok {
			p.t.Fatalf("untyped public error: %T %v", err, err)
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
func (p *pair) norm(r result, workspace string) result {
	r.Out = strings.ReplaceAll(r.Out, workspace, "<workspace>")
	r.Err = strings.ReplaceAll(r.Err, workspace, "<workspace>")
	r.ErrorCode = ""
	return r
}
func (p *pair) compare(args ...string) (result, result) {
	p.t.Helper()
	want, got := p.oracle(args), p.call(args)
	if strings.HasPrefix(want.ErrorCode, "AIOS_MEMO_") && got.ErrorCode != want.ErrorCode {
		p.t.Fatalf("stable Memo domain code lost: expected=%q actual=%q", want.ErrorCode, got.ErrorCode)
	}
	if p.norm(want, p.node) != p.norm(got, p.native) {
		p.t.Fatalf("public mismatch argv=%q\nexpected=%+v\nactual=%+v", args, want, got)
	}
	return want, got
}

const configPath = ".aios/memo/config.json"
const first = `{"eventId":"stored:\ud800:one","text":" first ","space":"Ä space","seq":7,"ts":"2026-01-01T00:00:00.000Z","role":"assistant","scope":"agent_private","agent":"agent-a","claimStatus":"candidate","provenance":{"trust":"runtime_attested","producerType":"agent","principalId":"agent:a","runId":"original-run","capabilities":[]},"entities":["entity"],"confidence":"high","evidenceRef":"proof","supersedes":["old"],"supersedeDenied":[{"eventId":"x","reason":"denied"}],"promotionOf":"candidate:0","turn":{"unknown":{"key":1}},"legacy":{"unknown":[1,2]},"unknownTop":"drop"}`
const second = `{"eventId":"stored:two","text":"second","space":"z","seq":2,"ts":"2026-01-01T00:00:00.000Z","claimStatus":"verified","provenance":{"trust":"legacy_unknown","producerType":"manual"}}`

func (p *pair) seed(storage string) {
	p.put(configPath, `{"active":"`+storage+`","oldConfig":true}`)
	if storage == "file" {
		p.put(".aios/memo/file/events.jsonl", first+"\n"+second+"\n")
	} else {
		p.put(".aios/memo/split/events/default/7.json", first)
		p.put(".aios/memo/split/events/default/2.json", second)
	}
	p.put(".aios/memo/"+storage+"/pinned/ä.md", "  pin text  \n")
	p.put(".aios/memo/"+storage+"/pinned/nested/z.md", " \t\r\n")
	p.put(".aios/memo/"+storage+"/pinned/empty.md", "")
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
func equalRows(t *testing.T, a, b []map[string]any) {
	t.Helper()
	sort.Slice(a, func(i, j int) bool { return fmt.Sprint(a[i]["eventId"]) < fmt.Sprint(a[j]["eventId"]) })
	sort.Slice(b, func(i, j int) bool { return fmt.Sprint(b[i]["eventId"]) < fmt.Sprint(b[j]["eventId"]) })
	if !reflect.DeepEqual(a, b) {
		t.Fatalf("stored identities/authority/data differ:\nNode=%#v\nGo=%#v", a, b)
	}
}
func ownedPID(t *testing.T, live bool) int {
	t.Helper()
	if !live {
		out, err := exec.Command("node", "-e", "console.log(process.pid)").Output()
		if err != nil {
			t.Fatal(err)
		}
		var pid int
		fmt.Sscan(string(out), &pid)
		return pid
	}
	cmd := exec.Command("node", "-e", "console.log(process.pid);process.stdin.resume()")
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
		t.Fatal("INFRA: owned PID handshake")
	}
	var pid int
	fmt.Sscan(scan.Text(), &pid)
	t.Cleanup(func() {
		in.Close()
		if err := cmd.Wait(); err != nil {
			t.Error(err)
		}
	})
	return pid
}
