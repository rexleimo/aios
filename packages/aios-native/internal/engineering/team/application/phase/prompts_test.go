package phase_test

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/team/application/phase"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/team/dag"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/team/operations"
)

type sourceMaterials struct {
	agent    string
	briefs   map[string]struct{ Output string }
	sections map[string]string
}

func (s sourceMaterials) AgentPrompt(context.Context, string, string) (string, error) {
	return s.agent, nil
}
func (s sourceMaterials) RoutingSection(_ context.Context, raw []byte) (string, error) {
	var route struct{ ModelID, Role, TaskType string }
	if err := json.Unmarshal(raw, &route); err != nil {
		return "", err
	}
	return s.sections[strings.Join([]string{route.ModelID, route.Role, route.TaskType}, "|")], nil
}
func (s sourceMaterials) DispatchBrief(_ context.Context, in phase.BriefRequest) (string, error) {
	return s.briefs[in.WorkItem].Output, nil
}

func TestPhasePromptsMatchActualOriginalPublicSource(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join(os.Getenv("TEAM_COMPLETION_SANDBOX"), "route-source-fixtures.json"))
	if err != nil {
		t.Fatal(err)
	}
	var fixture struct {
		Briefs      map[string]struct{ Output string }
		PromptCases []struct {
			Agent          struct{ SystemPrompt string }
			Plan           dag.Plan
			Job            dag.Job
			Phase          dag.Phase
			DependencyRuns []dag.Run
			RexBinding     operations.Binding
			Expected       phase.Prepared
		}
	}
	if err := json.Unmarshal(raw, &fixture); err != nil {
		t.Fatal(err)
	}
	routingRaw, err := os.ReadFile(filepath.Join(os.Getenv("TEAM_COMPLETION_SANDBOX"), "route-source-routing.json"))
	if err != nil {
		t.Fatal(err)
	}
	var routing struct{ Sections map[string]string }
	if err := json.Unmarshal(routingRaw, &routing); err != nil {
		t.Fatal(err)
	}
	if len(fixture.PromptCases) != 6 {
		t.Fatal("actual six source phases required")
	}
	for _, c := range fixture.PromptCases {
		t.Run(c.Job.ID, func(t *testing.T) {
			actual, err := (phase.Prompts{Materials: sourceMaterials{agent: c.Agent.SystemPrompt, briefs: fixture.Briefs, sections: routing.Sections}}).Build(context.Background(), c.Plan, c.Job, c.Phase, c.DependencyRuns, &c.RexBinding)
			if err != nil {
				t.Fatal(err)
			}
			for _, pair := range []struct{ name, actual, expected string }{{"system", actual.System, c.Expected.System}, {"user", actual.User, c.Expected.User}} {
				if pair.actual != pair.expected {
					i := 0
					for i < len(pair.actual) && i < len(pair.expected) && pair.actual[i] == pair.expected[i] {
						i++
					}
					t.Fatalf("%s original source byte mismatch at %d\nactual=%q\nsource=%q", pair.name, i, pair.actual[max(0, i-50):min(len(pair.actual), i+200)], pair.expected[max(0, i-50):min(len(pair.expected), i+200)])
				}
			}
			if strings.Contains(actual.System, "remove this") || !strings.Contains(actual.User, "DELIVERED-CONTEXT") {
				t.Fatal("source contract stripping/delivered instructions lost")
			}
		})
	}
}
