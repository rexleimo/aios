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
			p := newPair(t)
			t.Setenv("AIOS_PROJECT_STATE_DIR", "declared-state")
			if kind == "active-store" {
				p.put("declared-state/memo/config.json", `{"active":"file"}`)
				p.put("declared-state/memo/file/events.jsonl", first+"\n")
			} else {
				for _, base := range []string{".aios/context-db/sessions/workspace-memory--a", "memory/context-db/sessions/workspace-memory--b"} {
					p.put(base+"/l2-events.jsonl", `{"kind":"memo","text":"fixed root","eventId":"`+base+`","ts":"2026-01-01Z"}`+"\n")
				}
			}
			for _, args := range [][]string{{"storage", "use", "split"}, {"storage", "status"}, {"storage", "rebuild"}, {"storage", "doctor"}, {"storage", "repair-locks"}} {
				p.compare(args...)
			}
			if !strings.Contains(read(t, filepath.Join(p.native, "declared-state/memo/config.json")), `"active": "split"`) {
				t.Fatal("configured state not activated")
			}
			if _, e := os.Stat(filepath.Join(p.native, ".aios/memo")); !os.IsNotExist(e) {
				t.Fatal("maintenance ignored configured root")
			}
		})
	}
}

func TestStorageLegacyBlankRows(t *testing.T) {
	t.Run("counts-before-normalized-rebuild", func(t *testing.T) {
		p := newPair(t)
		p.put("memory/context-db/sessions/workspace-memory--default/l2-events.jsonl", `{"kind":"memo","text":"","ts":"2026-01-01Z"}`+"\n"+`{"kind":"memo","text":"kept","seq":"not finite","ts":"2026-01-01Z"}`+"\n")
		_, got := p.compare("storage", "use", "file")
		if !strings.Contains(got.Out, "Migrated records: 2\n") || !strings.Contains(got.Out, "Rebuilt records: 1\n") {
			t.Fatal("legacy imported count was collapsed to rebuilt count")
		}
		equalRows(t, rows(t, p.node, "file"), rows(t, p.native, "file"))
		if len(rows(t, p.native, "file")) != 2 {
			t.Fatal("legacy blank row was rejected by authored Append")
		}
	})
}

func TestStorageMigration(t *testing.T) {
	for _, source := range []string{"file", "split"} {
		t.Run(source, func(t *testing.T) {
			p := newPair(t)
			p.seed(source)
			target := "split"
			if source == "split" {
				target = "file"
			}
			before := canonical(t, p.native, source)
			p.compare("storage", "use", target)
			checkActivatedConfig(t, p.native, target)
			unchanged(t, before, p.native, source)
			a, b := rows(t, p.node, target), rows(t, p.native, target)
			equalRows(t, a, b)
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
			for _, name := range []string{"ä.md", "z.md"} {
				if read(t, filepath.Join(p.native, ".aios/memo", target, "pinned", name)) != read(t, filepath.Join(p.node, ".aios/memo", target, "pinned", name)) {
					t.Fatal("pin text changed")
				}
			}
		})
	}
}

func TestStorageMigrationCallerAuthority(t *testing.T) {
	t.Run("explicit-agent-does-not-re-author", func(t *testing.T) {
		p := newPair(t)
		p.seed("file")
		p.identity = map[string]any{"principalId": "agent:forged", "producerType": "agent", "role": "assistant", "capabilities": []string{"memo:publish-shared"}}
		p.compare("storage", "use", "split")
		equalRows(t, rows(t, p.node, "split"), rows(t, p.native, "split"))
	})
}
func TestStorageTargetRules(t *testing.T) {
	for _, kind := range []string{"event-populated", "pin-populated", "whitespace-pin", "same-empty", "alias-stream", "canonical-lock-held"} {
		t.Run(kind, func(t *testing.T) {
			p := newPair(t)
			target := "split"
			if kind != "same-empty" {
				p.seed("file")
			}
			switch kind {
			case "event-populated":
				p.put(".aios/memo/split/events/default/3.json", second)
			case "pin-populated":
				p.put(".aios/memo/split/pinned/default.md", "target pin")
			case "whitespace-pin":
				p.put(".aios/memo/split/pinned/default.md", " \t\n")
			case "same-empty":
				target = "file"
			case "alias-stream":
				p.seed("split")
				target = " \ufeffFILE-STREAM\ufeff "
			case "canonical-lock-held":
				p.put(".aios/memo/.locks/canonical-events.lock", fmt.Sprintf(`{"pid":%d,"acquiredAt":"1900-01-01"}`, ownedPID(t, true)))
			}
			want, got := p.compare("storage", "use", target)
			if got.Exit != 0 || want.Exit != 0 {
				t.Fatal("source normal path failed")
			}
			if kind == "event-populated" || kind == "pin-populated" {
				if !strings.Contains(got.Out, "Migration source: none\n") {
					t.Fatal("populated target imported")
				}
			}
			if kind == "canonical-lock-held" {
				if read(t, filepath.Join(p.native, ".aios/memo/.locks/canonical-events.lock")) == "" {
					t.Fatal("migration stole writer lock")
				}
			}
		})
	}
}
func TestStorageLegacyRoots(t *testing.T) {
	for _, target := range []string{"file", "split"} {
		t.Run(target, func(t *testing.T) {
			p := newPair(t)
			for _, base := range []string{".aios/context-db/sessions/workspace-memory--ä", "memory/context-db/sessions/workspace-memory--z"} {
				p.put(base+"/l2-events.jsonl", `{"kind":"memo","text":"legacy","seq":"not finite","ts":"2026-01-01Z","turn":{"unknown":true}}`+"\n"+`{"kind":"other","text":"ignore"}`+"\n")
				p.put(base+"/pinned.md", " \t\n")
			}
			p.compare("storage", "use", target)
			a, b := rows(t, p.node, target), rows(t, p.native, target)
			equalRows(t, a, b)
			if len(b) != 2 {
				t.Fatal("both legacy roots not imported")
			}
			for _, e := range b {
				if !strings.HasPrefix(e["eventId"].(string), "legacy:workspace-memory--") || e["claimStatus"] != "verified" || e["provenance"].(map[string]any)["trust"] != "local_manual" {
					t.Fatal("legacy source policy changed")
				}
			}
		})
	}
}
