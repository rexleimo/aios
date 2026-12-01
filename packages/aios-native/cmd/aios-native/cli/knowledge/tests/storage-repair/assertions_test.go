package repair_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func check(t *testing.T, c scenario, root string, r response) {
	t.Helper()
	wantExit := 0
	if c.Outcome == "legacy-error" || c.Outcome == "locks-error" || c.Outcome == "repair-error" {
		wantExit = 1
	}
	if r.Exit != wantExit {
		t.Errorf("%s exit: want %d got %+v", c.ID, wantExit, r)
	}
	if c.Permission != "" && !strings.Contains(r.Out+r.Err, "EACCES") && !strings.Contains(r.Out+r.Err, "EPERM") && !strings.Contains(strings.ToLower(r.Out+r.Err), "permission denied") && !strings.Contains(strings.ToLower(r.Out+r.Err), "access is denied") {
		t.Errorf("permission failure not reported: %+v", r)
	}
	if c.Outcome == "legacy-error" {
		if r.Out != "" {
			t.Errorf("migration output before failure: %q", r.Out)
		}
		errorPath := c.Root
		if c.ErrorPath != "" {
			errorPath = c.ErrorPath
		}
		if r.Err == "" || !strings.Contains(r.Err, filepath.Join(root, filepath.FromSlash(errorPath))) {
			t.Errorf("lost failing path: %+v", r)
		}
		if !strings.HasPrefix(c.Kind, "permission-") && !strings.Contains(r.Err, "ENOTDIR") {
			t.Errorf("non-directory error lost: %+v", r)
		}
		return
	}
	if r.Err != "" {
		t.Errorf("expected silent diagnostic channel, got %q", r.Err)
	}
	if wantExit == 1 && r.ErrorCode != "" {
		t.Errorf("silent doctor failure must retain empty code, got %q", r.ErrorCode)
	}
	contains := func(s string) {
		if !strings.Contains(r.Out, s) {
			t.Errorf("missing %q: %+v", s, r)
		}
	}
	switch c.Outcome {
	case "locks-error":
		contains("Memo storage doctor: error\n")
		contains("- storage-locks: error - ")
		if c.Kind == "locks-file" {
			contains("ENOTDIR")
		}
	case "repair-error":
		contains("Memo storage doctor: error\n")
		contains("- storage-lock-repair: error - odd name: ")
		if strings.Contains(r.Out, "recovery_in_progress") {
			t.Error("genuine I/O failure masked as contention")
		}
	case "guard-busy":
		contains("Memo storage doctor: ok\n")
		contains("- storage-lock-repair: warning - odd name: recovery_in_progress\n")
		contains("- storage-locks: warning - stale lock(s) found;")
	case "recovered":
		contains("- storage-lock-repair: ok - quarantined stale lock(s): odd name\n")
		contains("- storage-locks: ok\n")
	case "locks-ok":
		contains("Memo storage doctor: ok\n")
		contains("- storage-locks: ok\n")
		if strings.Contains(r.Out, "- storage-lock-repair:") {
			t.Error("invented lock repair without locks")
		}
	case "migrated":
		contains("Active memo storage: " + c.Target + "\nMigrated records: 0\nMigrated pinned files: 0\nMigration source: legacy\nRebuilt records: 0\n")
	default:
		t.Fatal("INFRA: unknown expected outcome")
	}
}
func checkState(t *testing.T, c scenario, root string, before, after []entry) {
	t.Helper()
	if c.Outcome != "migrated" && c.Outcome != "recovered" {
		if !reflect.DeepEqual(before, after) {
			t.Errorf("raw file/directory evidence changed: before=%+v after=%+v", before, after)
		}
		return
	}
	if c.Outcome == "migrated" {
		raw, err := os.ReadFile(filepath.Join(root, configPath))
		if err != nil {
			t.Fatal(err)
		}
		var config map[string]any
		if err = json.Unmarshal(raw, &config); err != nil {
			t.Fatal(err)
		}
		if config["active"] != c.Target || config["schemaVersion"] != float64(1) || len(config) != 3 {
			t.Errorf("activation schema: %s", raw)
		}
		for _, relative := range []string{"manifest.json", "docs.jsonl"} {
			if _, err := os.Stat(filepath.Join(root, ".aios/memo/derived", c.Target, relative)); err != nil {
				t.Error(err)
			}
		}
		return
	}
	if _, err := os.Stat(filepath.Join(root, lockPath)); !os.IsNotExist(err) {
		t.Errorf("stale source not quarantined: %v", err)
	}
	if _, err := os.Stat(filepath.Join(root, lockPath+".repair")); !os.IsNotExist(err) {
		t.Errorf("owned guard leaked: %v", err)
	}
	files, err := filepath.Glob(filepath.Join(root, ".aios/memo/.locks/.quarantine/*.stale"))
	if err != nil || len(files) != 1 {
		t.Fatalf("quarantine cardinality: %v %v", files, err)
	}
	raw, err := os.ReadFile(files[0])
	if err != nil || string(raw) != lockBytes {
		t.Errorf("quarantine bytes lost: %q %v", raw, err)
	}
	for _, e := range before {
		if e.Kind == "file" && e.Path != lockPath {
			found := false
			for _, a := range after {
				if a == e {
					found = true
				}
			}
			if !found {
				t.Errorf("unrelated evidence changed: %+v", e)
			}
		}
	}
}
