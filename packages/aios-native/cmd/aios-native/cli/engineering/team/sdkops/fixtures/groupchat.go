package fixtures

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"sync"

	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/team/dag"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/team/groupchat"
	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
)

// GroupchatInput is the original finite groupchat fixture surface: a blueprint
// or prompt plus explicit speaker behavior. It never supplies round selection,
// bounds normalization or termination policy.
type GroupchatInput struct {
	Blueprint         string   `json:"blueprint"`
	Speakers          string   `json:"speakers"`
	FixtureStatus     string   `json:"fixtureStatus"`
	MaxRounds         int      `json:"maxRounds"`
	Concurrency       int      `json:"concurrency"`
	PlannerReplan     bool     `json:"plannerReplan"`
	SpeakerFailure    string   `json:"speakerFailure"`
	Prompt            string   `json:"prompt"`
	CompressionRefs   *bool    `json:"compressionRefs"`
	FixtureMode       string   `json:"fixtureMode"`
	CompletionOrder   []string `json:"sameRoundCompletionOrder"`
	RequiredHookFault string   `json:"requiredHookFailure"`
}

type GroupchatResult struct {
	Status          string           `json:"status"`
	Result          groupchat.Result `json:"result"`
	Normalized      groupchat.Config `json:"normalizedConfig"`
	Prompts         []string         `json:"speakerPrompts"`
	HookCalls       []string         `json:"hookCalls"`
	CompletionOrder []string         `json:"completionOrder"`
	ReplayAttempts  int              `json:"replayAttempts"`
	Rejected        bool             `json:"operationRejected"`
}

type groupchatSpeakers struct {
	mu              sync.Mutex
	failure         string
	packetMode      bool
	inline          string
	hookFault       string
	completionOrder []string
	secondDone      chan struct{}
	once            sync.Once
	prompts         []string
	hookCalls       []string
	replayAttempts  int
	rejected        bool
}

func (s *groupchatSpeakers) notePrompt(task string) {
	s.mu.Lock()
	s.prompts = append(s.prompts, task)
	s.mu.Unlock()
}

func (s *groupchatSpeakers) hook(name string) {
	s.mu.Lock()
	s.hookCalls = append(s.hookCalls, name)
	s.mu.Unlock()
}

func (s *groupchatSpeakers) completed(speaker string) {
	s.mu.Lock()
	s.completionOrder = append(s.completionOrder, speaker)
	s.mu.Unlock()
}

func (s *groupchatSpeakers) Speak(ctx context.Context, request groupchat.Request) (groupchat.Response, error) {
	s.notePrompt(request.Task)
	s.hook("pre")
	if s.failure == "throw" {
		panic("finite speaker failure")
	}
	if s.hookFault == "post_receive" {
		s.hook("post_receive")
		s.mu.Lock()
		s.rejected = true
		s.mu.Unlock()
		return groupchat.Response{ExitCode: 1, Error: "required post_receive hook failed"}, nil
	}
	if request.Speaker == "first" && s.secondDone != nil {
		<-s.secondDone
	}
	s.hook("launch")
	var handoff dag.Handoff
	if s.packetMode {
		handoff = dag.EmptyHandoff("completed", request.Role, "next-phase", request.Task, "packet-only transcript")
	} else {
		handoff = dag.EmptyHandoff("completed", request.Role, "next-phase", request.Task, "finite "+request.Role+" result")
		handoff.Findings = []string{"finite finding", "second finding"}
	}
	raw := ""
	if s.inline != "" {
		raw = s.inline
	} else {
		raw = `{"type":"aios.compact_packet","handoff":{"status":"completed"}}`
	}
	s.completed(request.Speaker)
	if request.Speaker == "second" && s.secondDone != nil {
		s.once.Do(func() { close(s.secondDone) })
	}
	s.hook("post")
	return groupchat.Response{ExitCode: 0, Handoff: &handoff, Raw: raw}, nil
}

func groupchatPhases(blueprint string) []dag.Phase {
	switch blueprint {
	case "feature":
		return []dag.Phase{{ID: "plan", Role: "planner", Mode: "sequential"}, {ID: "build", Role: "implementer", Mode: "sequential"}, {ID: "review", Role: "reviewer", Mode: "sequential"}}
	}
	return []dag.Phase{{ID: "build", Role: "implementer", Mode: "sequential"}}
}

// Groupchat drives the canonical groupchat.Run over a finite speaker fixture.
func Groupchat(raw json.RawMessage) (GroupchatResult, error) {
	var in GroupchatInput
	if err := text16.Unmarshal(raw, &in); err != nil {
		return GroupchatResult{}, err
	}
	speakers := &groupchatSpeakers{failure: in.SpeakerFailure, hookFault: in.RequiredHookFault}
	config := groupchat.Config{MaxRounds: in.MaxRounds, Concurrency: in.Concurrency, Session: "synthetic"}
	var plan dag.Plan
	leaf := in.Prompt != "" || len(in.CompletionOrder) > 0 || in.CompressionRefs != nil || in.RequiredHookFault != ""
	switch {
	case leaf:
		title := in.Prompt
		if title == "" {
			title = "EXECUTABLE-TASK"
		}
		if len(in.CompletionOrder) > 0 {
			group := "round"
			plan = dag.Plan{Title: title, Phases: []dag.Phase{
				{ID: "first", Role: "first", Mode: "parallel", Group: &group},
				{ID: "second", Role: "second", Mode: "parallel", Group: &group},
			}}
			speakers.secondDone = make(chan struct{})
		} else {
			plan = dag.Plan{Title: title, Phases: []dag.Phase{{ID: "build", Role: "implementer", Mode: "sequential"}}}
		}
		speakers.packetMode = in.CompressionRefs == nil || *in.CompressionRefs
		if in.CompressionRefs != nil && !*in.CompressionRefs {
			speakers.packetMode = false
			speakers.inline = "INLINE-OUTPUT retained verbatim"
		}
	default:
		blueprint := in.Blueprint
		if blueprint == "" {
			blueprint = "feature"
		}
		plan = dag.Plan{Title: "Original feature blueprint", Phases: groupchatPhases(blueprint)}
	}
	result, err := groupchat.Run(context.Background(), plan, config, "", speakers)
	if err != nil && !speakers.rejected {
		return GroupchatResult{}, err
	}
	speakers.mu.Lock()
	out := GroupchatResult{
		Status:          result.Status,
		Result:          result,
		Normalized:      groupchat.Normalize(config),
		Prompts:         append([]string{}, speakers.prompts...),
		HookCalls:       append([]string{}, speakers.hookCalls...),
		CompletionOrder: append([]string{}, speakers.completionOrder...),
		ReplayAttempts:  speakers.replayAttempts,
		Rejected:        speakers.rejected,
	}
	speakers.mu.Unlock()
	if strings.TrimSpace(in.SpeakerFailure) == "throw" && len(out.Result.History) == 0 {
		return GroupchatResult{}, errors.New("speaker failure retained no blocked handoff")
	}
	return out, nil
}
