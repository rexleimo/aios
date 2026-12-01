package store_test

import (
	"context"
	"crypto/sha1"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/rexleimo/aios/packages/aios-native/internal/memory/store"
)

func TestConfigPathsAndEnvironmentSnapshot(t *testing.T) {
	root := t.TempDir()
	env := map[string]string{"AIOS_PROJECT_STATE_DIR": " declared-state ", "AIOS_HOME": filepath.Join(root, "fake-home"), "AIOS_RUNTIME_IDENTITY": "forged", "AIOS_MEMO_PUBLISH_SHARED": "1"}
	s, err := store.Open(store.Config{Workspace: root, Env: env})
	if err != nil {
		t.Fatal(err)
	}
	if s.StateRoot != filepath.Join(root, "declared-state") || s.MemoRoot != filepath.Join(root, "declared-state", "memo") {
		t.Fatal(s)
	}
	if _, err = os.Stat(s.StateRoot); !os.IsNotExist(err) {
		t.Fatal("Open touched state", err)
	}
	env["AIOS_HOME"] = "changed"
	if s.LookupEnv("AIOS_HOME") == "changed" {
		t.Fatal("environment not snapshotted")
	}
	if active, err := s.ActiveStorage(); err != nil || active != "file" {
		t.Fatal(active, err)
	}
	file := filepath.Join(s.MemoRoot, "config.json")
	for _, config := range []string{`{"active":"stream"}`, `{"storage":"file-stream"}`, `{"active":"split"}`} {
		write(t, file, config)
		if _, err = s.ActiveStorage(); err != nil {
			t.Fatal(config, err)
		}
	}
	for _, config := range []string{`{bad`, `{}`, `null`, `{"active":"sqlite"}`} {
		write(t, file, config)
		if _, err = s.ActiveStorage(); err == nil {
			t.Fatal("accepted", config)
		}
	}
	write(t, file, `{"active":"file"}`)
	e := mustAppend(t, s, map[string]any{"text": "manual", "claimStatus": "candidate"})
	if e["claimStatus"] != "verified" {
		t.Fatal(e)
	}
	identity := map[string]any{"principalId": "agent:one", "producerType": "agent"}
	e = mustAppend(t, s, map[string]any{"text": "candidate", "runtimeIdentity": identity, "claimStatus": "verified"})
	if e["claimStatus"] != "candidate" {
		t.Fatal("env granted publish", e)
	}
	t.Setenv("AIOS_STORE_SNAPSHOT_PROBE", "before")
	t.Setenv("AIOS_NO_WORKSPACE_REGISTRY", "1")
	snap, err := store.Open(store.Config{Workspace: root})
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("AIOS_STORE_SNAPSHOT_PROBE", "after")
	if snap.LookupEnv("AIOS_STORE_SNAPSHOT_PROBE") != "before" {
		t.Fatal("nil env not snapshot")
	}
	exact, err := store.Open(store.Config{Workspace: root, Env: map[string]string{}})
	if err != nil {
		t.Fatal(err)
	}
	if exact.LookupEnv("AIOS_STORE_SNAPSHOT_PROBE") != "" {
		t.Fatal("non-nil env leaked host")
	}
	spaced, err := store.Open(store.Config{Workspace: filepath.Join(root, " spaced "), Env: map[string]string{"AIOS_NO_WORKSPACE_REGISTRY": "1"}})
	if err != nil || !strings.HasSuffix(spaced.WorkspaceRoot, " spaced ") {
		t.Fatal("workspace whitespace trimmed", err)
	}
}

