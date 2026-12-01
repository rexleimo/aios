// Package state owns collaboration artifacts, explicit snapshots and replay views.
package state

import (
	"context"
	"fmt"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/harness/journal"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/team/dag"
	j "github.com/rexleimo/aios/packages/aios-native/internal/interception/jsonvalue"
	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
)

type Replay struct {
	Artifact string    `json:"artifactPath"`
	Blocked  []string  `json:"blockedJobIds"`
	Seeds    []dag.Run `json:"seedJobRuns"`
}
type ReplayView struct {
	Enabled  bool     `json:"enabled"`
	Reason   string   `json:"reason,omitempty"`
	Artifact string   `json:"artifactPath,omitempty"`
	Blocked  []string `json:"blockedJobIds,omitempty"`
	Jobs     []string `json:"replayJobIds,omitempty"`
	Seeds    []string `json:"seedJobIds,omitempty"`
}

func LoadReplay(artifactDir, relativeDir string) (*Replay, error) {
	document, err := LoadReplayDocument(artifactDir, relativeDir)
	if err != nil || document.Nullish() {
		return nil, err
	}
	raw, err := j.Stringify(document, 0)
	if err != nil {
		return nil, err
	}
	var replay Replay
	if err := text16.Unmarshal(raw, &replay); err != nil {
		return nil, err
	}
	return &replay, nil
}
func ApplyReplay(d dag.Dispatch, r Replay) (dag.Dispatch, ReplayView) {
	// The typed adapter delegates all selection/projection policy to the public
	// document operation. Invalid typed JSON fails closed without enabling replay.
	rawPlan, err := text16.Marshal(d)
	if err != nil {
		return d, ReplayView{Reason: "invalid-replay-projection: " + err.Error()}
	}
	plan, err := j.Parse(rawPlan)
	if err != nil {
		return d, ReplayView{Reason: "invalid-replay-projection: " + err.Error()}
	}
	rawReplay, err := text16.Marshal(r)
	if err != nil {
		return d, ReplayView{Reason: "invalid-replay-projection: " + err.Error()}
	}
	replay, err := j.Parse(rawReplay)
	if err != nil {
		return d, ReplayView{Reason: "invalid-replay-projection: " + err.Error()}
	}
	out, err := ApplyReplayDocument(plan, replay)
	if err != nil {
		return d, ReplayView{Reason: "invalid-replay-projection: " + err.Error()}
	}
	encoded, err := j.Stringify(out, 0)
	if err != nil {
		return d, ReplayView{Reason: "invalid-replay-projection: " + err.Error()}
	}
	var result struct {
		Dispatch dag.Dispatch `json:"dispatchPlan"`
		Replay   ReplayView   `json:"replay"`
	}
	if err := text16.Unmarshal(encoded, &result); err != nil {
		return d, ReplayView{Reason: "invalid-replay-projection: " + err.Error()}
	}
	return result.Dispatch, result.Replay
}

type CleanupPort interface {
	PriorRun(context.Context, string) (journal.RunProof, error)
}

func GuardReplay(ctx context.Context, port CleanupPort, artifact string) error {
	if port == nil {
		return fmt.Errorf("prior owned-run cleanup is unproved; automatic replay blocked")
	}
	owner, ok := port.(OwnedCleanupPort)
	if !ok {
		return fmt.Errorf("legacy cleanup fields cannot authorize replay; live owned-run join permit required")
	}
	permit, err := owner.OwnedCleanup(ctx, artifact)
	if err != nil {
		return err
	}
	return permit.verify(artifact)
}
