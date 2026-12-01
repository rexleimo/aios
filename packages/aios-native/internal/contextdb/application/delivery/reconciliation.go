package delivery

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/rexleimo/aios/packages/aios-native/internal/contextdb/application/delivery/mutation"
	j "github.com/rexleimo/aios/packages/aios-native/internal/interception/jsonvalue"
	"github.com/rexleimo/aios/packages/aios-native/internal/memory/store/files"
	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
)

type mutationToken struct {
	SchemaVersion   int               `json:"schemaVersion"`
	Kind            string            `json:"kind"`
	TaskID          string            `json:"taskId"`
	ContextRevision string            `json:"contextRevision"`
	Before          mutation.Snapshot `json:"before"`
}

func (s Service) env(key string) string {
	if s.Env == nil {
		return os.Getenv(key)
	}
	return s.Env[key]
}
func (s Service) mutationConfig(root, state string) mutation.Config {
	return mutation.Config{Root: root, StateRoot: state, Library: s.env("AIOS_ICU_LIBRARY_DIR"), MaxEntries: s.env("AIOS_SESSION_WORKSPACE_SNAPSHOT_MAX_ENTRIES")}
}
func packetInput(root string, observation ContextObservation) (j.Value, error) {
	if root == "" {
		return j.Value{}, fmt.Errorf("evaluateContextReconciliation requires rootDir")
	}
	packet, err := j.Parse(observation.Packet)
	if err != nil {
		return j.Value{}, err
	}
	if str(packet.Get("kind")) != "contextdb.execution-context-packet" {
		return j.Value{}, fmt.Errorf("evaluateContextReconciliation requires an ExecutionContextPacket")
	}
	return packet, nil
}

// Begin captures the pre-dispatch state. Its token never asserts a read receipt.
func (s Service) Begin(ctx context.Context, r ContextRequest, observation ContextObservation) (json.RawMessage, error) {
	packet, err := packetInput(r.Root, observation)
	if err != nil {
		return nil, err
	}
	data, err := s.data(r.Root)
	if err != nil {
		return nil, err
	}
	defer data.Close()
	ignored, err := mutation.Ignored(ctx, data.WorkspaceRoot, s.env("AIOS_ICU_LIBRARY_DIR"))
	if err != nil {
		return nil, err
	}
	before, err := mutation.Capture(ctx, s.mutationConfig(data.WorkspaceRoot, data.StateRoot), ignored.Roots, ignored.Available)
	if err != nil {
		return nil, err
	}
	return text16.Marshal(mutationToken{1, "contextdb.delivery-mutation-token", str(packet.Get("task").Get("id")), str(packet.Get("contextRevision")), before})
}

