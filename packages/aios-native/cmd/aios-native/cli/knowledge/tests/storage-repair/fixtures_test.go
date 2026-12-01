package repair_test

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/rexleimo/aios/packages/aios-native/cmd/aios-native/cli/knowledge/memo"
)

type scenario struct {
	ErrorPath                                                           string
	ID, Finding, Kind, Root, Target, Config, Guard, Permission, Outcome string
	WindowsOutcome                                                      string
	Args                                                                []string
}
type response struct {
	Out       string `json:"out"`
	Err       string `json:"err"`
	Exit      int    `json:"exit"`
	ErrorCode string `json:"errorCode"`
}
type entry struct{ Path, Kind, SHA256 string }

const configPath = ".aios/memo/config.json"
const lockPath = ".aios/memo/.locks/odd name.lock"
const lockBytes = "{\"pid\":1e100,\"acquiredAt\":\"2026-01-01Z\",\"opaque\":\"preserve raw bytes\"}\n"

func repository(t *testing.T) string {
	t.Helper()
	_, here, _, _ := runtime.Caller(0)
	for dir := filepath.Dir(here); ; dir = filepath.Dir(dir) {
		if _, err := os.Stat(filepath.Join(dir, "scripts/lib/memory/memo/storage.mjs")); err == nil {
			return dir
		}
		if filepath.Dir(dir) == dir {
			t.Fatal("INFRA: repository source missing")
		}
	}
}
func put(t *testing.T, root, relative, text string) {
	t.Helper()
	file := filepath.Join(root, filepath.FromSlash(relative))
	if err := os.MkdirAll(filepath.Dir(file), 0755); err != nil {
		t.Fatal("INFRA: seed: ", err)
	}
	if err := os.WriteFile(file, []byte(text), 0644); err != nil {
		t.Fatal("INFRA: seed: ", err)
	}
}
func mkdir(t *testing.T, root, relative string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Join(root, filepath.FromSlash(relative)), 0755); err != nil {
		t.Fatal("INFRA: seed: ", err)
	}
}
func snapshot(t *testing.T, root string) []entry {
	t.Helper()
	entries := []entry{}
	err := filepath.WalkDir(root, func(file string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if file == root {
			return nil
		}
		rel, err := filepath.Rel(root, file)
		if err != nil {
			return err
		}
		e := entry{Path: filepath.ToSlash(rel), Kind: "directory"}
		if !d.IsDir() {
			if !d.Type().IsRegular() {
				return fmt.Errorf("unexpected fixture kind: %s", file)
			}
			raw, err := os.ReadFile(file)
			if err != nil {
				return err
			}
			e.Kind, e.SHA256 = "file", fmt.Sprintf("%x", sha256.Sum256(raw))
		}
		entries = append(entries, e)
		return nil
	})
	if err != nil {
		t.Fatal("INFRA: snapshot: ", err)
	}
	sort.Slice(entries, func(i, j int) bool { return entries[i].Path < entries[j].Path })
	return entries
}
func seed(t *testing.T, root string, c scenario) {
	t.Helper()
	if c.Config != "missing" {
		put(t, root, configPath, "{\"active\":\"file\",\"opaque\":\"preserve config bytes\"}\n")
	}
	put(t, root, ".aios/memo/file/.source-sentinel", "source sentinel\n")
	switch c.Kind {
	case "legacy-file":
		put(t, root, c.Root, "not a directory\x00\n")
		if strings.HasPrefix(c.Root, "memory/") {
			put(t, root, ".aios/context-db/sessions/workspace-memory--prior/l2-events.jsonl", "{\"kind\":\"memo\",\"eventId\":\"legacy-preserve\",\"text\":\"pending\",\"ts\":\"2026-01-01Z\",\"seq\":1}\n")
		}
	case "legacy-ancestor":
		put(t, root, strings.TrimSuffix(c.Root, "/sessions"), "blocked ancestor\n")
	case "legacy-empty":
		mkdir(t, root, ".aios/context-db/sessions")
		mkdir(t, root, "memory/context-db/sessions")
	case "legacy-missing", "locks-missing":
	case "locks-empty":
		mkdir(t, root, ".aios/memo/.locks")
	case "locks-file":
		put(t, root, ".aios/memo/.locks", "not a directory\x00\n")
	case "guard", "quarantine", "permission-guard":
		put(t, root, lockPath, lockBytes)
		if c.Guard == "file" {
			put(t, root, lockPath+".repair", "foreign guard raw bytes\n")
		}
		if c.Guard == "directory" {
			mkdir(t, root, lockPath+".repair")
			put(t, root, lockPath+".repair/foreign", "foreign marker\x00\n")
		}
		if c.Kind == "quarantine" {
			put(t, root, ".aios/memo/.locks/.quarantine", "quarantine obstruction\n")
		}
	case "permission-legacy":
		mkdir(t, root, c.Root)
	case "permission-locks":
		mkdir(t, root, ".aios/memo/.locks")
	default:
		t.Fatal("INFRA: unknown frozen scenario: ", c.Kind)
	}
}
func nativeCall(t *testing.T, root string, args []string) response {
	t.Helper()
	var out, diagnostic bytes.Buffer
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	err := memo.Run(ctx, args, memo.Config{WorkspaceRoot: root, Output: &out, Error: &diagnostic})
	r := response{Out: out.String(), Err: diagnostic.String()}
	if err != nil {
		typed, ok := err.(*memo.Error)
		if !ok {
			t.Fatalf("untyped public failure: %T %v", err, err)
		}
		r.Exit, r.ErrorCode = typed.ExitCode(), typed.Code
		if typed.Error() != "" {
			r.Err += typed.Error() + "\n"
		}
		if r.Exit != 1 {
			t.Errorf("typed error exit = %d", r.Exit)
		}
	}
	return r
}
func external(t *testing.T, exe string, argv []string, root, input string, oracle bool) response {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, exe, argv...)
	cmd.Dir = root
	cmd.Stdin = strings.NewReader(input)
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	err := cmd.Run()
	if ctx.Err() != nil {
		t.Fatal("INFRA: process deadline: ", ctx.Err())
	}
	status := 0
	if err != nil {
		if e, ok := err.(*exec.ExitError); ok {
			status = e.ExitCode()
		} else {
			t.Fatal("INFRA: process launch: ", err)
		}
	}
	if oracle {
		if status != 0 || stderr.Len() != 0 {
			t.Fatalf("INFRA: Node oracle: %d %s", status, stderr.String())
		}
		var r response
		if err := json.Unmarshal(stdout.Bytes(), &r); err != nil {
			t.Fatal("INFRA: oracle JSON: ", err)
		}
		return r
	}
	return response{Out: stdout.String(), Err: stderr.String(), Exit: status}
}
func normalized(r response, root string) response {
	r.Out, r.Err = strings.ReplaceAll(r.Out, root, "<workspace>"), strings.ReplaceAll(r.Err, root, "<workspace>")
	r.ErrorCode = ""
	return r
}