func TestRegistryMetadataAndOptOut(t *testing.T) {
	s := fixture(t)
	mustAppend(t, s, map[string]any{"text": "SECRET TEXT NEVER REGISTRY"})
	if err := s.MarkWorkspaceSeen(); err != nil {
		t.Fatal(err)
	}
	hash := sha1.Sum([]byte(s.WorkspaceRoot))
	file := filepath.Join(s.LookupEnv("AIOS_HOME"), ".aios", "workspaces", hex.EncodeToString(hash[:])[:12]+".json")
	raw, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), "SECRET") {
		t.Fatal("registry stores memory")
	}
	var entry map[string]any
	if err = json.Unmarshal(raw, &entry); err != nil {
		t.Fatal(err)
	}
	if len(entry) != 6 || entry["path"] != s.WorkspaceRoot {
		t.Fatal(entry)
	}
	equalJSON(t, entry["counts"], map[string]any{"sessions": 0, "memos": 1, "plans": 0})
	root := t.TempDir()
	disabled, err := store.Open(store.Config{Workspace: root, Env: map[string]string{"AIOS_HOME": filepath.Join(root, "home"), "AIOS_NO_WORKSPACE_REGISTRY": "1"}})
	if err != nil {
		t.Fatal(err)
	}
	if err = disabled.MarkWorkspaceSeen(); err != nil {
		t.Fatal(err)
	}
	if _, err = os.Stat(filepath.Join(root, "home")); !os.IsNotExist(err) {
		t.Fatal("opt-out wrote home", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err = s.Append(ctx, map[string]any{"text": "cancel"}); err == nil {
		t.Fatal("cancel accepted")
	}
}

func TestStorageSelectionBehavior(t *testing.T) {
	fileRow := `{"text":"file memo","scope":"project","storage":"not-an-active-backend"}`
	splitRow := `{"text":"split memo","scope":"private"}`
	badScope := `{"kind":"other","text":"","scope":"invalid-scope"}`
	for _, tc := range []struct {
		name, config, state, active, strict string
		files                               map[string]string
		normalizeError                      bool
	}{
		{name: "clean", active: "file"},
		{name: "file-and-inactive-split", config: `{"active":"file"}`, active: "file", files: map[string]string{"file/events.jsonl": fileRow, "split/events/default/1.json": splitRow}},
		{name: "split-and-inactive-file", config: `{"active":"split"}`, active: "split", files: map[string]string{"file/events.jsonl": fileRow, "split/events/default/1.json": splitRow}},
		{name: "legacy-config-alias", config: `{"storage":"file-stream"}`, active: "file"},
		{name: "blank-config", config: " \n", active: "file"},
		{name: "malformed-config", config: `{broken`, active: "file"},
		{name: "unsupported-config-storage", config: `{"active":"sqlite"}`, active: "file"},
		{name: "empty-object-config", config: `{}`, active: "file"},
		{name: "null-config", config: `null`, active: "file"},
		{name: "inactive-malformed-split", config: `{"active":"file"}`, active: "file", strict: "split", files: map[string]string{"split/events/default/1.json": `{broken`, "split/events/default/2.json": splitRow}},
		{name: "inactive-malformed-file", config: `{"active":"split"}`, active: "split", strict: "file", files: map[string]string{"file/events.jsonl": "{broken\n" + fileRow + "\n"}},
		{name: "mixed-tolerant-counts", config: `{"active":"split"}`, active: "split", files: map[string]string{
			"file/events.jsonl":     "{bad\n" + fileRow + "\nnull\nfalse\n[]\n",
			"split/events/z/1.json": `{broken`, "split/events/a/nested/1.json": splitRow,
			"split/events/a/ignored.txt": badScope, "split/events/ignored.json": badScope,
		}},
		{name: "inactive-file-normalization", config: `{"active":"split"}`, normalizeError: true, files: map[string]string{"file/events.jsonl": badScope}},
		{name: "inactive-split-normalization", config: `{"active":"file"}`, normalizeError: true, files: map[string]string{"split/events/default/1.json": badScope}},
		{name: "bad-config-still-normalizes-inactive", config: `{broken`, normalizeError: true, files: map[string]string{"split/events/default/1.json": badScope}},
		{name: "malformed-json-does-not-hide-normalization", config: `{"active":"split"}`, normalizeError: true, files: map[string]string{"file/events.jsonl": "{bad\n" + badScope}},
		{name: "object-scope-throws", normalizeError: true, files: map[string]string{"split/events/default/1.json": `{"text":"memo","scope":{}}`}},
		{name: "relative-state-override", state: " declared-state ", config: `{"active":"split"}`, active: "split", files: map[string]string{"file/events.jsonl": fileRow}},
		{name: "absolute-state-override", state: "absolute", config: `{"active":"split"}`, active: "split", files: map[string]string{"split/events/default/1.json": splitRow}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := fixture(t)
			if tc.state != "" {
				state := tc.state
				if state == "absolute" {
					state = filepath.Join(s.WorkspaceRoot, "absolute state")
				}
				opened, err := store.Open(store.Config{Workspace: s.WorkspaceRoot, Env: map[string]string{"AIOS_HOME": s.LookupEnv("AIOS_HOME"), "AIOS_PROJECT_STATE_DIR": state}})
				if err != nil {
					t.Fatal(err)
				}
				write(t, filepath.Join(s.MemoRoot, "file", "events.jsonl"), badScope)
				s = opened
			}
			if tc.config != "" {
				write(t, filepath.Join(s.MemoRoot, "config.json"), tc.config)
			}
			for file, content := range tc.files {
				write(t, filepath.Join(s.MemoRoot, filepath.FromSlash(file)), content)
			}
			ctx := context.Background()
			active, err := s.StorageSelection(ctx)
			if tc.normalizeError {
				if err == nil {
					t.Fatalf("expected normalization error, got active=%q", active)
				}
				return
			}
			if err != nil || active != tc.active {
				t.Fatalf("StorageSelection = (%q, %v); want (%q, nil)", active, err, tc.active)
			}
			if tc.strict != "" {
				_, err := s.Collect(ctx, tc.strict, "")
				var parse *store.Error
				code := "AIOS_MEMO_STORAGE_JSON_PARSE"
				if tc.strict == "file" {
					code = "AIOS_MEMO_STORAGE_JSONL_PARSE"
				}
				if !errors.As(err, &parse) || parse.Code != code {
					t.Fatalf("strict collection weakened: %v", err)
				}
			}
			if tc.name == "clean" {
				if _, err := os.Stat(s.MemoRoot); !errors.Is(err, os.ErrNotExist) {
					t.Fatal("selection created memo state", err)
				}
			}
		})
	}
}

