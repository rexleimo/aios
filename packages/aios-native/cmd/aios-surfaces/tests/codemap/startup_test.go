package codemap_test

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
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

	v "github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/application/configuration/values"
	"github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/entry"
	native "github.com/rexleimo/aios/packages/aios-native/internal/process"
)

func TestMain(m *testing.M) {
	if native.Worker() {
		return
	}
	if os.Getenv("AIOS_CODEMAP_FIXTURE_TOOL") == "1" {
		args := os.Args[1:]
		if len(args) == 2 && args[0] == "code-review-graph" && args[1] == "--version" {
			if os.Getenv("AIOS_CODEMAP_FIXTURE_MODE") == "version-fails" {
				os.Exit(7)
			}
			fmt.Println("code-review-graph fixture-1")
			os.Exit(0)
		}
		if len(args) == 2 && args[0] == "code-review-graph" && args[1] == "build" {
			if os.Getenv("AIOS_CODEMAP_FIXTURE_MODE") == "build-fails" {
				os.Exit(9)
			}
			if os.Getenv("AIOS_CODEMAP_FIXTURE_MODE") != "post-missing" {
				if err := os.MkdirAll(".code-review-graph", 0755); err != nil {
					os.Exit(10)
				}
				if err := os.WriteFile(filepath.Join(".code-review-graph", "graph.db"), []byte("fixture graph bytes\n"), 0600); err != nil {
					os.Exit(11)
				}
			}
			os.Exit(0)
		}
		os.Exit(12)
	}
	os.Exit(m.Run())
}

type binding struct {
	OriginalRoot, Node, EvidenceDir, SourceCohort string
	Sources                                       []struct{ Path, SHA256 string }
}

func read(t *testing.T, file string) []byte {
	t.Helper()
	raw, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}
