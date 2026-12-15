package rexprojection_test

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"testing"
	"time"

	r "github.com/rexleimo/aios/packages/aios-native/cmd/aios-native/cli/surfaces/producers/rex-projection"
	rex "github.com/rexleimo/aios/packages/aios-native/internal/engineering/rex"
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

func resolveRexPackage(t *testing.T) (string, string) {
	t.Helper()
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("cannot resolve rex-projection test source path")
	}
	checkout := filepath.Clean(filepath.Join(filepath.Dir(file), "../../../../../../../../.."))
	root := rex.ResolveRoot("", checkout)
	if !rex.HasPublicAPI(root) {
		t.Fatalf("external rex-harness public API not found from repository root %q", checkout)
	}
	node, err := exec.LookPath("node")
	if err != nil {
		t.Fatalf("independent Rex Node runtime unavailable: %v", err)
	}
	absNode, err := filepath.Abs(node)
	if err != nil {
		t.Fatal(err)
	}
	resolvedNode, err := filepath.EvalSymlinks(absNode)
	if err == nil {
		absNode = resolvedNode
	}
	return filepath.Join(root, "rex-harness"), absNode
}

func stageAuthenticatedRuntime(t *testing.T, base, sourcePkg, nodeExe string) r.Runtime {
	t.Helper()
	pkgRoot := filepath.Join(base, "runtime", "rex-harness")
	type row struct {
		Relative string `json:"relative"`
		SHA256   string `json:"sha256"`
		Bytes    int64  `json:"bytes"`
	}
	var rows []row
	err := filepath.WalkDir(sourcePkg, func(path string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if d.Name() == ".git" || d.Name() == "node_modules" {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if d.IsDir() || d.Type()&os.ModeSymlink != 0 {
			return nil
		}
		rel, err := filepath.Rel(sourcePkg, path)
		if err != nil {
			return err
		}
		raw, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		dst := filepath.Join(pkgRoot, rel)
		put(t, dst, raw)
		rows = append(rows, row{
			Relative: filepath.ToSlash(rel),
			SHA256:   digest(raw),
			Bytes:    int64(len(raw)),
		})
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	sort.Slice(rows, func(i, j int) bool { return rows[i].Relative < rows[j].Relative })
	manifestBytes, err := json.Marshal(map[string]any{
		"package": "@rexleimo/rex-harness",
		"rows":    rows,
	})
	if err != nil {
		t.Fatal(err)
	}
	manifestPath := filepath.Join(base, "rex-manifest.json")
	put(t, manifestPath, manifestBytes)
	return r.Runtime{
		Executable:       nodeExe,
		ExecutableSHA256: digest(read(t, nodeExe)),
		PackageRoot:      pkgRoot,
		Manifest:         manifestPath,
		ManifestSHA256:   digest(manifestBytes),
	}
}

func fixture(t *testing.T) (r.Service, map[string]string) {
	t.Helper()
	t.Setenv("NODE_OPTIONS", "")
	t.Setenv("NODE_PATH", "")
	sourcePkg, nodeExe := resolveRexPackage(t)
	base, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	install := filepath.Join(base, "runtime")
	rt := stageAuthenticatedRuntime(t, base, sourcePkg, nodeExe)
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
	return r.Service{Runtime: rt, InstallRoot: install, Workspace: workspace, Homes: homes, Timeout: 30 * time.Second}, roots
}
