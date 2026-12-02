package storage_test

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestStorageConfiguredRoot(t *testing.T) {
	for _, kind := range []string{"active-store", "legacy-fixed-roots"} {
		t.Run(kind, func(t *testing.T) {
			h := newHarness(t)
			t.Setenv("AIOS_PROJECT_STATE_DIR", "declared-state")
			if kind == "active-store" {
				h.put("declared-state/memo/config.json", `{"active":"file"}`)
				h.put("declared-state/memo/file/events.jsonl", first+"\n")
			} else {
				for _, base := range []string{".aios/context-db/sessions/workspace-memory--a", "memory/context-db/sessions/workspace-memory--b"} {
					h.put(base+"/l2-events.jsonl", `{"kind":"memo","text":"fixed root","eventId":"`+base+`","ts":"2026-01-01Z"}`+"\n")
				}
			}
			for _, args := range [][]string{
				{"storage", "use", "split"},
				{"storage", "status"},
				{"storage", "rebuild"},
				{"storage", "doctor"},
				{"storage", "repair-locks"},
			} {
				h.mustCall(args...)
			}
			if !strings.Contains(read(t, filepath.Join(h.root, "declared-state/memo/config.json")), `"active": "split"`) {
				t.Fatal("configured state not activated")
			}
			if _, e := os.Stat(filepath.Join(h.root, ".aios/memo")); !os.IsNotExist(e) {
				t.Fatal("maintenance ignored configured root")
			}
		})
	}
}

func TestStorageLegacyBlankRows(t *testing.T) {
	t.Run("counts-before-normalized-rebuild", func(t *testing.T) {
		h := newHarness(t)
		h.put("memory/context-db/sessions/workspace-memory--default/l2-events.jsonl",
			`{"kind":"memo","text":"","ts":"2026-01-01Z"}`+"\n"+
				`{"kind":"memo","text":"kept","seq":"not finite","ts":"2026-01-01Z"}`+"\n")
		got := h.mustCall("storage", "use", "file")
		if !strings.Contains(got.Out, "Migrated records: 2\n") || !strings.Contains(got.Out, "Rebuilt records: 1\n") {
			t.Fatalf("legacy imported count was collapsed to rebuilt count: %+v", got)
		}
		stored := rows(t, h.root, "file")
		if len(stored) != 2 {
			t.Fatalf("legacy blank row was rejected by authored Append: %d", len(stored))
		}
		for _, row := range stored {
			if row["ts"] != "2026-01-01Z" || row["validAt"] != "2026-01-01T00:00:00.000Z" {
				t.Fatalf("expected ts=2026-01-01Z and normalized validAt, got ts=%v validAt=%v", row["ts"], row["validAt"])
			}
		}
	})
}

func TestStorageMigration(t *testing.T) {
	for _, source := range []string{"file", "split"} {
		t.Run(source, func(t *testing.T) {
			h := newHarness(t)
			h.seed(source)
			target := "split"
			if source == "split" {
				target = "file"
			}
			before := canonical(t, h.root, source)
			got := h.mustCall("storage", "use", target)
			if !strings.Contains(got.Out, "Migrated records: 2\n") {
				t.Fatalf("expected 2 migrated records: %+v", got)
			}
			checkActivatedConfig(t, h.root, target)
			unchanged(t, before, h.root, source)
			b := rows(t, h.root, target)
			if len(b) != 2 {
				t.Fatal("lost stored rows")
			}
			for _, e := range b {
				if e["storage"] != target {
					t.Fatal("storage not adapted")
				}
				if e["eventId"] == "stored:two" && e["seq"] != float64(1) {
					t.Fatal("global/per-space sequence not adapted")
				}
				if e["agent"] == "agent-a" {
					if e["claimStatus"] != "candidate" || e["role"] != "assistant" || e["provenance"].(map[string]any)["runId"] != "original-run" || e["turn"] == nil || e["legacy"] == nil {
						t.Fatal("identity/provenance/opaque data damaged")
					}
					if e["unknownTop"] != nil {
						t.Fatal("invented unknown-field retention")
					}
				}
			}
			if read(t, filepath.Join(h.root, ".aios/memo", target, "pinned/ä.md")) != "  pin text  \n" {
				t.Fatalf("unexpected migrated pin text for ä.md: %q", read(t, filepath.Join(h.root, ".aios/memo", target, "pinned/ä.md")))
			}
			if read(t, filepath.Join(h.root, ".aios/memo", target, "pinned/z.md")) != " \t\r\n" {
				t.Fatalf("unexpected migrated pin text for z.md: %q", read(t, filepath.Join(h.root, ".aios/memo", target, "pinned/z.md")))
			}
		})
	}
}

