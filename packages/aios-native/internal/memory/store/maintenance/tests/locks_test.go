package maintenance_test

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"testing"

	m "github.com/rexleimo/aios/packages/aios-native/internal/memory/store/maintenance"
)

func TestStorageLockRecoveryClassification(t *testing.T) {
	live := os.Getpid()
	const dead = 9999999
	pattern := regexp.MustCompile(`^owned\.lock\.[0-9]+\.[0-9a-f-]{36}\.stale$`)

	cases := []struct {
		id         string
		pidJSON    string
		wantStatus string
		wantReason string
		wantQuar   bool
	}{
		{"live", fmt.Sprint(live), "", "", false},
		{"dead", fmt.Sprint(dead), "recovered", "", true},
		{"int31", "2147483648", "recovered", "", true},
		{"wrap-live", fmt.Sprint(int64(live) + 4294967296), "recovered", "", true},
		{"rounded53", "9007199254740993", "recovered", "", true},
		{"huge30", "1e30", "recovered", "", true},
		{"numeric-string", fmt.Sprintf(`"%d"`, live), "", "", false},
		{"huge-string", `"1e30"`, "recovered", "", true},
		{"zero", "0", "skipped", "invalid_pid", false},
		{"negative", "-1", "skipped", "invalid_pid", false},
		{"fraction", "1.5", "skipped", "invalid_pid", false},
		{"null", "null", "skipped", "invalid_pid", false},
		{"false", "false", "skipped", "invalid_pid", false},
		{"nan-string", `"NaN"`, "skipped", "invalid_pid", false},
		{"empty-array", "[]", "skipped", "invalid_pid", false},
	}

	for _, tc := range cases {
		t.Run(tc.id, func(t *testing.T) {
			p := serviceFixture(t)
			raw := `{"pid":` + tc.pidJSON + `,"acquiredAt":1e100}`
			p.put(".aios/memo/.locks/owned.lock", raw)

			actual, err := m.Doctor(context.Background(), p.s, m.DoctorOptions{Storage: "file", RepairStaleLocks: true})
			if err != nil {
				t.Fatal(err)
			}

			quarDir := filepath.Join(p.workspace, ".aios/memo/.locks/.quarantine")
			quar := snapshot(t, quarDir)
			if tc.wantStatus == "" {
				if len(quar) != 0 || len(actual.LockRecovery) != 0 {
					t.Fatalf("%s: live lock should not be touched, got recovery=%+v quar=%v", tc.id, actual.LockRecovery, quar)
				}
				return
			}
			if len(actual.LockRecovery) != 1 || actual.LockRecovery[0].Status != tc.wantStatus || actual.LockRecovery[0].Reason != tc.wantReason {
				t.Fatalf("%s: expected recovery status=%q reason=%q, got %+v", tc.id, tc.wantStatus, tc.wantReason, actual.LockRecovery)
			}
			if !tc.wantQuar {
				if len(quar) != 0 {
					t.Fatalf("%s: skipped lock should not be quarantined, got %v", tc.id, quar)
				}
				return
			}
			qPath := actual.LockRecovery[0].QuarantinePath
			if filepath.Dir(qPath) != quarDir || !pattern.MatchString(filepath.Base(qPath)) {
				t.Fatalf("%s: invalid quarantine path %q", tc.id, qPath)
			}
			evidence, err := os.ReadFile(qPath)
			if err != nil || string(evidence) != raw {
				t.Fatalf("%s: quarantine evidence mismatch: %q (%v)", tc.id, string(evidence), err)
			}
			if len(quar) != 1 {
				t.Fatalf("%s: expected 1 quarantine file, got %d", tc.id, len(quar))
			}
		})
	}
}