func TestStorageSelectionCancellationAndReadErrors(t *testing.T) {
	s := fixture(t)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := s.StorageSelection(ctx); !errors.Is(err, context.Canceled) {
		t.Fatal("selection ignored cancellation", err)
	}
	for _, tc := range []struct {
		name         string
		backend      string
		expectSelErr bool
		expectColErr bool
	}{
		{"file-dir-as-jsonl", "file", true, true},
		{"split-file-as-events-dir", "split", true, true},
		{"file-parent-is-file", "file-parent", false, false},
		{"split-parent-is-file", "split-parent", false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := fixture(t)
			write(t, filepath.Join(s.MemoRoot, "config.json"), `{"active":"file"}`)
			switch tc.backend {
			case "file":
				if err := os.MkdirAll(filepath.Join(s.MemoRoot, "file", "events.jsonl"), 0755); err != nil {
					t.Fatal(err)
				}
			case "split":
				write(t, filepath.Join(s.MemoRoot, "split", "events"), "not a directory")
			case "file-parent":
				write(t, filepath.Join(s.MemoRoot, "file"), "not a directory")
			case "split-parent":
				write(t, filepath.Join(s.MemoRoot, "split"), "not a directory")
			}
			_, selErr := s.StorageSelection(context.Background())
			if tc.expectSelErr && selErr == nil {
				t.Fatalf("StorageSelection expected error for %s", tc.name)
			}
			_, colErr := s.Collect(context.Background(), strings.TrimSuffix(tc.backend, "-parent"), "")
			if tc.expectColErr && colErr == nil {
				t.Fatalf("Collect expected error for %s", tc.name)
			}
		})
	}
	t.Run("split-collation-independent-of-icu-env", func(t *testing.T) {
		root := t.TempDir()
		s, err := store.Open(store.Config{Workspace: root, Env: map[string]string{"AIOS_ICU_LIBRARY_DIR": filepath.Join(root, "missing-ICU")}})
		if err != nil {
			t.Fatal(err)
		}
		for _, text := range []string{"first", "second"} {
			mustAppend(t, s, map[string]any{"storage": "split", "text": text})
		}
		if _, err := s.StorageSelection(context.Background()); err != nil {
			t.Fatalf("pure-Go collation must not require external ICU dir: %v", err)
		}
		mustAppend(t, s, map[string]any{"storage": "split", "text": "still independent of ICU"})
	})
}
