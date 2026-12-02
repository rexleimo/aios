package storage_test

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func quarantine(t *testing.T, workspace string) []string {
	t.Helper()
	dir := filepath.Join(workspace, ".aios/memo/.locks/.quarantine")
	entries, err := os.ReadDir(dir)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		t.Fatal(err)
	}
	out := []string{}
	for _, e := range entries {
		out = append(out, read(t, filepath.Join(dir, e.Name())))
	}
	return out
}

func TestStorageLockActions(t *testing.T) {
	for _, action := range []string{"doctor", "repair-locks", "doctor-flag", "doctor-equals"} {
		t.Run(action, func(t *testing.T) {
			h := newHarness(t)
			live, dead := ownedPID(t, true), ownedPID(t, false)
			raw := fmt.Sprintf(`{"pid":%d,"acquiredAt":"1900-01-01","opaque":{"keep":true}}`, dead)
			h.put(".aios/memo/.locks/dead.lock", raw)
			h.put(".aios/memo/.locks/live.lock", fmt.Sprintf(`{"pid":%d,"acquiredAt":"1900-01-01"}`, live))
			h.put(".aios/memo/.locks/malformed.lock", "{bad")
			args := []string{"storage", action}
			if action == "doctor-flag" {
				args = []string{"storage", "doctor", "--repair-stale-locks"}
			}
			if action == "doctor-equals" {
				args = []string{"storage", "doctor", "--repair-stale-locks=true"}
			}
			if action == "repair-locks" {
				args = append(args, "ignored")
			}
			before := read(t, filepath.Join(h.root, ".aios/memo/.locks/dead.lock"))
			got := h.mustCall(args...)
			if !strings.Contains(got.Out, "Memo storage doctor:") {
				t.Fatalf("unexpected lock action output: %+v", got)
			}
			if action == "doctor" || action == "doctor-equals" {
				if read(t, filepath.Join(h.root, ".aios/memo/.locks/dead.lock")) != before || len(quarantine(t, h.root)) != 0 {
					t.Fatal("read-only doctor repaired a lock")
				}
			} else {
				q := quarantine(t, h.root)
				if len(q) != 1 || q[0] != raw {
					t.Fatal("quarantine did not preserve original bytes")
				}
				if _, err := os.Stat(filepath.Join(h.root, ".aios/memo/.locks/dead.lock")); !os.IsNotExist(err) {
					t.Fatal("dead original not renamed")
				}
			}
			if read(t, filepath.Join(h.root, ".aios/memo/.locks/malformed.lock")) != "{bad" {
				t.Fatal("malformed lock stolen")
			}
			if _, err := os.Stat(filepath.Join(h.root, ".aios/memo/.locks/live.lock")); err != nil {
				t.Fatal("live old lock stolen")
			}
		})
	}
}

func TestStorageRepairFailure(t *testing.T) {
	t.Run("quarantine-parent-file", func(t *testing.T) {
		h := newHarness(t)
		dead := ownedPID(t, false)
		raw := fmt.Sprintf(`{"pid":%d}`, dead)
		h.put(".aios/memo/.locks/owned.lock", raw)
		h.put(".aios/memo/.locks/.quarantine", "owned obstruction")
		got := h.call("storage", "repair-locks")
		if got.Exit != 1 || got.Err != "" || !strings.HasPrefix(got.Out, "Memo storage doctor: error\n") || !strings.Contains(got.Out, "storage-lock-repair: error") || !strings.Contains(got.Out, "storage-locks: warning") {
			t.Fatalf("repair failure did not remain a silent false report: %+v", got)
		}
		if read(t, filepath.Join(h.root, ".aios/memo/.locks/owned.lock")) != raw || read(t, filepath.Join(h.root, ".aios/memo/.locks/.quarantine")) != "owned obstruction" {
			t.Fatal("repair failure changed evidence")
		}
		if _, e := os.Stat(filepath.Join(h.root, ".aios/memo/.locks/owned.lock.repair")); !os.IsNotExist(e) {
			t.Fatal("repair failure leaked guard")
		}
	})
}

func TestStorageNumericPID(t *testing.T) {
	cases := []struct {
		id             string
		wantQuarantine bool
	}{
		{"live", false},
		{"dead", true},
		{"int31", true},
		{"wrap-live", true},
		{"rounded53", true},
		{"huge30", true},
		{"huge100", true},
		{"numeric-string", false},
		{"huge-string", true},
		{"array-live", false},
		{"array-huge", true},
		{"array-two", false},
		{"empty-array", false},
		{"null", false},
		{"false", false},
		{"overflow", false},
		{"fraction", false},
		{"zero", false},
		{"negative", false},
		{"nan-string", false},
		{"trimmed-huge", true},
		{"boolean-true", runtime.GOOS == "windows"},
	}
	for _, tc := range cases {
		t.Run(tc.id, func(t *testing.T) {
			h := newHarness(t)
			live, dead := ownedPID(t, true), ownedPID(t, false)
			values := map[string]string{
				"live":           fmt.Sprint(live),
				"dead":           fmt.Sprint(dead),
				"int31":          "2147483648",
				"wrap-live":      fmt.Sprint(int64(live) + 4294967296),
				"rounded53":      "9007199254740993",
				"huge30":         "1e30",
				"huge100":        "1e100",
				"numeric-string": fmt.Sprintf(`"%d"`, live),
				"huge-string":    `"1e30"`,
				"array-live":     fmt.Sprintf(`[%d]`, live),
				"array-huge":     "[1e30]",
				"array-two":      "[1,2]",
				"empty-array":    "[]",
				"null":           "null",
				"false":          "false",
				"overflow":       "1e400",
				"fraction":       "1.5",
				"zero":           "0",
				"negative":       "-1",
				"nan-string":     `"NaN"`,
				"trimmed-huge":   `"\ufeff 1e30 \ufeff"`,
				"boolean-true":   "true",
			}
			raw := `{"pid":` + values[tc.id] + `,"acquiredAt":1e30,"opaque":"original bytes"}`
			h.put(".aios/memo/.locks/owned.lock", raw)
			h.mustCall("storage", "repair-locks")
			q := quarantine(t, h.root)
			if tc.wantQuarantine {
				if len(q) != 1 || q[0] != raw {
					t.Fatalf("expected quarantine of dead lock, got %v", q)
				}
			} else {
				if len(q) != 0 {
					t.Fatalf("unexpected quarantine for %s: %v", tc.id, q)
				}
				if read(t, filepath.Join(h.root, ".aios/memo/.locks/owned.lock")) != raw {
					t.Fatal("retained lock changed")
				}
			}
			if _, err := os.Stat(filepath.Join(h.root, ".aios/memo/.locks/owned.lock.repair")); !os.IsNotExist(err) {
				t.Fatal("repair guard leaked")
			}
		})
	}
}

func TestStorageRepairGuard(t *testing.T) {
	t.Run("recovery-in-progress", func(t *testing.T) {
		h := newHarness(t)
		dead := ownedPID(t, false)
		raw := fmt.Sprintf(`{"pid":%d}`, dead)
		h.put(".aios/memo/.locks/owned.lock", raw)
		h.put(".aios/memo/.locks/owned.lock.repair", "existing operator guard")
		h.mustCall("storage", "repair-locks")
		if len(quarantine(t, h.root)) != 0 || read(t, filepath.Join(h.root, ".aios/memo/.locks/owned.lock")) != raw || read(t, filepath.Join(h.root, ".aios/memo/.locks/owned.lock.repair")) != "existing operator guard" {
			t.Fatal("guard/lock ownership violated")
		}
	})
}
