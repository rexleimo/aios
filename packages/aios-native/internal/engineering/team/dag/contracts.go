// Package dag implements the local orchestration graph and its scheduler.
package dag

import (
	"context"
	"encoding/json"
	j "github.com/rexleimo/aios/packages/aios-native/internal/interception/jsonvalue"
	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
)

type Phase struct {
	Step           int      `json:"step"`
	ID             string   `json:"id"`
	Role           string   `json:"role"`
	Mode           string   `json:"mode"`
	Group          *string  `json:"group"`
	Label          string   `json:"label"`
	Responsibility string   `json:"responsibility"`
	Ownership      string   `json:"ownership"`
	Editable       bool     `json:"canEditFiles"`
	Prefixes       []string `json:"ownedPathPrefixes"`
	Acceptance     []string `json:"acceptance,omitempty"`
}
type WorkItem struct {
	ID         string   `json:"itemId"`
	Type       string   `json:"type"`
	Title      string   `json:"title"`
	Summary    string   `json:"summary"`
	Source     string   `json:"source"`
	Status     string   `json:"status"`
	Depends    []string `json:"dependsOn"`
	Hints      []string `json:"ownedPathHints"`
	Acceptance string   `json:"acceptance"`
}
type Plan struct {
	Blueprint        string          `json:"blueprint"`
	Description      string          `json:"description"`
	Title            string          `json:"taskTitle"`
	Context          string          `json:"contextSummary"`
	WorkItems        []WorkItem      `json:"workItems"`
	Phases           []Phase         `json:"phases"`
	Serial           bool            `json:"-"`
	ExecutionContext json.RawMessage `json:"executionContext,omitempty"`
	RuntimeClient    string          `json:"-"`
	HasOverlay       bool            `json:"-"`
}
type Launch struct {
	Executor      string          `json:"executor"`
	RequiresModel bool            `json:"requiresModel"`
	ModelRouting  json.RawMessage `json:"modelRouting,omitempty"`
	Agent         string          `json:"agentRefId,omitempty"`
	Inputs        []string        `json:"inputs"`
	OutputType    string          `json:"outputType"`
	Target        string          `json:"handoffTarget,omitempty"`
	WorkRefs      []string        `json:"workItemRefs,omitempty"`
	Editable      bool            `json:"canEditFiles"`
	Prefixes      []string        `json:"ownedPathPrefixes"`
	Prompt        string          `json:"promptSeed"`
	WorkID        string          `json:"workItemId,omitempty"`
	BlockStatuses []string        `json:"blockStatuses,omitempty"`
	Conflict      string          `json:"conflictRule,omitempty"`
}
type Job struct {
	ID      string   `json:"jobId"`
	Type    string   `json:"jobType"`
	Step    *int     `json:"step"`
	PhaseID *string  `json:"phaseId"`
	Role    string   `json:"role"`
	Label   string   `json:"label"`
	Mode    string   `json:"mode"`
	Group   *string  `json:"group"`
	Depends []string `json:"dependsOn"`
	Status  string   `json:"status"`
	Outputs []string `json:"outputs"`
	Launch  Launch   `json:"launchSpec"`
}
type QueueEntry struct {
	ID      string   `json:"queueId"`
	PhaseID string   `json:"phaseId"`
	Role    string   `json:"role"`
	ItemID  string   `json:"itemId"`
	JobID   string   `json:"jobId"`
	Depends []string `json:"dependsOn"`
	Status  string   `json:"status"`
}
type Queue struct {
	Enabled bool         `json:"enabled"`
	Max     int          `json:"maxParallel"`
	Entries []QueueEntry `json:"entries"`
}
type Dispatch struct {
	Mode            string             `json:"mode"`
	Ready           bool               `json:"readyForExecution"`
	WorkItems       []WorkItem         `json:"workItems"`
	Queue           Queue              `json:"workItemQueue"`
	Notes           []string           `json:"notes"`
	PhaseExecutor   json.RawMessage    `json:"phaseExecutor,omitempty"`
	Executors       *[]string          `json:"executorRegistry,omitempty"`
	ExecutorDetails *[]json.RawMessage `json:"executorDetails,omitempty"`
	MergeGate       json.RawMessage    `json:"mergeGate,omitempty"`
	Jobs            []Job              `json:"jobs"`
	Seeds           []Run              `json:"seedJobRuns,omitempty"`
}
type Handoff struct {
	SchemaVersion   int      `json:"schemaVersion"`
	Status          string   `json:"status"`
	From            string   `json:"fromRole"`
	To              string   `json:"toRole"`
	Task            string   `json:"taskTitle"`
	Context         string   `json:"contextSummary"`
	Findings        []string `json:"findings"`
	Files           []string `json:"filesTouched"`
	Questions       []string `json:"openQuestions"`
	Recommendations []string `json:"recommendations"`
}
type Output struct {
	Type        string         `json:"outputType"`
	Payload     *Handoff       `json:"payload,omitempty"`
	Error       string         `json:"error,omitempty"`
	Raw         string         `json:"rawOutput,omitempty"`
	RawPresent  bool           `json:"-"`
	MergeResult map[string]any `json:"mergeResult,omitempty"`
}
type InputSummary struct {
	Count int      `json:"dependencyCount"`
	Types []string `json:"inputTypes"`
}
type Run struct {
	ID           string          `json:"jobId"`
	Type         string          `json:"jobType"`
	Role         string          `json:"role"`
	Executor     string          `json:"executor"`
	Label        string          `json:"executorLabel"`
	Depends      []string        `json:"dependsOn"`
	Status       string          `json:"status"`
	Elapsed      *int64          `json:"elapsedMs,omitempty"`
	Cost         json.RawMessage `json:"cost,omitempty"`
	ModelRouting json.RawMessage `json:"modelRouting,omitempty"`
	RoutedClient string          `json:"routedClientId,omitempty"`
	Attempts     *int            `json:"attempts,omitempty"`
	Input        InputSummary    `json:"inputSummary"`
	Output       Output          `json:"output"`
}

// PhasePort settles every owned process, reader and waiter before returning.
// A callback rejection propagates after all concurrently started work settles.
type PhasePort interface {
	ExecutePhase(context.Context, Plan, Job, Phase, []Run) (Run, error)
}
type SnapshotPort interface {
	Snapshot(context.Context, Job, Phase) error
}

func (l Launch) MarshalJSON() ([]byte, error) {
	type plain Launch
	raw, err := text16.Marshal(plain(l))
	if err != nil {
		return nil, err
	}
	value, err := j.Parse(raw)
	if err != nil {
		return nil, err
	}
	if l.OutputType == "merged-handoff" {
		value.Set("canEditFiles", j.Value{})
		value.Set("ownedPathPrefixes", j.Value{})
	}
	return j.Stringify(value, 0)
}