func TestStorageMigrationCallerAuthority(t *testing.T) {
	t.Run("explicit-agent-does-not-re-author", func(t *testing.T) {
		h := newHarness(t)
		h.seed("file")
		h.identity = map[string]any{
			"principalId":  "agent:forged",
			"producerType": "agent",
			"role":         "assistant",
			"capabilities": []string{"memo:publish-shared"},
		}
		h.mustCall("storage", "use", "split")
		stored := rows(t, h.root, "split")
		if len(stored) != 2 {
			t.Fatalf("expected 2 rows, got %d", len(stored))
		}
		for _, row := range stored {
			if row["agent"] == "agent-a" {
				if row["provenance"].(map[string]any)["principalId"] != "agent:a" {
					t.Fatalf("caller identity overwrote original provenance: %v", row["provenance"])
				}
			}
		}
	})
}

func TestStorageTargetRules(t *testing.T) {
	for _, kind := range []string{"event-populated", "pin-populated", "whitespace-pin", "same-empty", "alias-stream", "canonical-lock-held"} {
		t.Run(kind, func(t *testing.T) {
			h := newHarness(t)
			target := "split"
			if kind != "same-empty" {
				h.seed("file")
			}
			switch kind {
			case "event-populated":
				h.put(".aios/memo/split/events/default/3.json", second)
			case "pin-populated":
				h.put(".aios/memo/split/pinned/default.md", "target pin")
			case "whitespace-pin":
				h.put(".aios/memo/split/pinned/default.md", " \t\n")
			case "same-empty":
				target = "file"
			case "alias-stream":
				h.seed("split")
				target = " \ufeffFILE-STREAM\ufeff "
			case "canonical-lock-held":
				h.put(".aios/memo/.locks/canonical-events.lock", fmt.Sprintf(`{"pid":%d,"acquiredAt":"1900-01-01"}`, ownedPID(t, true)))
			}
			got := h.mustCall("storage", "use", target)
			if kind == "event-populated" || kind == "pin-populated" {
				if !strings.Contains(got.Out, "Migration source: none\n") {
					t.Fatalf("populated target imported: %+v", got)
				}
			}
			if kind == "canonical-lock-held" {
				if read(t, filepath.Join(h.root, ".aios/memo/.locks/canonical-events.lock")) == "" {
					t.Fatal("migration stole writer lock")
				}
			}
		})
	}
}

func TestStorageLegacyRoots(t *testing.T) {
	for _, target := range []string{"file", "split"} {
		t.Run(target, func(t *testing.T) {
			h := newHarness(t)
			for _, base := range []string{".aios/context-db/sessions/workspace-memory--ä", "memory/context-db/sessions/workspace-memory--z"} {
				h.put(base+"/l2-events.jsonl",
					`{"kind":"memo","text":"legacy","seq":"not finite","ts":"2026-01-01Z","turn":{"unknown":true}}`+"\n"+
						`{"kind":"other","text":"ignore"}`+"\n")
				h.put(base+"/pinned.md", " \t\n")
			}
			h.mustCall("storage", "use", target)
			b := rows(t, h.root, target)
			if len(b) != 2 {
				t.Fatalf("both legacy roots not imported: %d", len(b))
			}
			for _, e := range b {
				if !strings.HasPrefix(e["eventId"].(string), "legacy:workspace-memory--") || e["claimStatus"] != "verified" || e["provenance"].(map[string]any)["trust"] != "local_manual" {
					t.Fatalf("legacy source policy changed: %v", e)
				}
				if e["ts"] != "2026-01-01Z" || e["validAt"] != "2026-01-01T00:00:00.000Z" {
					t.Fatalf("expected ts=2026-01-01Z and normalized validAt, got ts=%v validAt=%v", e["ts"], e["validAt"])
				}
			}
		})
	}
}
