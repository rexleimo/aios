package team_test

import (
	"encoding/json"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/team/dag"
	"os"
	"reflect"
	"testing"
)

func equal(t *testing.T, got, want any) {
	t.Helper()
	a, _ := json.Marshal(got)
	b, _ := json.Marshal(want)
	var x, y any
	_ = json.Unmarshal(a, &x)
	_ = json.Unmarshal(b, &y)
	if !reflect.DeepEqual(x, y) {
		t.Fatalf("actual %s\nexpected %s", a, b)
	}
}
func TestTeamSourceOracles(t *testing.T) {
	raw, err := os.ReadFile("data/source.json")
	if err != nil {
		t.Fatal(err)
	}
	var data struct {
		Plans []struct {
			Input    struct{ Blueprint, TaskTitle, ContextSummary string }
			Expected any
		}
		Queues []struct {
			Input struct {
				Phase    dag.Phase
				Items    []dag.WorkItem
				Upstream []string `json:"upstreamJobIds"`
				Max      int      `json:"maxParallel"`
			}
			Expected any
		}
		Files []struct {
			Payload  dag.Handoff
			Phase    dag.Phase
			Expected any
		}
		Merges []struct {
			Handoffs []dag.Handoff
			Expected any
		}
	}
	if err = json.Unmarshal(raw, &data); err != nil {
		t.Fatal(err)
	}
	t.Run("plans", func(t *testing.T) {
		for _, v := range data.Plans {
			p, err := dag.Blueprint(dag.BlueprintJSON, v.Input.Blueprint, v.Input.TaskTitle, v.Input.ContextSummary, nil)
			if err != nil {
				t.Fatal(err)
			}
			d, err := dag.LocalPlan(p)
			if err != nil {
				t.Fatal(err)
			}
			projection := []map[string]any{}
			for _, j := range d.Jobs {
				prefixes := j.Launch.Prefixes
				if prefixes == nil {
					prefixes = []string{}
				}
				refs := j.Launch.WorkRefs
				if refs == nil {
					refs = []string{}
				}
				projection = append(projection, map[string]any{"jobId": j.ID, "jobType": j.Type, "dependsOn": j.Depends, "mode": j.Mode, "ownedPathPrefixes": prefixes, "workItemRefs": refs})
			}
			equal(t, projection, v.Expected)
		}
	})
	t.Run("TEAM-DAG-01", func(t *testing.T) {
		for _, v := range data.Queues {
			equal(t, dag.BoundedQueue(v.Input.Phase, v.Input.Items, v.Input.Upstream, v.Input.Max), v.Expected)
		}
	})
	t.Run("TEAM-FILES-01", func(t *testing.T) {
		for _, v := range data.Files {
			equal(t, dag.FilePolicy(v.Payload, v.Phase, dag.Job{}), v.Expected)
		}
	})
	t.Run("merge", func(t *testing.T) {
		for _, v := range data.Merges {
			r, err := dag.MergeHandoffs(v.Handoffs)
			if err != nil {
				t.Fatal(err)
			}
			equal(t, r, v.Expected)
		}
	})
}
