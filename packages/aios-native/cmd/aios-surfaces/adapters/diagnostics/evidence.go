package diagnostics

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	p "github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/application/ops/preflight"
	"github.com/rexleimo/aios/packages/aios-native/internal/contextdb"
	"github.com/rexleimo/aios/packages/aios-native/internal/contextdb/sqlite"
	"github.com/rexleimo/aios/packages/aios-native/internal/contextdb/store"
	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
)

type QualityEvidence struct {
	Environment []string
	Now         func() time.Time
}

// PersistQuality reuses canonical event/checkpoint mutations; Team delivery
// Prepare/Begin/Finalize remains with its owner. Artifact write errors throw.
// A later ContextDB failure retains the artifact and returns persisted:false.
func (e QualityEvidence) PersistQuality(ctx context.Context, root, session string, report p.QualityResult) (result p.EvidenceResult, err error) {
	result = p.EvidenceResult{Mode: "contextdb"}
	if err := ctx.Err(); err != nil {
		return result, err
	}
	env := map[string]string{}
	for _, pair := range e.Environment {
		if key, value, ok := strings.Cut(pair, "="); ok {
			env[key] = value
		}
	}
	clock := e.Now
	if clock == nil {
		clock = time.Now
	}
	data, err := store.Open(store.Config{Workspace: root, Env: env, Now: clock})
	if err != nil {
		return result, err
	}
	defer func() { err = errors.Join(err, data.Close()) }()
	stamp := clock().UTC().Format("20060102T150405Z")
	artifact := filepath.Join(data.SessionPaths(session).Dir, "artifacts", "quality-gate-"+stamp+".json")
	relative, err := filepath.Rel(root, artifact)
	if err != nil {
		return result, err
	}
	result.ArtifactPath = filepath.ToSlash(relative)
	checks := make([]struct {
		Label  string `json:"label"`
		Status string `json:"status"`
		Detail string `json:"detail"`
	}, len(report.Checks))
	for i, check := range report.Checks {
		checks[i].Label, checks[i].Status, checks[i].Detail = check.Label, check.Status, check.Detail
	}
	var category any
	if report.FailureCategory != "" {
		category = report.FailureCategory
	}
	payload := struct {
		SchemaVersion   int      `json:"schemaVersion"`
		Kind            string   `json:"kind"`
		SessionID       string   `json:"sessionId"`
		PersistedAt     string   `json:"persistedAt"`
		OK              bool     `json:"ok"`
		Mode            string   `json:"mode"`
		Profile         string   `json:"profile"`
		FailedChecks    []string `json:"failedChecks"`
		FailureCategory any      `json:"failureCategory"`
		Results         any      `json:"results"`
	}{1, "verification.quality-gate", session, clock().UTC().Format("2006-01-02T15:04:05.000Z"), report.OK, report.Mode, report.Profile, report.FailedChecks, category, checks}
	raw, err := text16.MarshalIndent(payload, "", "  ")
	if err != nil {
		return result, err
	}
	if err = os.MkdirAll(filepath.Dir(artifact), 0755); err != nil {
		return result, err
	}
	if err = os.WriteFile(artifact, append(raw, '\n'), 0644); err != nil {
		return result, err
	}
	failed := strings.Join(report.FailedChecks, ",")
	suffix := ""
	if failed != "" {
		suffix = " failed=" + failed
	}
	status, outcome, checkpointStatus := "passed", "success", "done"
	if !report.OK {
		status, outcome, checkpointStatus = "failed", "retry-needed", "blocked"
	}
	stateRefs := []string{}
	for _, label := range report.FailedChecks {
		stateRefs = append(stateRefs, "check:"+strings.ToLower(strings.Join(strings.Fields(label), "-")))
	}
	if report.FailureCategory != "" {
		stateRefs = append(stateRefs, "category:"+report.FailureCategory)
	}
	db, err := sqlite.Open(data.DBPath)
	if err != nil {
		result.Error = err.Error()
		return result, nil
	}
	data.Index = db
	event, err := data.AppendEvent(ctx, contextdb.Record{"sessionId": session, "role": "assistant", "kind": "verification.quality-gate", "text": fmt.Sprintf("quality-gate %s %s: profile=%s checks=%d%s; artifact=%s", report.Mode, status, report.Profile, len(report.Checks), suffix, result.ArtifactPath), "refs": []string{result.ArtifactPath, "env:quality-gate", "quality-mode:" + report.Mode, "quality-profile:" + report.Profile}, "turn": contextdb.Record{"turnId": "quality-gate:" + stamp + ":summary", "turnType": "verification", "environment": "quality-gate", "hindsightStatus": "evaluated", "outcome": outcome, "nextStateRefs": stateRefs}})
	if err != nil {
		result.Error = err.Error()
		return result, nil
	}
	eventID := fmt.Sprint(session, "#", event["seq"])
	next := []string{"Review verification artifact " + result.ArtifactPath, "Continue with the next local orchestration step"}
	if len(report.FailedChecks) > 0 {
		next = []string{"Inspect failed quality checks (" + strings.Join(report.FailedChecks, ", ") + ") in " + result.ArtifactPath, "Address the failing local verification checks before rerunning preflight"}
	}
	checkSummary := []string{}
	for _, check := range report.Checks {
		checkSummary = append(checkSummary, check.Label+":"+check.Status)
	}
	telemetry := contextdb.Record{"verification": contextdb.Record{"result": status, "evidence": fmt.Sprintf("mode=%s; profile=%s; verificationArtifact=%s; checks=%s; event=%s", report.Mode, report.Profile, result.ArtifactPath, strings.Join(checkSummary, ", "), eventID)}, "retryCount": 0, "elapsedMs": report.ElapsedMS, "cost": contextdb.Record{"totalTokens": 0, "usd": 0}}
	if report.FailureCategory != "" {
		telemetry["failureCategory"] = report.FailureCategory
	}
	checkpoint, err := data.WriteCheckpoint(ctx, contextdb.Record{"sessionId": session, "summary": fmt.Sprintf("Recorded quality-gate %s %s; checks=%d.%s", report.Mode, status, len(report.Checks), suffix), "status": checkpointStatus, "artifacts": []string{result.ArtifactPath}, "nextActions": next, "telemetry": telemetry})
	if err != nil {
		result.Error = err.Error()
		return result, nil
	}
	result.Persisted, result.EventKind, result.EventID, result.CheckpointID, result.CheckpointStatus = true, "verification.quality-gate", eventID, fmt.Sprint(session, "#C", checkpoint["seq"]), checkpointStatus
	return result, nil
}
