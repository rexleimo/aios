package maintenance_test

import (
	"context"
	m "github.com/rexleimo/aios/packages/aios-native/internal/memory/store/maintenance"
	"testing"
)

func TestStorageRepairErrorDTO(t *testing.T) {
	t.Run("per-lock-error-report", func(t *testing.T) {
		p := serviceFixture(t)
		p.put(".aios/memo/.locks/owned.lock", `{"pid":1e30}`)
		p.put(".aios/memo/.locks/.quarantine", "owned obstruction")
		expected := p.oracle("doctor", map[string]any{"storage": "file", "repairStaleLocks": true})
		actual, e := m.Doctor(context.Background(), p.s, m.DoctorOptions{Storage: "file", RepairStaleLocks: true})
		p.equal(expected, actual, e)
	})
}

func TestStorageDoctorDTO(t *testing.T) {
	for _, kind := range []string{"missing", "bad-config-explicit", "bad-config-strict", "malformed", "stale", "false-manifest", "truthy-manifest"} {
		t.Run(kind, func(t *testing.T) {
			p := serviceFixture(t)
			p.seed("file")
			storage := "file"
			switch kind {
			case "bad-config-explicit", "bad-config-strict":
				p.put(".aios/memo/config.json", "{bad")
				if kind == "bad-config-strict" {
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
			expected := p.oracle("doctor", map[string]any{"storage": storage})
			actual, e := m.Doctor(context.Background(), p.s, m.DoctorOptions{Storage: storage})
			p.equal(expected, actual, e)
		})
	}
}
