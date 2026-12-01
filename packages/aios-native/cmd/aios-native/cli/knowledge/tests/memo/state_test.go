package memo_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
)

func TestActiveSpacePrecedenceAndMalformedState(t *testing.T) {
	p := setup(t)
	for _, state := range []string{"{bad", `null`, `{"activeSpace":42}`, `{"activeSpace":"  Stored Space  "}`} {
		p.write(".aios/context-db/.workspace-memory.json", state)
		p.run("pin", "status")
	}
	p.write(".aios/context-db/.workspace-memory.json", "{\"activeSpace\":\"bad"+string([]byte{0xe1, 0x80})+"\"}")
	p.run("pin", "status")
	p.write(".aios/context-db/.workspace-memory.json", `{"activeSpace":"  Stored Space  "}`)
	t.Setenv("WORKSPACE_MEMORY_SPACE", " Env Space ")
	p.run("add", "env space", "--no-supersede-hint")
	p.run("pin", "set", "env rule")
	t.Setenv("WORKSPACE_MEMORY_SPACE", "")
	p.run("pin", "status")
	if _, err := os.Stat(filepath.Join(p.goRoot, ".aios/memo/file/pinned/env-space.md")); err != nil {
		t.Fatal(err)
	}
}

func TestTolerantCLIStorageConfigAndLegacyMalformedSequence(t *testing.T) {
	p := setup(t)
	for _, config := range []string{"{malformed", `{"active":"bogus"}`, `null`, `{"storage":"file-stream"}`} {
		p.write(".aios/memo/config.json", config)
		p.run("add", "tolerant config", "--no-supersede-hint")
		p.run("pin", "set", "rule")
		p.run("list")
	}
	dir := ".aios/context-db/sessions/workspace-memory--default/"
	p.write(dir+"state.json", "{malformed")
	p.write(dir+"l2-events.jsonl", `{"seq":"8","kind":"memo","text":"legacy","ts":"2020-01-01T00:00:00.000Z"}`+"\n{bad\n")
	p.run("add", "recovered state", "--no-supersede-hint")
	lines := strings.Split(strings.TrimSpace(read(t, filepath.Join(p.goRoot, dir+"l2-events.jsonl"))), "\n")
	var last map[string]any
	if err := text16.Unmarshal([]byte(lines[len(lines)-1]), &last); err != nil {
		t.Fatal(err)
	}
	requireEqual(t, last["seq"], float64(9))
}

func TestConfiguredStateRootAndEnvironmentSelection(t *testing.T) {
	p := setup(t)
	t.Setenv("AIOS_PROJECT_STATE_DIR", "custom-state")
	p.run("use", "Overridden")
	p.run("add", "state override", "--no-supersede-hint")
	p.run("pin", "set", "rule")
	p.run("checkpoint", "default rule")
	p.run("space", "list")
	p.run("list")
	if _, err := os.Stat(filepath.Join(p.goRoot, "custom-state/memo/file/events.jsonl")); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(p.goRoot, ".aios")); !os.IsNotExist(err) {
		t.Fatalf("default state unexpectedly written %v", err)
	}
	t.Setenv("AIOS_PROJECT_STATE_DIR", "~/shared-state")
	p.run("pin", "set", "home override")
	if _, err := os.Stat(filepath.Join(p.home, "shared-state/memo/file/pinned/default.md")); err != nil {
		t.Fatal(err)
	}
}

func TestLegacyNullStatePreservesAppendThenMirrorFailure(t *testing.T) {
	p := setup(t)
	p.run("add", "initialize legacy session", "--no-supersede-hint")
	dir := ".aios/context-db/sessions/workspace-memory--default/"
	p.write(dir+"state.json", "null\n")
	r := p.run("add", "canonical and legacy append precede state failure", "--no-supersede-hint")
	if r.Exit != 1 || r.Out != "" || !strings.Contains(r.Err, "Cannot read properties of null (reading 'lastCheckpointAt')") {
		t.Fatal(r)
	}
	for _, root := range []string{p.node, p.goRoot} {
		if len(rows(t, filepath.Join(root, ".aios/memo/file/events.jsonl"))) != 2 || len(rows(t, filepath.Join(root, dir+"l2-events.jsonl"))) != 2 {
			t.Fatal("source append-before-mirror-error behavior changed")
		}
	}
}

func TestMalformedConfigCheckpointRemainsStrict(t *testing.T) {
	p := setup(t)
	for _, config := range []string{`{"active":"unsupported"}`, "{bad", `null`, "{\n  \"😀\":1,\n  bad\n}"} {
		p.write(".aios/memo/config.json", config)
		r := p.run("checkpoint", "strict storage")
		if r.Exit != 1 || !strings.Contains(r.Err, "Invalid memo storage config at") {
			t.Fatal(r)
		}
	}
	if _, err := os.Stat(filepath.Join(p.goRoot, ".aios/memo/file/pinned/default.md")); !os.IsNotExist(err) {
		t.Fatal("checkpoint silently chose tolerant config")
	}
}

func TestMalformedSelectedCanonicalReadError(t *testing.T) {
	p := setup(t)
	p.write(".aios/memo/file/events.jsonl", "{bad\n")
	for _, args := range [][]string{{"list"}, {"add", "strict canonical append", "--no-supersede-hint"}} {
		r := p.run(args...)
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
			p := setup(t)
			p.write(".aios/memo/config.json", `{"active":"`+active+`"}`)
			bad := `{"kind":"memo","text":"invalid scope in inactive store","scope":"invalid"}`
			inactive := ".aios/memo/split/events/default/000000000001.json"
			if active == "split" {
				inactive = ".aios/memo/file/events.jsonl"
			}
			p.write(inactive, bad+"\n")
			// Source does not query storage status for these read/configuration
			// frontends; an inactive canonical failure must not be hoisted here.
			p.run("--help")
			p.run("use", "default")
			p.run("space", "list")
			for _, args := range [][]string{{"add", "must not append", "--no-supersede-hint"}, {"pin", "set", "must not replace"}, {"pin", "show"}, {"pin", "unknown", "text"}, {"list"}} {
				r := p.run(args...)
				if r.Exit != 1 || !strings.Contains(r.Err, "memo scope must be one of") {
					t.Fatalf("status did not reject inactive canonical normalization: %+v", r)
				}
			}
			if _, err := os.Stat(filepath.Join(p.goRoot, ".aios/memo", active, "pinned/default.md")); !os.IsNotExist(err) {
				t.Fatalf("status failure wrote pinned file: %v", err)
			}
			// Existing error precedence differs between add and pin: entry capacity
			// precedes status, while pin capacity follows it.
			r := p.run("add", strings.Repeat("x", 1401))
			if !strings.Contains(r.Err, "memo entry exceeds capacity") {
				t.Fatal(r)
			}
			p.run("pin", "set", strings.Repeat("x", 5001))
			// Checkpoint has no status pass; its strict configured storage stays usable.
			p.run("checkpoint", "bypasses inactive-store status counting")
			p.write(inactive, "{partially written\n")
			// Status counts tolerate malformed JSON, unlike normalization failures.
			p.run("pin", "set", "malformed inactive store tolerated")
			p.run("add", "valid selected store write", "--no-supersede-hint")
		})
	}
}
