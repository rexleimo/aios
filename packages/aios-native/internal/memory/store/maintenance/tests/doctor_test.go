package maintenance_test

import (
	"context"
	"testing"

	m "github.com/rexleimo/aios/packages/aios-native/internal/memory/store/maintenance"
)

func TestStorageRepairErrorReport(t *testing.T) {
	p := serviceFixture(t)
	p.put(".aios/memo/.locks/owned.lock", `{"pid":9999999}`)
	p.put(".aios/memo/.locks/.quarantine", "owned obstruction")
	actual, err := m.Doctor(context.Background(), p.s, m.DoctorOptions{Storage: "file", RepairStaleLocks: true})
	if err != nil {
		t.Fatal(err)
	}
	if actual.OK {
		t.Fatalf("expected doctor failure when quarantine dir is obstructed: %+v", actual)
	}
	if len(actual.LockRecovery) != 1 || actual.LockRecovery[0].Status != "error" {
		t.Fatalf("expected per-lock error recovery entry, got %+v", actual.LockRecovery)
	}
}

func TestStorageDoctorDiagnostics(t *testing.T) {
	cases := []struct {
		kind    string
		wantOK  bool
		wantErr bool
		checkID string
		status  string
	}{
		{"healthy", true, false, "derived-manifest", "ok"},
		{"missing", true, false, "derived-manifest", "warning"},
		{"bad-config-explicit", false, false, "config", "error"},
		{"bad-config-strict", false, true, "", ""},
		{"malformed", false, false, "file-jsonl", "error"},
		{"stale", false, false, "derived-manifest", "error"},
		{"false-manifest", true, false, "derived-manifest", "warning"},
		{"truthy-manifest", false, false, "derived-manifest", "error"},
	}
	for _, tc := range cases {
		t.Run(tc.kind, func(t *testing.T) {
			p := serviceFixture(t)
			p.seed("file")
			storage := "file"
			switch tc.kind {
			case "healthy":
				p.rebuild("file")
			case "bad-config-explicit", "bad-config-strict":
				p.put(".aios/memo/config.json", "{bad")
				if tc.kind == "bad-config-strict" {
					storage = ""
				}
			case "malformed":
				p.put(".aios/memo/file/events.jsonl", "{bad\n")
			case "stale":
				p.rebuild("file")
				p.put(".aios/memo/file/pinned/new.md", "changed")
			case "false-manifest":
				p.put(".aios/memo/derived/file/manifest.json", "false")
			case "truthy-manifest":
				p.put(".aios/memo/derived/file/manifest.json", "{}")
				p.put(".aios/memo/derived/file/docs.jsonl", "")
			}
			actual, err := m.Doctor(context.Background(), p.s, m.DoctorOptions{Storage: storage})
			if tc.wantErr {
				if err == nil {
					t.Fatalf("expected error for %s, got %+v", tc.kind, actual)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if actual.OK != tc.wantOK {
				t.Fatalf("%s: OK=%v want %v (checks=%+v)", tc.kind, actual.OK, tc.wantOK, actual.Checks)
			}
			if tc.checkID != "" {
				check, found := checkByID(actual.Checks, tc.checkID)
				if !found || check.Status != tc.status {
					t.Fatalf("%s: check %q = %+v (found=%v); want status %q (all=%+v)", tc.kind, tc.checkID, check, found, tc.status, actual.Checks)
				}
			}
		})
	}
}
