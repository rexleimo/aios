package rexprojection_test

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"testing"
	"time"

	r "github.com/rexleimo/aios/packages/aios-native/cmd/aios-native/cli/surfaces/producers/rex-projection"
	native "github.com/rexleimo/aios/packages/aios-native/internal/process"
)

func put(t *testing.T, file string, raw []byte) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(file), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, raw, 0600); err != nil {
		t.Fatal(err)
	}
}
func read(t *testing.T, file string) []byte {
	t.Helper()
	raw, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}
func digest(raw []byte) string { sum := sha256.Sum256(raw); return hex.EncodeToString(sum[:]) }
func snapshot(t *testing.T, root string) map[string]string {
	t.Helper()
	result := map[string]string{}
	err := filepath.WalkDir(root, func(file string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			return nil
		}
		rel, e := filepath.Rel(root, file)
		if e != nil {
			return e
		}
		result[filepath.ToSlash(rel)] = digest(read(t, file))
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return result
}
func fixture(t *testing.T) (r.Service, map[string]string) {
	t.Helper()
	config := os.Getenv("REX_PROJECTION_TEST_CONFIG")
	if config == "" {
		t.Fatal("authenticated independent Rex fixture config missing")
	}
	var runtime r.Runtime
	if err := json.Unmarshal(read(t, config), &runtime); err != nil {
		t.Fatal(err)
	}
	base := t.TempDir()
	install := filepath.Join(base, "runtime")
	runtime.PackageRoot = filepath.Join(install, "rex-harness")
	var original r.Runtime
	if err := json.Unmarshal(read(t, config), &original); err != nil {
		t.Fatal(err)
	}
	if err := os.CopyFS(runtime.PackageRoot, os.DirFS(original.PackageRoot)); err != nil {
		t.Fatal(err)
	}
	roots := map[string]string{"codex": ".codex/skills", "claude": ".claude/skills", "gemini": ".gemini/skills", "opencode": ".opencode/skills", "hermes": ".hermes/skills", "grok": ".grok/skills", "workbuddy": ".workbuddy/skills", "pi": ".agents/skills", "zcode": ".agents/skills", "qoder": ".qoder/skills"}
	manifest, err := json.Marshal(map[string]any{"generatedRoots": roots, "skills": []any{}})
	if err != nil {
		t.Fatal(err)
	}
	put(t, filepath.Join(install, "config/skills-sync-manifest.json"), manifest)
	workspace := filepath.Join(base, "project space 中文")
	if err = os.MkdirAll(workspace, 0700); err != nil {
		t.Fatal(err)
	}
	homes := map[string]string{}
	for id := range roots {
		homes[id] = filepath.Join(base, "home", id)
	}
	return r.Service{Runtime: runtime, InstallRoot: install, Workspace: workspace, Homes: homes, Timeout: 5 * time.Second}, roots
}
func oracle(t *testing.T, s r.Service, client any, scope string) r.Report {
	t.Helper()
	node, root := os.Getenv("LIFECYCLE_ORACLE_NODE"), os.Getenv("INIT_ORACLE_ROOT")
	if node == "" || root == "" {
		t.Fatal("frozen source oracle missing")
	}
	raw, err := json.Marshal(map[string]any{"rootDir": s.InstallRoot, "projectRoot": s.Workspace, "client": client, "scope": scope, "homeMap": s.Homes, "env": map[string]string{}})
	if err != nil {
		t.Fatal(err)
	}
	input := filepath.Join(t.TempDir(), "input.json")
	put(t, input, raw)
	script, err := filepath.Abs("oracle.mjs")
	if err != nil {
		t.Fatal(err)
	}
	var out, stderr bytes.Buffer
	child, err := native.StartOwned(context.Background(), native.Spec{Path: node, Args: []string{script, root, input}, Cwd: s.Workspace, Env: os.Environ()}, nil, &out, &stderr)
	if err != nil {
		t.Fatal(err)
	}
	result, e := child.Wait()
	ce := child.Close()
	if e != nil || ce != nil || result.ChildExit != 0 || !result.InputJoined || !result.ReadersJoined || !result.OwnedTreeGone || result.CleanupError != nil {
		t.Fatalf("source oracle failure %+v %v %v %s", result, e, ce, stderr.String())
	}
	var reply struct {
		Result r.Report
		Error  any
	}
	if err = json.Unmarshal(out.Bytes(), &reply); err != nil {
		t.Fatal(err, out.String())
	}
	if reply.Error != nil {
		t.Fatal(reply.Error)
	}
	return reply.Result
}
func equalReports(t *testing.T, left, right r.Report) {
	t.Helper()
	a, e := json.Marshal(left)
	if e != nil {
		t.Fatal(e)
	}
	b, e := json.Marshal(right)
	if e != nil {
		t.Fatal(e)
	}
	var x, y any
	if e = json.Unmarshal(a, &x); e != nil {
		t.Fatal(e)
	}
	if e = json.Unmarshal(b, &y); e != nil {
		t.Fatal(e)
	}
	ax, _ := json.Marshal(x)
	by, _ := json.Marshal(y)
	if !bytes.Equal(ax, by) {
		t.Fatalf("actual public/source result mismatch:\nGo=%s\nNode=%s", ax, by)
	}
}
