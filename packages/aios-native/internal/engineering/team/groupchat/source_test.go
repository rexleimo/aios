package groupchat

import (
	"encoding/json"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/team/dag"
	j "github.com/rexleimo/aios/packages/aios-native/internal/interception/jsonvalue"
	"os"
	"testing"
)

type sourceVector struct{ Input, Expected json.RawMessage }

func sourceEqual(t *testing.T, actual, expected []byte) {
	t.Helper()
	a, err := j.Parse(actual)
	if err != nil {
		t.Fatal(err)
	}
	b, err := j.Parse(expected)
	if err != nil {
		t.Fatal(err)
	}
	left, _ := j.Stringify(a, 0)
	right, _ := j.Stringify(b, 0)
	if string(left) != string(right) {
		t.Fatalf("actual %s\nexpected %s", left, right)
	}
}
func TestDialogueSourceOracles(t *testing.T) {
	raw, err := os.ReadFile("tests/data/source.json")
	if err != nil {
		t.Fatal(err)
	}
	var data map[string][]sourceVector
	if err = json.Unmarshal(raw, &data); err != nil {
		t.Fatal(err)
	}
	for _, kind := range []string{"roles", "conversations", "systems", "handoffs", "extracts"} {
		t.Run(kind, func(t *testing.T) {
			for _, vector := range data[kind] {
				var result any
				switch kind {
				case "roles":
					var in struct {
						Role, TaskTitle, ContextSummary string
						WorkItems                       []dag.WorkItem
						ExecutionContext                struct{ Text string }
					}
					if err = json.Unmarshal(vector.Input, &in); err != nil {
						t.Fatal(err)
					}
					result = RolePrompt(PromptInput{Role: in.Role, Task: in.TaskTitle, Context: in.ContextSummary, Delivered: in.ExecutionContext.Text, Items: in.WorkItems})
				case "conversations":
					var in struct {
						History                     []Entry
						CurrentRole, CurrentSpeaker string
					}
					if err = json.Unmarshal(vector.Input, &in); err != nil {
						t.Fatal(err)
					}
					result = ConversationPrompt(in.History, in.CurrentRole, in.CurrentSpeaker)
				case "systems":
					var in struct {
						Agent            struct{ Role, HandoffTarget, SystemPrompt string }
						RolePinnedMemory string
					}
					if err = json.Unmarshal(vector.Input, &in); err != nil {
						t.Fatal(err)
					}
					result = SystemPrompt(SystemInput{AgentPrompt: in.Agent.SystemPrompt, AgentRole: in.Agent.Role, Target: in.Agent.HandoffTarget, Pinned: in.RolePinnedMemory})
				case "handoffs":
					value, parseErr := j.Parse(vector.Input)
					if parseErr != nil {
						t.Fatal(parseErr)
					}
					result = dag.NormalizeHandoff(value)
				case "extracts":
					var in string
					if err = json.Unmarshal(vector.Input, &in); err != nil {
						t.Fatal(err)
					}
					value := extractHandoff(in)
					if value != nil {
						result = *value
					}
				}
				actual, marshalErr := json.Marshal(result)
				if marshalErr != nil {
					t.Fatal(marshalErr)
				}
				sourceEqual(t, actual, vector.Expected)
			}
			t.Logf("%d exact copied Node source vectors", len(data[kind]))
		})
	}
}
