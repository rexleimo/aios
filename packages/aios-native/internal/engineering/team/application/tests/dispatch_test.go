package team_test

import (
	"context"
	"errors"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/team/dag"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/team/groupchat"
	"sync"
	"testing"
	"time"
)

type phaseFunc func(context.Context, dag.Plan, dag.Job, dag.Phase, []dag.Run) (dag.Run, error)

func (f phaseFunc) ExecutePhase(c context.Context, p dag.Plan, j dag.Job, ph dag.Phase, r []dag.Run) (dag.Run, error) {
	return f(c, p, j, ph, r)
}
func controlledGraph() (dag.Plan, dag.Dispatch) {
	p := dag.Plan{Title: "synthetic", Phases: []dag.Phase{}}
	d := dag.Dispatch{Jobs: []dag.Job{}}
	for n, id := range []string{"a", "b", "c"} {
		phase := dag.Phase{ID: id, Role: "implementer"}
		p.Phases = append(p.Phases, phase)
		deps := []string{}
		if n == 2 {
			deps = []string{"a", "b"}
		}
		v := id
		d.Jobs = append(d.Jobs, dag.Job{ID: id, Type: "phase", PhaseID: &v, Role: "implementer", Depends: deps, Launch: dag.Launch{OutputType: "handoff", Inputs: []string{}}})
	}
	return p, d
}
func completed(p dag.Plan, j dag.Job) dag.Run {
	h := dag.EmptyHandoff("completed", j.Role, "next-phase", p.Title, "fixture")
	return dag.Run{ID: j.ID, Type: j.Type, Role: j.Role, Status: "completed", Output: dag.Output{Type: "handoff", Payload: &h}}
}
func TestDispatchDependencyCapAndOrder(t *testing.T) {
	p, d := controlledGraph()
	var mu sync.Mutex
	active, peak := 0, 0
	finished := map[string]bool{}
	port := phaseFunc(func(ctx context.Context, p dag.Plan, j dag.Job, _ dag.Phase, _ []dag.Run) (dag.Run, error) {
		mu.Lock()
		active++
		peak = max(peak, active)
		if j.ID == "c" && (!finished["a"] || !finished["b"]) {
			t.Error("dependency started early")
		}
		mu.Unlock()
		if j.ID == "a" {
			time.Sleep(20 * time.Millisecond)
		} else {
			time.Sleep(time.Millisecond)
		}
		mu.Lock()
		finished[j.ID] = true
		active--
		mu.Unlock()
		return completed(p, j), nil
	})
	runs, err := (dag.Scheduler{Phases: port}).Run(context.Background(), p, d, 2)
	if err != nil {
		t.Fatal(err)
	}
	if peak != 2 {
		t.Fatal("concurrency not exercised", peak)
	}
	if len(runs) != 3 || runs[0].ID != "a" || runs[1].ID != "b" || runs[2].ID != "c" {
		t.Fatal(runs)
	}
}
func TestDispatchBoundaryAndFailure(t *testing.T) {
	p, d := controlledGraph()
	d.Jobs[0].Depends = []string{"missing"}
	runs, err := (dag.Scheduler{}).Run(context.Background(), p, d, 2)
	if err == nil {
		t.Fatal("concurrent real start rejection must propagate", runs)
	}
	d.Jobs = d.Jobs[:1]
	runs, err = (dag.Scheduler{}).Run(context.Background(), p, d, 2)
	if err != nil || runs[0].Output.Error != "Unresolved job dependency cycle" {
		t.Fatal(runs, err)
	}
	p, d = controlledGraph()
	d.Seeds = []dag.Run{{ID: "a", Status: "completed"}, {ID: "b", Status: "blocked"}}
	d.Jobs = d.Jobs[2:]
	runs, err = (dag.Scheduler{}).Run(context.Background(), p, d, 2)
	if err != nil || runs[0].Status != "blocked" {
		t.Fatal(runs, err)
	}
}
func TestDispatchRejectDrainsConcurrentCallbacks(t *testing.T) {
	p, d := controlledGraph()
	started := make(chan struct{})
	joined := make(chan struct{})
	port := phaseFunc(func(ctx context.Context, p dag.Plan, j dag.Job, _ dag.Phase, _ []dag.Run) (dag.Run, error) {
		if j.ID == "a" {
			<-started
			return dag.Run{}, errors.New("fixture start failure")
		}
		close(started)
		<-ctx.Done()
		close(joined)
		return dag.Run{}, ctx.Err()
	})
	_, err := (dag.Scheduler{Phases: port}).Run(context.Background(), p, d, 2)
	if err == nil {
		t.Fatal("rejection swallowed")
	}
	select {
	case <-joined:
	default:
		t.Fatal("returned before active callback joined")
	}
}

type speakerFunc func(context.Context, groupchat.Request) (groupchat.Response, error)

func (f speakerFunc) Speak(c context.Context, r groupchat.Request) (groupchat.Response, error) {
	return f(c, r)
}
func TestGroupchatRoundsAndFailures(t *testing.T) {
	p, err := dag.Blueprint(dag.BlueprintJSON, "feature", "synthetic", "", nil)
	if err != nil {
		t.Fatal(err)
	}
	port := speakerFunc(func(ctx context.Context, r groupchat.Request) (groupchat.Response, error) {
		h := dag.EmptyHandoff("completed", r.Role, "complete", r.Task, "fixture")
		return groupchat.Response{ExitCode: 0, Handoff: &h, Raw: "original"}, nil
	})
	result, err := groupchat.Run(context.Background(), p, groupchat.Config{}, "", port)
	if err != nil || !result.OK || result.Rounds != 3 || result.Entries != 4 {
		t.Fatal(result, err)
	}
	limited, err := groupchat.Run(context.Background(), p, groupchat.Config{MaxRounds: 1, Concurrency: 20}, "", port)
	if err != nil || limited.OK || limited.Status != "blocked" {
		t.Fatal(limited, err)
	}
	failed := speakerFunc(func(context.Context, groupchat.Request) (groupchat.Response, error) {
		return groupchat.Response{}, errors.New("fixture speaker failure")
	})
	blocked, err := groupchat.Run(context.Background(), p, groupchat.Config{MaxRounds: 2}, "", failed)
	if err != nil || blocked.OK || blocked.History[0].Handoff.Status != "blocked" {
		t.Fatal(blocked, err)
	}
}
