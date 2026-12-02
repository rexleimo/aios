package memo_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
)

func TestActiveSpacePrecedenceAndMalformedState(t *testing.T) {
	h := setup(t)
	for _, tc := range []struct {
		state string
		want  string
	}{
		{"{bad", "pinned default:"},
		{`null`, "pinned default:"},
		{`{"activeSpace":42}`, "pinned default:"},
		{`{"activeSpace":"  Stored Space  "}`, "pinned Stored Space:"},
	} {
		h.write(".aios/context-db/.workspace-memory.json", tc.state)
		if r := h.mustRun("pin", "status"); !strings.Contains(r.Out, tc.want) {
			t.Fatalf("state=%q got %+v, want %q", tc.state, r, tc.want)
		}
	}
	h.write(".aios/context-db/.workspace-memory.json", "{\"activeSpace\":\"bad"+string([]byte{0xe1, 0x80})+"\"}")
	h.mustRun("pin", "status")

	h.write(".aios/context-db/.workspace-memory.json", `{"activeSpace":"  Stored Space  "}`)
	t.Setenv("WORKSPACE_MEMORY_SPACE", " Env Space ")
	h.mustRun("add", "env space", "--no-supersede-hint")
	h.mustRun("pin", "set", "env rule")
	t.Setenv("WORKSPACE_MEMORY_SPACE", "")
	if r := h.mustRun("pin", "status"); !strings.Contains(r.Out, "pinned Stored Space:") {
		t.Fatalf("expected stored space after unsetting env: %+v", r)
	}
	if _, err := os.Stat(filepath.Join(h.root, ".aios/memo/file/pinned/env-space.md")); err != nil {
		t.Fatal(err)
	}
}

func TestTolerantCLIStorageConfigAndLegacyMalformedSequence(t *testing.T) {
	h := setup(t)
	for _, config := range []string{"{malformed", `{"active":"bogus"}`, `null`, `{"storage":"file-stream"}`} {
		h.write(".aios/memo/config.json", config)
		h.mustRun("add", "tolerant config", "--no-supersede-hint")
		h.mustRun("pin", "set", "rule")
		h.mustRun("list")
	}
	dir := ".aios/context-db/sessions/workspace-memory--default/"
	h.write(dir+"state.json", "{malformed")
	h.write(dir+"l2-events.jsonl", `{"seq":"8","kind":"memo","text":"legacy","ts":"2020-01-01T00:00:00.000Z"}`+"\n{bad\n")
	h.mustRun("add", "recovered state", "--no-supersede-hint")
	lines := strings.Split(strings.TrimSpace(read(t, filepath.Join(h.root, dir+"l2-events.jsonl"))), "\n")
	var last map[string]any
	if err := text16.Unmarshal([]byte(lines[len(lines)-1]), &last); err != nil {
		t.Fatal(err)
	}
	requireEqual(t, last["seq"], float64(9))
}

func TestConfiguredStateRootAndEnvironmentSelection(t *testing.T) {
	h := setup(t)
	t.Setenv("AIOS_PROJECT_STATE_DIR", "custom-state")
	h.mustRun("use", "Overridden")
	h.mustRun("add", "state override", "--no-supersede-hint")
	h.mustRun("pin", "set", "rule")
	h.mustRun("checkpoint", "default rule")
	h.mustRun("space", "list")
	h.mustRun("list")
	if _, err := os.Stat(filepath.Join(h.root, "custom-state/memo/file/events.jsonl")); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(h.root, ".aios")); !os.IsNotExist(err) {
		t.Fatalf("default state unexpectedly written %v", err)
	}
	t.Setenv("AIOS_PROJECT_STATE_DIR", "~/shared-state")
	h.mustRun("pin", "set", "home override")
	if _, err := os.Stat(filepath.Join(h.home, "shared-state/memo/file/pinned/default.md")); err != nil {
		t.Fatal(err)
	}
}

func TestLegacyNullStatePreservesAppendThenMirrorFailure(t *testing.T) {
	h := setup(t)
	h.mustRun("add", "initialize legacy session", "--no-supersede-hint")
	dir := ".aios/context-db/sessions/workspace-memory--default/"
	h.write(dir+"state.json", "null\n")
	r := h.run("add", "canonical and legacy append precede state failure", "--no-supersede-hint")
	if r.Exit != 1 || r.Out != "" || !strings.Contains(r.Err, "Cannot read properties of null (reading 'lastCheckpointAt')") {
		t.Fatal(r)
	}
	if len(rows(t, filepath.Join(h.root, ".aios/memo/file/events.jsonl"))) != 2 || len(rows(t, filepath.Join(h.root, dir+"l2-events.jsonl"))) != 2 {
		t.Fatal("append-before-mirror-error behavior changed")
	}
}

