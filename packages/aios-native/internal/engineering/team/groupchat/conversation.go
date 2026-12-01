// Package groupchat coordinates blueprint rounds; invocation belongs to Execution.
package groupchat

import (
	"context"
	"fmt"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/team/dag"
	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
	"strings"
	"sync"
)

type Entry struct {
	Speaker string      `json:"speaker"`
	Role    string      `json:"role"`
	Round   int         `json:"roundNumber"`
	Turn    int         `json:"turnNumber"`
	Handoff dag.Handoff `json:"handoff"`
	Raw     string      `json:"rawOutput"`
	Elapsed int64       `json:"elapsedMs"`
	Routing any         `json:"modelRouting"`
}
type History struct {
	mu      sync.RWMutex
	entries []Entry
}

func (h *History) Entries() []Entry {
	h.mu.RLock()
	defer h.mu.RUnlock()
	return append([]Entry{}, h.entries...)
}
func (h *History) Add(e Entry) Entry {
	h.mu.Lock()
	defer h.mu.Unlock()
	e.Turn = len(h.entries) + 1
	h.entries = append(h.entries, e)
	return e
}
func (h *History) Last() []Entry {
	all := h.Entries()
	out := []Entry{}
	if len(all) == 0 {
		return out
	}
	last := all[len(all)-1].Round
	for _, e := range all {
		if e.Round == last {
			out = append(out, e)
		}
	}
	return out
}

type Round struct {
	Number int      `json:"roundNumber"`
	Roles  []string `json:"roles"`
	Mode   string   `json:"mode"`
	Group  string   `json:"group,omitempty"`
}
type Speaker struct {
	Role string
	Name string
	Item *dag.WorkItem
}
type Request struct {
	Role, Speaker, Task, Context, Session, Root string
	Item                                        *dag.WorkItem
	History                                     *History
	TimeoutMS                                   int64
}
type Response struct {
	ExitCode int
	Handoff  *dag.Handoff
	Raw      string
	Elapsed  int64
	Routing  any
	Error    string
}

// SpeakerPort includes the accepted outer pre/post hook ownership. It must return
// original normalized handoff separately from transcript packet presentation.
type SpeakerPort interface {
	Speak(context.Context, Request) (Response, error)
}
type Config struct {
	MaxRounds        int    `json:"maxRounds"`
	Concurrency      int    `json:"concurrency"`
	TimeoutMS        int64  `json:"timeoutMs"`
	Session          string `json:"sessionId"`
	SpeakerStrategy  string `json:"speakerStrategy,omitempty"`
	TerminationCheck string `json:"terminationCheck,omitempty"`
	normalized       bool
}

func Normalize(c Config) Config {
	if c.normalized {
		return c
	}
	if c.MaxRounds == 0 {
		c.MaxRounds = 10
	}
	c.MaxRounds = min(50, max(1, c.MaxRounds))
	if c.Concurrency == 0 {
		c.Concurrency = 3
	}
	c.Concurrency = min(20, max(1, c.Concurrency))
	if c.TimeoutMS <= 0 {
		c.TimeoutMS = 600000
	}
	c.Session = text16.TrimSpace(c.Session)
	if c.Session == "" {
		c.Session = "groupchat"
	}
	if c.SpeakerStrategy != "blueprint-phases" && c.SpeakerStrategy != "round-robin" && c.SpeakerStrategy != "handoff-target" {
		c.SpeakerStrategy = "blueprint-phases"
	}
	if c.TerminationCheck != "consensus" && c.TerminationCheck != "max-rounds" && c.TerminationCheck != "reviewer-ok" {
		c.TerminationCheck = "consensus"
	}
	return c
}
func Rounds(p dag.Plan) []Round {
	out := []Round{}
	var open *Round
	flush := func() {
		if open != nil {
			open.Number = len(out) + 1
			out = append(out, *open)
			open = nil
		}
	}
	for _, phase := range p.Phases {
		if phase.Mode == "parallel" && phase.Group != nil {
			if open == nil || open.Group != *phase.Group {
				flush()
				open = &Round{Roles: []string{}, Mode: "parallel", Group: *phase.Group}
			}
			open.Roles = append(open.Roles, phase.Role)
			continue
		}
		flush()
		out = append(out, Round{Number: len(out) + 1, Roles: []string{phase.Role}, Mode: phase.Mode})
	}
	flush()
	return out
}
func blocked(status string) bool { return status == "blocked" || status == "needs-input" }
func Select(h *History, rounds []Round, number int) []Speaker {
	last := h.Last()
	if len(last) > 0 {
		hasBlocked := false
		onlyPlanner := true
		for _, e := range last {
			hasBlocked = hasBlocked || blocked(e.Handoff.Status)
			onlyPlanner = onlyPlanner && e.Role == "planner"
		}
		if hasBlocked && !onlyPlanner {
			return []Speaker{{Role: "planner", Name: "planner-replan"}}
		}
	}
	if number > len(rounds) {
		for _, e := range last {
			if blocked(e.Handoff.Status) {
				return []Speaker{{Role: "planner", Name: "planner-replan"}}
			}
		}
		return nil
	}
	r := rounds[number-1]
	if len(r.Roles) == 1 && r.Roles[0] == "implementer" {
		var planner *Entry
		all := h.Entries()
		for n := range all {
			if all[n].Role == "planner" {
				planner = &all[n]
			}
		}
		if planner != nil {
			texts := append(append([]string{}, planner.Handoff.Findings...), planner.Handoff.Recommendations...)
			items := []dag.WorkItem{}
			for _, text := range texts {
				if strings.TrimSpace(text) != "" {
					items = append(items, dag.WorkItem{ID: fmt.Sprintf("wi.%d", len(items)+1), Summary: strings.TrimSpace(text), Type: "general", Source: "planner-findings", Status: "queued", Depends: []string{}, Hints: []string{}})
				}
			}
			if len(items) > 1 {
				out := []Speaker{}
				for n := range items {
					item := items[n]
					out = append(out, Speaker{"implementer", fmt.Sprintf("implementer-wi-%d", n+1), &item})
				}
				return out
			}
		}
	}
	out := []Speaker{}
	for _, role := range r.Roles {
		out = append(out, Speaker{Role: role, Name: role})
	}
	return out
}