// Finalize reconciles actual workspace changes and canonical ledger/Git evidence.
func (s Service) Finalize(ctx context.Context, r ContextRequest, observation ContextObservation, token json.RawMessage) (json.RawMessage, error) {
	packet, err := packetInput(r.Root, observation)
	if err != nil {
		return nil, err
	}
	data, err := s.data(r.Root)
	if err != nil {
		return nil, err
	}
	defer data.Close()
	session := r.Session
	if session == "" {
		session = str(packet.Get("plan").Get("sessionId"))
	}
	if session == "" {
		session = "orchestrate"
	}
	session, err = mutation.Session(session)
	if err != nil {
		return nil, err
	}
	var workspace *mutation.Observation
	if len(token) > 0 && string(token) != "null" {
		var before mutationToken
		if err := text16.Unmarshal(token, &before); err != nil {
			return nil, err
		}
		if before.SchemaVersion != 1 || before.Kind != "contextdb.delivery-mutation-token" || comparison(before.Before.Root) != comparison(data.WorkspaceRoot) || before.TaskID != str(packet.Get("task").Get("id")) || before.ContextRevision != str(packet.Get("contextRevision")) {
			return nil, fmt.Errorf("context delivery mutation token does not match prepared workspace/task/revision")
		}
		observed, err := mutation.Finish(ctx, s.mutationConfig(data.WorkspaceRoot, data.StateRoot), session, s.timestamp(), before.Before, r.Persist)
		if err != nil {
			if ctx.Err() != nil {
				return nil, ctx.Err()
			}
			observed = mutation.Observation{SchemaVersion: 1, Kind: "session.workspace-mutation-observation", Available: false, Files: []mutation.ChangedFile{}, Reason: err.Error()}
		}
		workspace = &observed
	}
	library := s.env("AIOS_ICU_LIBRARY_DIR")
	ledgerPaths, err := mutation.ReadLedger(ctx, data.StateRoot, session, library)
	if err != nil {
		return nil, err
	}
	// Dry-run observations still reconcile actual mutations without persisting a ledger.
	if !r.Persist && workspace != nil {
		for _, file := range workspace.Files {
			ledgerPaths = append(ledgerPaths, file.Path)
		}
		ledgerPaths, err = mutation.Unique(ledgerPaths, library)
		if err != nil {
			return nil, err
		}
	}
	git, err := mutation.Changed(ctx, data.WorkspaceRoot, library)
	if err != nil {
		return nil, err
	}
	derived := []string{}
	for _, root := range []string{data.StateRoot, data.Root} {
		if contained(data.WorkspaceRoot, root) {
			relative, _ := filepath.Rel(data.WorkspaceRoot, root)
			relative = normalizeRef(relative)
			if relative != "" && relative != "." {
				derived = append(derived, relative)
			}
		}
	}
	derived, err = mutation.Unique(derived, library)
	if err != nil {
		return nil, err
	}
	gitPaths := []string{}
	for _, p := range git.Paths {
		included := true
		for _, prefix := range derived {
			if p == prefix || strings.HasPrefix(p, prefix+"/") {
				included = false
				break
			}
		}
		if included {
			gitPaths = append(gitPaths, p)
		}
	}
	actual, err := mutation.Unique(append(append([]string{}, ledgerPaths...), gitPaths...), library)
	if err != nil {
		return nil, err
	}
	targets := []string{}
	for _, target := range array(packet.Get("task").Get("targets")) {
		targets = append(targets, str(target))
	}
	declaredPaths, err := mutation.Unique(targets, library)
	if err != nil {
		return nil, err
	}
	undeclared, missing := []string{}, []string{}
	actualKeys := map[string]bool{}
	for _, p := range actual {
		actualKeys[comparison(workspaceRef(data.WorkspaceRoot, p))] = true
		if !declared(data.WorkspaceRoot, packet, p) {
			undeclared = append(undeclared, p)
		}
	}
	for _, p := range targets {
		if !actualKeys[comparison(workspaceRef(data.WorkspaceRoot, p))] {
			missing = append(missing, p)
		}
	}
	missing, err = mutation.Unique(missing, library)
	if err != nil {
		return nil, err
	}
	unavailable := workspace != nil && !workspace.Available
	reasons := []string{}
	if len(undeclared) > 0 {
		reasons = append(reasons, "undeclared_target")
	}
	if unavailable {
		reasons = append(reasons, "workspace_observation_unavailable")
	}
	if !git.Available {
		reasons = append(reasons, "reconciliation_git_unavailable")
	}
	decision := obj("contextRevision", packet.Get("contextRevision"), "sessionId", session, "workspaceObservationUnavailable", unavailable, "declaredPaths", declaredPaths, "derivedPrefixes", derived, "ledgerPaths", ledgerPaths, "gitPaths", gitPaths, "actualPaths", actual, "undeclaredPaths", undeclared, "missingDeclaredPaths", missing, "wouldBlockReasons", reasons)
	decisionRaw, err := raw(decision)
	if err != nil {
		return nil, err
	}
	decisionDigest := files.SHA256Bytes(decisionRaw)
	receiptPath := filepath.Join(data.Root, "reconciliation", session, decisionDigest[:24]+".json")
	gitRaw, err := text16.Marshal(git.Observations)
	if err != nil {
		return nil, err
	}
	observations, err := j.Parse(gitRaw)
	if err != nil {
		return nil, err
	}
	result := obj("schemaVersion", 1, "kind", "contextdb.context-reconciliation-receipt", "mode", "shadow", "generatedAt", s.timestamp(), "decisionDigest", decisionDigest, "contextRevision", packet.Get("contextRevision"), "sessionId", session, "workspaceObservationUnavailable", unavailable, "declaredPaths", declaredPaths, "derivedPrefixes", derived, "ledgerPaths", ledgerPaths, "gitPaths", gitPaths, "actualPaths", actual, "undeclaredPaths", undeclared, "missingDeclaredPaths", missing, "gitAvailable", git.Available, "gitObservations", observations, "wouldBlock", len(reasons) > 0, "wouldBlockReasons", reasons, "admissionChanged", false, "receiptPath", receiptPath)
	if r.Persist {
		if err := persistValue(receiptPath, result); err != nil {
			return nil, err
		}
	}
	return raw(result)
}