func TestMalformedConfigCheckpointRemainsStrict(t *testing.T) {
	h := setup(t)
	for _, config := range []string{`{"active":"unsupported"}`, "{bad", `null`, "{\n  \"😀\":1,\n  bad\n}"} {
		h.write(".aios/memo/config.json", config)
		r := h.run("checkpoint", "strict storage")
		if r.Exit != 1 || !strings.Contains(r.Err, "Invalid memo storage config at") {
			t.Fatal(r)
		}
	}
	if _, err := os.Stat(filepath.Join(h.root, ".aios/memo/file/pinned/default.md")); !os.IsNotExist(err) {
		t.Fatal("checkpoint silently chose tolerant config")
	}
}

func TestMalformedSelectedCanonicalReadError(t *testing.T) {
	h := setup(t)
	h.write(".aios/memo/file/events.jsonl", "{bad\n")
	for _, args := range [][]string{{"list"}, {"add", "strict canonical append", "--no-supersede-hint"}} {
		r := h.run(args...)
		if r.Exit != 1 || r.ErrorCode != "AIOS_MEMO_STORAGE_JSONL_PARSE" {
			t.Fatalf("canonical corruption diagnostic lost: %+v", r)
		}
	}
	t.Run("split", func(t *testing.T) {
		q := setup(t)
		q.write(".aios/memo/config.json", `{"active":"split"}`)
		q.write(".aios/memo/split/events/default/000000000001.json", "{\n  \"😀\":1,\n  bad\n}")
		for _, args := range [][]string{{"list"}, {"add", "strict canonical supersede read", "--supersedes", "missing", "--no-supersede-hint"}} {
			r := q.run(args...)
			if r.Exit != 1 || r.ErrorCode != "AIOS_MEMO_STORAGE_JSON_PARSE" {
				t.Fatalf("split corruption diagnostic lost: %+v", r)
			}
		}
	})
}

func TestStorageStatusValidatesInactiveStoreBeforeWrites(t *testing.T) {
	for _, active := range []string{"file", "split"} {
		t.Run(active, func(t *testing.T) {
			h := setup(t)
			h.write(".aios/memo/config.json", `{"active":"`+active+`"}`)
			bad := `{"kind":"memo","text":"invalid scope in inactive store","scope":"invalid"}`
			inactive := ".aios/memo/split/events/default/000000000001.json"
			if active == "split" {
				inactive = ".aios/memo/file/events.jsonl"
			}
			h.write(inactive, bad+"\n")
			h.mustRun("--help")
			h.mustRun("use", "default")
			h.mustRun("space", "list")
			for _, args := range [][]string{
				{"add", "must not append", "--no-supersede-hint"},
				{"pin", "set", "must not replace"},
				{"pin", "show"},
				{"pin", "unknown", "text"},
				{"list"},
			} {
				r := h.run(args...)
				if r.Exit != 1 || !strings.Contains(r.Err, "memo scope must be one of") {
					t.Fatalf("status did not reject inactive canonical normalization: %+v", r)
				}
			}
			if _, err := os.Stat(filepath.Join(h.root, ".aios/memo", active, "pinned/default.md")); !os.IsNotExist(err) {
				t.Fatalf("status failure wrote pinned file: %v", err)
			}
			r := h.run("add", strings.Repeat("x", 1401))
			if r.Exit != 1 || !strings.Contains(r.Err, "memo entry exceeds capacity") {
				t.Fatal(r)
			}
			if pr := h.run("pin", "set", strings.Repeat("x", 5001)); pr.Exit != 1 || !strings.Contains(pr.Err, "memo scope must be one of") {
				t.Fatalf("expected status check before pin capacity: %+v", pr)
			}
			h.mustRun("checkpoint", "bypasses inactive-store status counting")
			h.write(inactive, "{partially written\n")
			h.mustRun("pin", "set", "malformed inactive store tolerated")
			h.mustRun("add", "valid selected store write", "--no-supersede-hint")
		})
	}
}
