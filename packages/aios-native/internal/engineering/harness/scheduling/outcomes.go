// Package scheduling owns solo consequences, quota and wake decisions.
package scheduling

import (
	"errors"
	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
	"strings"
	"time"
)

type SelfReport struct {
	Declared      bool   `json:"declared"`
	ProgressMade  bool   `json:"progressMade"`
	BlockedReason string `json:"blockedReason"`
	Summary       string `json:"summary"`
}
type Iteration struct {
	SchemaVersion    int        `json:"schemaVersion"`
	Kind             string     `json:"kind"`
	SessionID        string     `json:"sessionId"`
	Iteration        int        `json:"iteration"`
	Outcome          string     `json:"outcome"`
	TaskID           string     `json:"taskId"`
	Summary          string     `json:"summary"`
	Stage            string     `json:"stage"`
	Evidence         []string   `json:"evidence"`
	KeyChanges       []string   `json:"keyChanges"`
	KeyLearnings     []string   `json:"keyLearnings"`
	NextAction       string     `json:"nextAction"`
	ShouldStop       bool       `json:"shouldStop"`
	FailureClass     string     `json:"failureClass"`
	SelfReport       SelfReport `json:"selfReport"`
	Material         bool       `json:"material"`
	BackoffAction    string     `json:"backoffAction"`
	CheckpointStatus string     `json:"checkpointStatus"`
	CreatedAt        string     `json:"createdAt"`
}
type Consequence struct {
	Material, ResetsBackoff, Stop, Operator, Noop, Success         bool
	Failure, Backoff, Checkpoint, Verification, RunStatus, Cadence string
}

var Consequences = map[string]Consequence{
	"success":     {true, true, false, false, false, true, "none", "none", "", "passed", "", "active_work"},
	"noop":        {false, true, false, false, true, false, "none", "none", "", "passed", "", "monitor_wait"},
	"blocked":     {false, false, false, false, false, false, "no-progress", "shrink-scope", "blocked", "partial", "", "monitor_wait"},
	"infra-retry": {false, false, false, false, false, false, "runtime-error", "", "blocked", "failed", "backoff", "monitor_wait"},
	"human-gate":  {false, false, true, true, false, false, "safety-gate", "human-gate", "blocked", "partial", "human-gate", "human_gate"},
	"stopped":     {false, false, true, false, false, false, "stop-requested", "none", "done", "partial", "stopped", "monitor_wait"},
	"failed":      {false, false, true, false, false, false, "runtime-error", "none", "blocked", "failed", "failed", "monitor_wait"},
}
var failures = map[string]bool{"none": true, "no-progress": true, "tool-error": true, "runtime-error": true, "rate-limited": true, "provider-overloaded": true, "host-unsupported": true, "budget-exhausted": true, "workspace-mutation": true, "ownership-gate": true, "safety-gate": true, "stop-requested": true}

func Retryable(f string) bool {
	return f == "runtime-error" || f == "tool-error" || f == "rate-limited" || f == "provider-overloaded"
}
func Text(v any) string { return sourceText(v) }
func Strings(v any) []string {
	out := []string{}
	seen := map[string]bool{}
	var values []any
	switch a := v.(type) {
	case []any:
		values = a
	case []string:
		for _, s := range a {
			values = append(values, s)
		}
	}
	for _, v := range values {
		s := Text(v)
		if s != "" && !seen[s] {
			seen[s] = true
			out = append(out, s)
		}
	}
	return out
}
func Normalize(in map[string]any, now time.Time) (Iteration, error) {
	if err := validateStrings(in); err != nil {
		return Iteration{}, err
	}
	session := Text(in["sessionId"])
	if session == "" {
		return Iteration{}, errors.New("solo iteration outcome requires sessionId")
	}
	outcome := Text(in["outcome"])
	row, ok := Consequences[outcome]
	if !ok {
		outcome = "failed"
		row = Consequences[outcome]
	}
	failure := Text(in["failureClass"])
	if !failures[failure] {
		failure = row.Failure
	}
	report := SelfReport{}
	if r, ok := in["selfReport"].(map[string]any); ok {
		report = SelfReport{true, r["progressMade"] == true, Text(r["blockedReason"]), Text(r["summary"])}
	}
	stage := strings.ToLower(Text(in["stage"]))
	switch stage {
	case "research", "requirements", "planning", "development", "validation", "handoff":
	default:
		stage = "development"
	}
	number := 1
	switch n := in["iteration"].(type) {
	case float64:
		if finite(n) && n >= 1 {
			number = int(n)
		}
	case int:
		if n > 0 {
			number = n
		}
	}
	summary := Text(in["summary"])
	if summary == "" {
		summary = "No summary recorded."
	}
	evidence := Strings(in["evidence"])
	changes := Strings(in["keyChanges"])
	next := Text(in["nextAction"])
	if len(evidence) == 0 {
		for _, s := range changes {
			evidence = append(evidence, "changed: "+s)
		}
	}
	if len(evidence) == 0 && next != "" {
		evidence = append(evidence, "next: "+next)
	}
	if len(evidence) == 0 && Text(in["summary"]) != "" {
		evidence = append(evidence, "summary: "+Text(in["summary"]))
	}
	if len(evidence) == 0 {
		s := Text(in["outcome"])
		if s == "" {
			s = "unknown"
		}
		evidence = append(evidence, "outcome: "+s)
	}
	stop := in["shouldStop"] == true || row.Stop
	backoff := Text(in["backoffAction"])
	if backoff == "" {
		backoff = row.Backoff
		if outcome == "infra-retry" {
			backoff = "none"
			if Retryable(failure) {
				backoff = "retry-with-backoff"
			}
		}
	}
	checkpoint := Text(in["checkpointStatus"])
	if checkpoint == "" {
		checkpoint = row.Checkpoint
		if checkpoint == "" {
			checkpoint = "running"
			if stop {
				checkpoint = "done"
			}
		}
	}
	created := Text(in["createdAt"])
	if created == "" {
		created = now.UTC().Format("2006-01-02T15:04:05.000Z")
	}
	return Iteration{1, "solo-harness.iteration", session, number, outcome, Text(in["taskId"]), summary, stage, evidence, changes, Strings(in["keyLearnings"]), next, stop, failure, report, row.Material && report.ProgressMade, backoff, checkpoint, created}, nil
}
func RunStatus(i Iteration) string {
	row, ok := Consequences[i.Outcome]
	if !ok {
		if i.ShouldStop {
			return "done"
		}
		return "running"
	}
	if i.Outcome == "infra-retry" {
		return row.RunStatus
	}
	if i.FailureClass == "ownership-gate" || i.FailureClass == "safety-gate" || row.Operator {
		return "human-gate"
	}
	if row.RunStatus != "" {
		return row.RunStatus
	}
	if i.ShouldStop {
		if i.Outcome == "blocked" {
			return "blocked"
		}
		return "done"
	}
	return "running"
}
func Object(i Iteration) map[string]any {
	b, _ := text16.Marshal(i)
	var m map[string]any
	_ = text16.Unmarshal(b, &m)
	return m
}
