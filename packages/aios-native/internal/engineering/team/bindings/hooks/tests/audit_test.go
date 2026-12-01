package hooks_test

import (
	"context"
	"encoding/json"
	"errors"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/execution/turn"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/team/bindings/hooks"
	"github.com/rexleimo/aios/packages/aios-native/internal/interception"
)

const privateOutput = "PRIVATE-AUDIT-RAW-😀-never-store-this"

func auditRows(t *testing.T, root, session string) []map[string]any {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(root, ".aios", "interception", "metrics", session+".jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), privateOutput) {
		t.Fatal("audit stored private output")
	}
	rows := []map[string]any{}
	for _, line := range strings.Split(strings.TrimSpace(string(raw)), "\n") {
		var row map[string]any
		if err := json.Unmarshal([]byte(line), &row); err != nil {
			t.Fatal(err)
		}
		rows = append(rows, row)
	}
	return rows
}
func checkAudit(t *testing.T, root string, row map[string]any, level, agent, mode string) {
	t.Helper()
	expected := map[string]any{"host": "codex-cli", "client_id": "codex-cli", "host_level": level, "agent_id": agent, "mode": mode, "event_kind": "uncontrolled_host_output", "kind": "agent.uncontrolled_host_output", "uncontrolled": true, "policy_violation": true, "compliance_status": "non_compliant", "raw_bytes": float64(len([]byte(privateOutput))), "compact_bytes": float64(len([]byte(privateOutput))), "saved_bytes": float64(0), "saving_ratio": float64(0), "raw_tokens_estimate": math.Ceil(float64(len([]byte(privateOutput))) / 4), "compact_tokens_estimate": math.Ceil(float64(len([]byte(privateOutput))) / 4), "refs_count": float64(0), "ref_id": "", "strategy": "uncontrolled-host-output"}
	for field, want := range expected {
		if row[field] != want {
			t.Errorf("%s=%#v want %#v", field, row[field], want)
		}
	}
	if row["fallback_reason"] != "missing post_receive turn compression: synthetic hook failure" {
		t.Errorf("failure cause lost: %#v", row)
	}
	if _, err := os.Stat(filepath.Join(root, ".aios", "interception", "refs")); !os.IsNotExist(err) {
		t.Fatalf("failure audit created raw refs: %v", err)
	}
}

func TestActualFailureAuditConsumers(t *testing.T) {
	t.Setenv("AIOS_PROJECT_STATE_DIR", "")
	cases := []struct {
		name, level, agent, mode string
		record                   func(context.Context, string) error
	}{
		{"positional-default", "L2", "", "tight", func(ctx context.Context, root string) error {
			return interception.RecordUncontrolledTurn(ctx, root, "audit", "  codex-cli  ", "post_receive", privateOutput, "synthetic hook failure")
		}},
		{"team-default", "L2", "", "tight", func(ctx context.Context, root string) error {
			return (hooks.Native{Level: "L2"}).RecordUncontrolled(ctx, turn.CompressionRequest{Workspace: root, Session: "audit", Agent: "codex-cli", Event: "post_receive", Text: privateOutput}, errors.New("synthetic hook failure"))
		}},
		{"team-phase-namespace", "L2", "rex-planner", "tight", func(ctx context.Context, root string) error {
			return (hooks.Native{Level: "L2", AgentID: "rex-planner"}).RecordUncontrolled(ctx, turn.CompressionRequest{Workspace: root, Session: "audit", Agent: "codex-cli", Event: "post_receive", Text: privateOutput}, errors.New("synthetic hook failure"))
		}},
		{"team-configured-l3-namespace", "L3", "outer-synthetic", "tight", func(ctx context.Context, root string) error {
			return (hooks.Native{Level: "L3", AgentID: "outer-synthetic"}).RecordUncontrolled(ctx, turn.CompressionRequest{Workspace: root, Session: "audit", Agent: "codex-cli", Event: "post_receive", Text: privateOutput}, errors.New("synthetic hook failure"))
		}},
		{"typed-producer-preset", "L3", "configured-namespace", "balanced", func(ctx context.Context, root string) error {
			return interception.RecordUncontrolledTurnWithMetadata(ctx, interception.UncontrolledTurnRequest{Workspace: root, Session: "audit", ClientID: "codex-cli", Event: "post_receive", Text: privateOutput, Cause: "synthetic hook failure", Metadata: interception.TurnAuditMetadata{HostLevel: "L3", AgentID: "configured-namespace", Mode: "balanced"}})
		}},
		{"typed-producer-empty-facts", "", "", "", func(ctx context.Context, root string) error {
			return interception.RecordUncontrolledTurnWithMetadata(ctx, interception.UncontrolledTurnRequest{Workspace: root, Session: "audit", ClientID: "codex-cli", Event: "post_receive", Text: privateOutput, Cause: "synthetic hook failure"})
		}},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			root := t.TempDir()
			if err := test.record(context.Background(), root); err != nil {
				t.Fatal(err)
			}
			rows := auditRows(t, root, "audit")
			if len(rows) != 1 {
				t.Fatal(rows)
			}
			checkAudit(t, root, rows[0], test.level, test.agent, test.mode)
		})
	}
}

func TestFailureAuditAppendCancellationAndSinkErrors(t *testing.T) {
	t.Setenv("AIOS_PROJECT_STATE_DIR", "")
	root := t.TempDir()
	port := hooks.Native{Level: "L3", AgentID: "namespace"}
	request := turn.CompressionRequest{Workspace: root, Session: "audit", Agent: "codex-cli", Event: "post_receive", Text: privateOutput}
	for i := 0; i < 2; i++ {
		if err := port.RecordUncontrolled(context.Background(), request, errors.New("synthetic hook failure")); err != nil {
			t.Fatal(err)
		}
	}
	if rows := auditRows(t, root, "audit"); len(rows) != 2 {
		t.Fatal("append semantics lost", rows)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := port.RecordUncontrolled(ctx, request, errors.New("synthetic hook failure")); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancellation lost: %v", err)
	}
	if rows := auditRows(t, root, "audit"); len(rows) != 2 {
		t.Fatal("cancelled call wrote metrics", rows)
	}
	blocked := t.TempDir()
	if err := os.WriteFile(filepath.Join(blocked, ".aios"), []byte("not a directory"), 0644); err != nil {
		t.Fatal(err)
	}
	request.Workspace = blocked
	if err := port.RecordUncontrolled(context.Background(), request, errors.New("synthetic hook failure")); err == nil {
		t.Fatal("canonical metrics sink failure swallowed")
	}
	request.Workspace = root
	request.Agent = " \t "
	if err := port.RecordUncontrolled(context.Background(), request, errors.New("synthetic hook failure")); err == nil {
		t.Fatal("empty client accepted")
	}
}
