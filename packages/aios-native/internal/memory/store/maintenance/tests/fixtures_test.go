// GREEN-only draft: accepted maintenance APIs must exist before compilation.
package maintenance_test

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/rexleimo/aios/packages/aios-native/internal/memory/store"
	m "github.com/rexleimo/aios/packages/aios-native/internal/memory/store/maintenance"
	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
)

func validBuiltAt(t *testing.T, expected any, actual string) {
	t.Helper()
	source, ok := expected.(string)
	if !ok {
		t.Fatal("source timestamp absent")
	}
	for _, stamp := range []string{source, actual} {
		parsed, e := time.Parse("2006-01-02T15:04:05.000Z", stamp)
		if e != nil || parsed.Format("2006-01-02T15:04:05.000Z") != stamp || time.Since(parsed) > time.Minute || time.Until(parsed) > time.Minute {
			t.Fatalf("invalid generated timestamp %q", stamp)
		}
	}
}

type servicePair struct {
	t                  *testing.T
	node, native, repo string
	s                  *store.Store
}

func serviceFixture(t *testing.T) *servicePair {
	t.Helper()
	base := t.TempDir()
	_, file, _, _ := runtime.Caller(0)
	repo := filepath.Dir(file)
	for {
		if _, e := os.Stat(filepath.Join(repo, "scripts/lib/memory/memo/storage.mjs")); e == nil {
			break
		}
		up := filepath.Dir(repo)
		if up == repo {
			t.Fatal("INFRA: source root missing")
		}
		repo = up
	}
	t.Setenv("AIOS_NO_WORKSPACE_REGISTRY", "1")
	t.Setenv("AIOS_PROJECT_STATE_DIR", "")
	t.Setenv("AIOS_HOME", filepath.Join(base, "home"))
	platform := "linux-x64"
	if runtime.GOOS == "windows" {
		platform = "win32-x64"
	}
	t.Setenv("AIOS_ICU_LIBRARY_DIR", filepath.Join(repo, "dist/native/icu", platform))
	p := &servicePair{t: t, node: filepath.Join(base, "node"), native: filepath.Join(base, "native"), repo: repo}
	for _, d := range []string{p.node, p.native} {
		if e := os.MkdirAll(d, 0755); e != nil {
			t.Fatal(e)
		}
	}
	var e error
	p.s, e = store.Open(store.Config{Workspace: p.native})
	if e != nil {
		t.Fatal(e)
	}
	return p
}
func put(t *testing.T, file, text string) {
	t.Helper()
	if e := os.MkdirAll(filepath.Dir(file), 0755); e != nil {
		t.Fatal(e)
	}
	if e := os.WriteFile(file, []byte(text), 0644); e != nil {
		t.Fatal(e)
	}
}
func (p *servicePair) put(relative, text string) {
	for _, w := range []string{p.node, p.native} {
		put(p.t, filepath.Join(w, filepath.FromSlash(relative)), text)
	}
}
func (p *servicePair) oracle(action string, options map[string]any) map[string]any {
	p.t.Helper()
	input, _ := json.Marshal(map[string]any{"service": action, "workspace": p.node, "options": options})
	cmd := exec.Command("node", filepath.Join(p.repo, "packages/aios-native/cmd/aios-native/cli/knowledge/tests/storage/oracle.mjs"))
	cmd.Stdin = bytes.NewReader(input)
	out, e := cmd.CombinedOutput()
	if e != nil {
		p.t.Fatalf("INFRA: independent service oracle %v %s", e, out)
	}
	var result map[string]any
	if e := text16.Unmarshal(out, &result); e != nil {
		p.t.Fatal(e)
	}
	return result
}
func decode(t *testing.T, value any, root string) any {
	t.Helper()
	raw, e := text16.Marshal(value)
	if e != nil {
		t.Fatal(e)
	}
	if root != "" {
		raw = bytes.ReplaceAll(raw, []byte(strings.ReplaceAll(root, "\\", "\\\\")), []byte("<workspace>"))
	}
	var out any
	if e = text16.Unmarshal(raw, &out); e != nil {
		t.Fatal(e)
	}
	return out
}
func (p *servicePair) equal(expected map[string]any, actual any, err error) {
	p.t.Helper()
	if expected["failure"] != nil {
		if err == nil {
			p.t.Fatal("expected ordinary thrown diagnostic")
		}
		return
	}
	if err != nil {
		p.t.Fatal(err)
	}
	want, got := decode(p.t, expected["value"], p.node), decode(p.t, actual, p.native)
	if !reflect.DeepEqual(want, got) {
		p.t.Fatalf("full DTO differs Node=%#v Go=%#v", want, got)
	}
}
func (p *servicePair) seed(storage string) {
	p.put(".aios/memo/config.json", `{"active":"`+storage+`"}`)
	row := `{"eventId":"stored:one","text":"fact","space":"default","seq":7,"ts":"2026-01-01Z","role":"assistant","claimStatus":"candidate","provenance":{"trust":"runtime_attested","producerType":"agent","runId":"keep"},"turn":{"opaque":true},"legacy":{"opaque":true}}`
	if storage == "file" {
		p.put(".aios/memo/file/events.jsonl", row+"\n")
	} else {
		p.put(".aios/memo/split/events/default/7.json", row)
	}
	p.put(".aios/memo/"+storage+"/pinned/default.md", " \t\n")
}
func (p *servicePair) rebuild(storage string) {
	p.t.Helper()
	expected := p.oracle("rebuild", map[string]any{"storage": storage})
	actual, e := m.Rebuild(context.Background(), p.s, storage)
	if expected["failure"] != nil || e != nil {
		p.t.Fatalf("rebuild setup Node=%v Go=%v", expected, e)
	}
	_ = actual
}
func snapshot(t *testing.T, dir string) map[string]string {
	t.Helper()
	out := map[string]string{}
	e := filepath.WalkDir(dir, func(f string, d os.DirEntry, e error) error {
		if os.IsNotExist(e) {
			return nil
		}
		if e != nil {
			return e
		}
		if !d.IsDir() {
			b, e := os.ReadFile(f)
			if e != nil {
				return e
			}
			r, _ := filepath.Rel(dir, f)
			out[filepath.ToSlash(r)] = string(b)
		}
		return nil
	})
	if e != nil {
		t.Fatal(e)
	}
	return out
}
