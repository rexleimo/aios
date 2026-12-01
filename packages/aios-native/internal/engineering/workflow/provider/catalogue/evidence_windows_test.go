package catalogue

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// This exercises the projection used by Build, including real evidence reads and
// validation. The other source drive is logical: no files on it are accessed.
// Public catalogue and provider preparation remain covered by the original JS tests.
func TestPromotionEvidenceWindows(t *testing.T) {
	for _, scenario := range []string{"cross_volume", "same_volume", "bad_digest", "wrong_identity", "invalid_metrics", "missing_provenance"} {
		t.Run(scenario, func(t *testing.T) {
			evidenceRoot := t.TempDir()
			paths := writePromotionEvidence(t, evidenceRoot, scenario)
			metrics := metricFiles(evidenceRoot)
			if len(metrics) != 1 {
				t.Fatalf("real metrics fixture: got %d files, want 1", len(metrics))
			}
			otherDrive := `Z:\`
			if strings.EqualFold(filepath.VolumeName(evidenceRoot), "Z:") {
				otherDrive = `Y:\`
			}
			roots := map[string]string{
				"same":  filepath.Join(evidenceRoot, "source"),
				"cross": filepath.Join(otherDrive, "promotion-source"),
			}
			if scenario == "cross_volume" {
				delete(roots, "same")
			} else if scenario == "same_volume" {
				delete(roots, "cross")
			}
			for layout, sourceRoot := range roots {
				t.Run(layout, func(t *testing.T) {
					result := verification(sourceRoot, evidenceRoot, "rex-planner", metrics)
					refs, missing := result.Get("refs"), result.Get("missing")
					if scenario != "cross_volume" && scenario != "same_volume" {
						if result.Get("status").Text != "blocked" || len(refs.Keys()) != 0 {
							t.Fatalf("invalid %s evidence accepted: status=%q refs=%v", scenario, result.Get("status").Text, refs)
						}
						var names []string
						for _, item := range missing.Items {
							names = append(names, item.Text)
						}
						if !reflect.DeepEqual(names, []string{"smoke", "metrics", "provenance"}) {
							t.Fatalf("missing requirements = %v", names)
						}
						return
					}
					if result.Get("status").Text != "verified" {
						t.Errorf("valid %s evidence projection: status=%q, want verified; missing=%v", layout, result.Get("status").Text, missing)
					}
					if len(missing.Items) != 0 {
						t.Errorf("valid evidence missing requirements: %v", missing)
					}
					for kind, filename := range paths {
						want := filename
						if layout == "same" {
							// Independent expected bytes: source is one child below evidenceRoot.
							suffix, err := filepath.Rel(evidenceRoot, filename)
							if err != nil {
								t.Fatal(err)
							}
							want = filepath.Join("..", suffix)
						}
						if got := refs.Get(kind).Text; got != want {
							t.Errorf("%s reference = %q, want exact %q", kind, got, want)
						}
					}
				})
			}
		})
	}
}

// Field values mirror writeManagedAgentEvidence in ecc-agent-workflow.test.mjs
// (canonical schema 2), rather than the obsolete schema-1 fixture.
func writePromotionEvidence(t *testing.T, root, scenario string) map[string]string {
	t.Helper()
	const id = "rex-planner"
	const client = "codex"
	const session = "live-" + id
	const timestamp = "2026-06-15T00:00:00.000Z"
	const receipt = "receipt-" + id
	paths := map[string]string{
		"smoke":      filepath.Join(root, ".aios", "agents", "smoke", id+".json"),
		"provenance": filepath.Join(root, ".aios", "agents", "provenance", id+".json"),
		"metrics":    filepath.Join(root, ".aios", "interception", "metrics", id+"-live.jsonl"),
	}
	execution := map[string]any{
		"runner": "aios.harness.one-shot.v1", "receiptId": receipt,
		"clientId": client, "agentId": id, "sessionId": session,
		"invocation": map[string]any{"command": "codex", "argsSha256": strings.Repeat("a", 64), "cwd": root},
		"exitCode":   0, "stdoutSha256": strings.Repeat("b", 64),
		"stderrSha256": strings.Repeat("c", 64), "observedAt": timestamp,
	}
	smoke := map[string]any{
		"schemaVersion": 2, "kind": "aios.agent-live-smoke.v2", "status": "pass",
		"clientId": client, "agentId": id, "sessionId": session, "execution": execution,
		"metrics": map[string]any{"sessionId": session, "preSendRefId": "pre-" + id, "postReceiveRefId": "post-" + id},
	}
	provenance := map[string]any{
		"schemaVersion": 2, "kind": "aios.live-execution-provenance.v2", "status": "verified",
		"clientId": client, "agentId": id, "sessionId": session, "receiptId": receipt,
	}
	if scenario == "bad_digest" {
		execution["stdoutSha256"] = "invalid-digest"
	}
	if scenario == "wrong_identity" {
		provenance["agentId"] = "rex-evidence-auditor"
	}
	write := func(filename string, raw []byte) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(filename), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filename, append(raw, '\n'), 0600); err != nil {
			t.Fatal(err)
		}
	}
	encode := func(value any) []byte {
		t.Helper()
		raw, err := json.Marshal(value)
		if err != nil {
			t.Fatal(err)
		}
		return raw
	}
	write(paths["smoke"], encode(smoke))
	if scenario != "missing_provenance" {
		write(paths["provenance"], encode(provenance))
	}
	var lines []string
	for _, entry := range []struct{ event, ref string }{{"pre_send", "pre-" + id}, {"post_receive", "post-" + id}} {
		row := map[string]any{
			"ts": timestamp, "session_id": session, "event_kind": entry.event, "client_id": client,
			"agent_id": id, "ref_id": entry.ref, "mode": "tight", "uncontrolled": false,
			"policy_violation": false, "saved_bytes": 128, "refs_count": 1,
		}
		if scenario == "invalid_metrics" && entry.event == "post_receive" {
			row["saved_bytes"] = 0
		}
		lines = append(lines, string(encode(row)))
	}
	write(paths["metrics"], []byte(strings.Join(lines, "\n")))
	return paths
}