type Result struct {
	OK              bool    `json:"ok"`
	Status          string  `json:"status"`
	History         []Entry `json:"conversationHistory"`
	Rounds          int     `json:"totalRounds"`
	Entries         int     `json:"totalEntries"`
	Reason          string  `json:"terminationReason"`
	BlueprintRounds int     `json:"blueprintRounds"`
}

func ExecuteRound(ctx context.Context, port SpeakerPort, h *History, speakers []Speaker, number, concurrency int, base Request) error {
	if port == nil {
		return fmt.Errorf("GroupChat requires a spawnFn")
	}
	done := make(chan Entry, max(1, len(speakers)))
	running, next := 0, 0
	for next < len(speakers) || running > 0 {
		for running < max(1, concurrency) && next < len(speakers) {
			speaker := speakers[next]
			next++
			running++
			go func(s Speaker) {
				entry := Entry{Speaker: s.Name, Role: s.Role, Round: number}
				var response Response
				var failure error
				func() {
					defer func() {
						if v := recover(); v != nil {
							failure = fmt.Errorf("Exception: %v", v)
						}
					}()
					request := base
					request.Role = s.Role
					request.Speaker = s.Name
					request.Item = s.Item
					request.History = h
					response, failure = port.Speak(ctx, request)
				}()
				entry.Raw = response.Raw
				entry.Elapsed = response.Elapsed
				entry.Routing = response.Routing
				if failure == nil && response.ExitCode == 0 && response.Handoff != nil {
					entry.Handoff = *response.Handoff
				} else {
					message := response.Error
					if failure != nil {
						message = "Exception: " + failure.Error()
					}
					if message == "" {
						message = fmt.Sprintf("exit=%d", response.ExitCode)
					}
					entry.Handoff = dag.EmptyHandoff("blocked", s.Role, "planner", "GroupChat task", "Speaker "+s.Name+" failed: "+message)
					entry.Handoff.Questions = []string{message}
					entry.Handoff.Recommendations = []string{"Re-plan needed"}
				}
				// Completion order is observable to subsequent same-round speakers.
				entry = h.Add(entry)
				done <- entry
			}(speaker)
		}
		if running > 0 {
			<-done
			running--
		}
	}
	return ctx.Err()
}
func Run(ctx context.Context, p dag.Plan, c Config, root string, port SpeakerPort) (Result, error) {
	if port == nil {
		return Result{}, fmt.Errorf("GroupChat requires a spawnFn")
	}
	c = Normalize(c)
	rounds := Rounds(p)
	h := &History{}
	number := 1
	status, reason := "running", ""
	for {
		if number > c.MaxRounds {
			status = "blocked"
			reason = fmt.Sprintf("Reached max rounds (%d)", c.MaxRounds)
			break
		}
		last := h.Last()
		complete := len(last) > 0
		lastRound := 0
		for _, e := range last {
			complete = complete && e.Handoff.Status == "completed"
			lastRound = e.Round
		}
		if complete && lastRound >= len(rounds) {
			status = "completed"
			reason = "All phases completed"
			break
		}
		speakers := Select(h, rounds, number)
		if len(speakers) == 0 {
			status = "completed"
			reason = "No more speakers; consensus assumed"
			break
		}
		if err := ExecuteRound(ctx, port, h, speakers, number, c.Concurrency, Request{Task: p.Title, Context: p.Context, Session: c.Session, Root: root, TimeoutMS: c.TimeoutMS}); err != nil {
			return Result{}, err
		}
		number++
	}
	entries := h.Entries()
	return Result{status == "completed", status, entries, number - 1, len(entries), reason, len(rounds)}, nil
}