func put(t *testing.T, file string, raw []byte) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(file), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, raw, 0600); err != nil {
		t.Fatal(err)
	}
}
func envList(env map[string]string) []string {
	keys := []string{}
	for key := range env {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	result := []string{}
	for _, key := range keys {
		result = append(result, key+"="+env[key])
	}
	return result
}

type treeEntry struct{ Path, Kind, SHA256 string }

func tree(t *testing.T, root string, start, end int64) []treeEntry {
	t.Helper()
	rows := []treeEntry{}
	err := filepath.WalkDir(root, func(file string, entry os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if file == root {
			return nil
		}
		ref := filepath.ToSlash(strings.TrimPrefix(file, root+string(filepath.Separator)))
		if entry.IsDir() {
			rows = append(rows, treeEntry{Path: ref, Kind: "directory"})
			return nil
		}
		raw := read(t, file)
		if strings.Contains(ref, ".aios-config-backups/") {
			sum := sha256.Sum256(raw)
			ref = filepath.ToSlash(filepath.Join(filepath.Dir(ref), "backup-"+hex.EncodeToString(sum[:])))
		}
		if ref == "workspace/.aios/codemap.json" {
			document, err := v.Parse(raw)
			if err != nil {
				t.Fatal(err)
			}
			if value := document.Get("installedAt"); value != nil {
				stamp := value.Text
				parsed, err := time.Parse(time.RFC3339, stamp)
				if err != nil || parsed.UnixMilli() < start || parsed.UnixMilli() > end {
					t.Fatalf("Timestamp not bound to invocation: %q %d..%d", stamp, start, end)
				}
				document.Set("installedAt", v.NewString("@CAPTURED_INVOCATION_TIME@"))
				raw, err = document.Encode("  ", false)
				if err != nil {
					t.Fatal(err)
				}
			}
		}
		sum := sha256.Sum256(raw)
		rows = append(rows, treeEntry{Path: ref, Kind: "file", SHA256: hex.EncodeToString(sum[:])})
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	sort.Slice(rows, func(i, j int) bool { return rows[i].Path < rows[j].Path })
	return rows
}

func TestActualOriginalCodemapStartup(t *testing.T) {
	var original binding
	if err := json.Unmarshal(read(t, "testdata/original-binding.json"), &original); err != nil {
		t.Fatal(err)
	}
	for _, source := range original.Sources {
		sum := sha256.Sum256(read(t, source.Path))
		if hex.EncodeToString(sum[:]) != source.SHA256 {
			t.Fatal("Original source drift: " + source.Path)
		}
	}
	tools := t.TempDir()
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	suffix := ""
	if runtime.GOOS == "windows" {
		suffix = ".exe"
	}
	uvx := filepath.Join(tools, "uvx"+suffix)
	put(t, uvx, read(t, self))
	if err := os.Chmod(uvx, 0755); err != nil {
		t.Fatal(err)
	}
	uv := filepath.Join(tools, "uv"+suffix)
	if err := os.Link(uvx, uv); err != nil {
		put(t, uv, read(t, self))
		if err := os.Chmod(uv, 0755); err != nil {
			t.Fatal(err)
		}
	}
	for _, mode := range []string{"disabled-0", "disabled-false", "disabled-no", "disabled-off", "disabled-disabled", "ready", "ready-stale", "missing-uv", "missing-uvx", "version-fails", "build-fails", "post-missing", "install-success", "skills-missing-manifest", "skills-install", "skills-reused", "skills-adopt", "skills-update", "skills-unmanaged", "skills-muted", "skills-orphan", "skills-legacy", "skills-replaceable"} {
		t.Run(mode, func(t *testing.T) {
			box := t.TempDir()
			nodeRoot, goRoot := filepath.Join(box, "node"), filepath.Join(box, "go")
			for _, root := range []string{nodeRoot, goRoot} {
				if err := os.MkdirAll(filepath.Join(root, "workspace"), 0755); err != nil {
					t.Fatal(err)
				}
				if mode == "ready" || mode == "ready-stale" {
					put(t, filepath.Join(root, "workspace", ".aios", "codemap.json"), []byte("{\"stale\":true}\n"))
					put(t, filepath.Join(root, "workspace", ".code-review-graph", "graph.db"), []byte("old graph\n"))
					if mode == "ready-stale" {
						old := time.Date(2000, 1, 1, 0, 0, 0, 0, time.UTC)
						if err := os.Chtimes(filepath.Join(root, "workspace", ".code-review-graph", "graph.db"), old, old); err != nil {
							t.Fatal(err)
						}
					}
				}
			}
			makeEnv := func(root string) map[string]string {
				env := map[string]string{"HOME": filepath.Join(root, "home"), "USERPROFILE": filepath.Join(root, "home"), "AIOS_HOME": filepath.Join(root, "state"), "AIOS_CODEMAP_FIXTURE_TOOL": "1", "AIOS_CODEMAP_FIXTURE_MODE": mode}
				for _, key := range []string{"SystemRoot", "WINDIR", "COMSPEC", "PATHEXT"} {
					if value := os.Getenv(key); value != "" {
						env[key] = value
					}
				}
				pathValue := tools
				if runtime.GOOS == "windows" {
					pathValue += ";" + filepath.Join(os.Getenv("SystemRoot"), "System32")
				} else {
					pathValue += ":/usr/bin:/bin"
				}
				if mode == "missing-uv" {
					pathValue = filepath.Join(root, "empty-path")
				}
				if mode == "missing-uvx" {
					only := filepath.Join(root, "only-uv")
					put(t, filepath.Join(only, "uv"+suffix), read(t, uv))
					if err := os.Chmod(filepath.Join(only, "uv"+suffix), 0755); err != nil {
						t.Fatal(err)
					}
					pathValue = only
				}
				env["PATH"] = pathValue
				if strings.HasPrefix(mode, "disabled-") {
					env["AIOS_CODEMAP_AUTO_INSTALL"] = strings.TrimPrefix(mode, "disabled-")
				}
				return env
			}
			prepareSkills(t, nodeRoot, mode)
			prepareSkills(t, goRoot, mode)
			nodeEnv, goEnv := makeEnv(nodeRoot), makeEnv(goRoot)
			inputFile, outputFile := filepath.Join(box, "node-input.json"), filepath.Join(box, "node-output.json")
			request := map[string]string{"originalRoot": original.OriginalRoot, "workspace": filepath.Join(nodeRoot, "workspace"), "rootDir": filepath.Join(nodeRoot, "install"), "output": outputFile}
			input, err := json.Marshal(request)
			if err != nil {
				t.Fatal(err)
			}
			put(t, inputFile, input)
			ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
			defer cancel()
			command := exec.CommandContext(ctx, original.Node, "testdata/original-startup.mjs", inputFile)
			command.Env = envList(nodeEnv)
			command.Dir, err = os.Getwd()
			if err != nil {
				t.Fatal(err)
			}
			var nodeOut, nodeErr bytes.Buffer
			command.Stdout = &nodeOut
			command.Stderr = &nodeErr
			if err = command.Run(); err != nil {
				t.Fatalf("Original process failed: %v %s %s", err, nodeOut.Bytes(), nodeErr.Bytes())
			}
			var expected struct {
				Result struct{ Status, ProjectRoot, Reason string }
				Logs   []string
				Span   struct{ Start, End int64 }
			}
			if err = json.Unmarshal(read(t, outputFile), &expected); err != nil {
				t.Fatal(err)
			}
			var logs bytes.Buffer
			owner, err := entry.NewCodemapStartup(entry.CodemapOptions{RootDir: filepath.Join(goRoot, "install"), CWD: filepath.Join(goRoot, "workspace"), HomeDir: filepath.Join(goRoot, "home"), Env: goEnv, IO: &logs})
			if err != nil {
				t.Fatal(err)
			}
			start := time.Now().UnixMilli()
			actual := owner.Ensure(ctx, filepath.Join(goRoot, "workspace"))
			end := time.Now().UnixMilli()
			if actual.Status != expected.Result.Status || actual.Reason != expected.Result.Reason || actual.ProjectRoot != filepath.Join(goRoot, "workspace") {
				t.Fatalf("Original startup result mismatch: want %+v; got %+v; logs %s", expected.Result, actual, logs.String())
			}
			for _, process := range actual.Processes {
				if !process.ReadersJoined || !process.InputJoined || !process.OwnedTreeGone {
					t.Fatalf("Actual process unsettled: %+v", process)
				}
			}
			normalizedLogs := strings.ReplaceAll(logs.String(), goRoot, "@CASE_ROOT@")
			wantedLogs := strings.ReplaceAll(strings.Join(expected.Logs, "\n"), nodeRoot, "@CASE_ROOT@")
			if strings.TrimSuffix(normalizedLogs, "\n") != wantedLogs {
				t.Fatalf("Original logs mismatch\nwant %s\ngot %s", wantedLogs, normalizedLogs)
			}
			goTree, nodeTree := tree(t, goRoot, start, end), tree(t, nodeRoot, expected.Span.Start, expected.Span.End)
			if !reflect.DeepEqual(goTree, nodeTree) {
				t.Fatalf("Original full poststate mismatch\nwant %+v\ngot %+v", nodeTree, goTree)
			}
			if mode == "missing-uv" {
				owner.IO = nil
				if err := owner.EnsureCodemap(ctx, filepath.Join(goRoot, "workspace")); err != nil {
					t.Fatal("Startup wrapper blocked execution", err)
				}
			}
			record := map[string]any{"mode": mode, "sourceCohort": original.SourceCohort, "original": json.RawMessage(read(t, outputFile)), "go": actual, "goLogs": logs.String(), "nodePID": command.Process.Pid, "nodeExit": command.ProcessState.ExitCode(), "nodeReadersJoined": true, "nodeStdout": nodeOut.String(), "nodeStderr": nodeErr.String(), "poststateExact": true, "rootWrites": false}
			raw, err := json.MarshalIndent(record, "", "  ")
			if err != nil {
				t.Fatal(err)
			}
			if original.EvidenceDir != "" {
				file := filepath.Join(original.EvidenceDir, fmt.Sprintf("codemap-startup-%s-%d.json", mode, time.Now().UnixNano()))
				if err = os.WriteFile(file, append(raw, '\n'), 0600); err != nil {
					t.Fatal(err)
				}
			}
			t.Logf("ORIGINAL pid=%d exit=%d readers joined; Go %s actual owned processes=%d; exact poststate", command.Process.Pid, command.ProcessState.ExitCode(), actual.Status, len(actual.Processes))
		})
	}
}
