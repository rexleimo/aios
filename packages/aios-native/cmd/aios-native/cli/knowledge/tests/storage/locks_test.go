package storage_test

import (
	"fmt"
	"os"
	"path/filepath"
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
			p := newPair(t)
			live, dead := ownedPID(t, true), ownedPID(t, false)
			raw := fmt.Sprintf(`{"pid":%d,"acquiredAt":"1900-01-01","opaque":{"keep":true}}`, dead)
			p.put(".aios/memo/.locks/dead.lock", raw)
			p.put(".aios/memo/.locks/live.lock", fmt.Sprintf(`{"pid":%d,"acquiredAt":"1900-01-01"}`, live))
			p.put(".aios/memo/.locks/malformed.lock", "{bad")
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
			before := read(t, filepath.Join(p.native, ".aios/memo/.locks/dead.lock"))
			p.compare(args...)
			if action == "doctor" || action == "doctor-equals" {
				if read(t, filepath.Join(p.native, ".aios/memo/.locks/dead.lock")) != before || len(quarantine(t, p.native)) != 0 {
					t.Fatal("read-only doctor repaired a lock")
				}
			} else {
				q := quarantine(t, p.native)
				if len(q) != 1 || q[0] != raw {
					t.Fatal("quarantine did not preserve original bytes")
				}
				if _, err := os.Stat(filepath.Join(p.native, ".aios/memo/.locks/dead.lock")); !os.IsNotExist(err) {
					t.Fatal("dead original not renamed")
				}
			}
			if read(t, filepath.Join(p.native, ".aios/memo/.locks/malformed.lock")) != "{bad" {
				t.Fatal("malformed lock stolen")
			}
			if _, err := os.Stat(filepath.Join(p.native, ".aios/memo/.locks/live.lock")); err != nil {
				t.Fatal("live old lock stolen")
			}
		})
	}
}

func TestStorageRepairFailure(t *testing.T) {
	t.Run("quarantine-parent-file", func(t *testing.T) {
		p := newPair(t)
		dead := ownedPID(t, false)
		raw := fmt.Sprintf(`{"pid":%d}`, dead)
		p.put(".aios/memo/.locks/owned.lock", raw)
		p.put(".aios/memo/.locks/.quarantine", "owned obstruction")
		want, got := p.oracle([]string{"storage", "repair-locks"}), p.call([]string{"storage", "repair-locks"})
		for _, r := range []result{want, got} {
			if r.Exit != 1 || r.Err != "" || !strings.HasPrefix(r.Out, "Memo storage doctor: error\n") || !strings.Contains(r.Out, "storage-lock-repair: error") || !strings.Contains(r.Out, "storage-locks: warning") {
				t.Fatalf("repair failure did not remain a silent false report: %+v", r)
			}
		}
		if read(t, filepath.Join(p.native, ".aios/memo/.locks/owned.lock")) != raw || read(t, filepath.Join(p.native, ".aios/memo/.locks/.quarantine")) != "owned obstruction" {
			t.Fatal("repair failure changed evidence")
		}
		if _, e := os.Stat(filepath.Join(p.native, ".aios/memo/.locks/owned.lock.repair")); !os.IsNotExist(e) {
			t.Fatal("repair failure leaked guard")
		}
	})
}
func TestStorageNumericPID(t *testing.T) {
	for _, id := range []string{"live", "dead", "int31", "wrap-live", "rounded53", "huge30", "huge100", "numeric-string", "huge-string", "array-live", "array-huge", "array-two", "empty-array", "null", "false", "overflow", "fraction", "zero", "negative", "nan-string", "trimmed-huge", "boolean-true"} {
		t.Run(id, func(t *testing.T) {
			p := newPair(t)
			live, dead := ownedPID(t, true), ownedPID(t, false)
			values := map[string]string{"live": fmt.Sprint(live), "dead": fmt.Sprint(dead), "int31": "2147483648", "wrap-live": fmt.Sprint(int64(live) + 4294967296), "rounded53": "9007199254740993", "huge30": "1e30", "huge100": "1e100", "numeric-string": fmt.Sprintf(`"%d"`, live), "huge-string": `"1e30"`, "array-live": fmt.Sprintf(`[%d]`, live), "array-huge": "[1e30]", "array-two": "[1,2]", "empty-array": "[]", "null": "null", "false": "false", "overflow": "1e400", "fraction": "1.5", "zero": "0", "negative": "-1", "nan-string": `"NaN"`, "trimmed-huge": `"\ufeff 1e30 \ufeff"`, "boolean-true": "true"}
			raw := `{"pid":` + values[id] + `,"acquiredAt":1e30,"opaque":"original bytes"}`
			p.put(".aios/memo/.locks/owned.lock", raw)
			p.compare("storage", "repair-locks")
			nodeQ, nativeQ := quarantine(t, p.node), quarantine(t, p.native)
			if len(nodeQ) != len(nativeQ) {
				t.Fatal("numeric owner recovery differs")
			}
			if len(nodeQ) == 1 && nativeQ[0] != raw {
				t.Fatal("numeric quarantine bytes changed")
			}
			if len(nodeQ) == 0 {
				if read(t, filepath.Join(p.native, ".aios/memo/.locks/owned.lock")) != raw {
					t.Fatal("retained lock changed")
				}
			}
			if _, err := os.Stat(filepath.Join(p.native, ".aios/memo/.locks/owned.lock.repair")); !os.IsNotExist(err) {
				t.Fatal("repair guard leaked")
			}
		})
	}
}
func TestStorageRepairGuard(t *testing.T) {
	t.Run("recovery-in-progress", func(t *testing.T) {
		p := newPair(t)
		dead := ownedPID(t, false)
		raw := fmt.Sprintf(`{"pid":%d}`, dead)
		p.put(".aios/memo/.locks/owned.lock", raw)
		p.put(".aios/memo/.locks/owned.lock.repair", "existing operator guard")
		p.compare("storage", "repair-locks")
		if len(quarantine(t, p.native)) != 0 || read(t, filepath.Join(p.native, ".aios/memo/.locks/owned.lock")) != raw || read(t, filepath.Join(p.native, ".aios/memo/.locks/owned.lock.repair")) != "existing operator guard" {
			t.Fatal("guard/lock ownership violated")
		}
	})
}
