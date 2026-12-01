package nativesource_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	agents "github.com/rexleimo/aios/packages/aios-native/cmd/aios-native/cli/surfaces/producers/native-source/agents"
	catalog "github.com/rexleimo/aios/packages/aios-native/cmd/aios-native/cli/surfaces/producers/native-source/catalog"
	v "github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/application/configuration/values"
)

func TestCanonicalAgentsMatchOriginalNode(t *testing.T) {
	oracle := original(t)
	manifest, err := catalog.Load(oracle.Root)
	if err != nil {
		t.Fatal(err)
	}
	source, err := agents.Load(oracle.Root, manifest.Clients)
	if err != nil {
		t.Fatal(err)
	}
	for _, row := range oracle.Agents {
		var expected struct {
			Client, ID string
			Agent      json.RawMessage
			Rendered   struct{ TargetRelPath, Content string }
		}
		if err = json.Unmarshal(row, &expected); err != nil {
			t.Fatal(err)
		}
		t.Run(expected.Client+"/"+expected.ID, func(t *testing.T) {
			actual := source.ByID[expected.ID]
			if actual == nil {
				t.Fatal("missing canonical agent")
			}
			want, err := v.Parse(expected.Agent)
			if err != nil {
				t.Fatal(err)
			}
			for _, key := range want.Keys() {
				a, _ := actual.Get(key).Encode("", false)
				b, _ := want.Get(key).Encode("", false)
				if string(a) != string(b) {
					t.Fatalf("canonical agent field %s differs", key)
				}
			}
			file, body, err := agents.Render(expected.Client, actual)
			if err != nil {
				t.Fatal(err)
			}
			if file != expected.Rendered.TargetRelPath || body != expected.Rendered.Content {
				t.Fatalf("exact agent bytes differ for %s\ngot:%s\nwant:%s", file, body, expected.Rendered.Content)
			}
		})
	}
}
func TestAgentPlansPreserveUnmanagedAndClassifyStaleOwnership(t *testing.T) {
	oracle := original(t)
	manifest, err := catalog.Load(oracle.Root)
	if err != nil {
		t.Fatal(err)
	}
	canonical, err := agents.Load(oracle.Root, manifest.Clients)
	if err != nil {
		t.Fatal(err)
	}
	var client catalog.Client
	for _, item := range manifest.Clients {
		if item.ID == "opencode" {
			client = item
		}
	}
	for _, scenario := range []string{"stale-owned", "unmanaged-collision", "malformed-owned"} {
		t.Run(scenario, func(t *testing.T) {
			target := t.TempDir()
			dir := filepath.Join(target, client.AgentRoot)
			if err := os.MkdirAll(dir, 0755); err != nil {
				t.Fatal(err)
			}
			name, body := "user.md", "# User agent\n"
			if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0600); err != nil {
				t.Fatal(err)
			}
			switch scenario {
			case "stale-owned":
				agent := canonical.ByID["rex-planner"].Clone()
				agent.Set("name", v.NewString("old-agent"))
				_, body, err = agents.Render(client.ID, agent)
				if err != nil {
					t.Fatal(err)
				}
				name = "old-agent.md"
			case "unmanaged-collision":
				name = "rex-planner.md"
				body = "# user-owned planner\n"
			case "malformed-owned":
				name = "rex-planner.md"
				body = agents.Begin + "\nmalformed\n"
			}
			file := filepath.Join(dir, name)
			if err = os.WriteFile(file, []byte(body), 0600); err != nil {
				t.Fatal(err)
			}
			operations, err := agents.Plan(oracle.Root, target, client, manifest.Clients, "install")
			if scenario != "stale-owned" {
				if err == nil {
					t.Fatal("conflicting agent source accepted")
				}
			} else {
				if err != nil {
					t.Fatal(err)
				}
				removed := 0
				for _, operation := range operations {
					if operation.Kind == agents.RemoveKind {
						removed++
						if !strings.HasSuffix(operation.TargetPath, "old-agent.md") || operation.Content.CoerceString() != body {
							t.Fatal("stale ownership plan lost original bytes")
						}
					}
				}
				if removed != 1 {
					t.Fatal("stale agent not represented in plan")
				}
			}
			after, err := os.ReadFile(file)
			if err != nil || string(after) != body {
				t.Fatal("pure agent plan mutated target")
			}
			after, err = os.ReadFile(filepath.Join(dir, "user.md"))
			if err != nil || string(after) != "# User agent\n" {
				t.Fatal("pure agent plan altered unmanaged file")
			}
		})
	}
}
