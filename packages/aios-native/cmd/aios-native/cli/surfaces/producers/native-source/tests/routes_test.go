package nativesource_test

import (
	"context"
	"encoding/json"
	catalog "github.com/rexleimo/aios/packages/aios-native/cmd/aios-native/cli/surfaces/producers/native-source/catalog"
	routes "github.com/rexleimo/aios/packages/aios-native/cmd/aios-native/cli/surfaces/producers/native-source/routes"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

func oracleShellArg(value string) string {
	if value == "$PWD" || value == "${PWD##*/}" {
		return `"` + value + `"`
	}
	if regexp.MustCompile(`^[A-Za-z0-9_./:@=-]+$`).MatchString(value) {
		return value
	}
	return "'" + strings.ReplaceAll(value, "'", "'\\''") + "'"
}
func TestActualRoutePlansResolveHomesAndRequireCapabilities(t *testing.T) {
	oracle := original(t)
	manifest, err := catalog.Load(oracle.Root)
	if err != nil {
		t.Fatal(err)
	}
	definitions, err := routes.Load(oracle.Root)
	if err != nil {
		t.Fatal(err)
	}
	target := t.TempDir()
	for _, client := range manifest.Clients {
		layout, ok := definitions.Layouts[client.ID]
		if !ok {
			continue
		}
		t.Run(client.ID, func(t *testing.T) {
			home := t.TempDir()
			operations, err := routes.Plan(context.Background(), oracle.Root, target, "", map[string]string{client.ID: home}, nil, client, func(_ context.Context, id string, args []string) (string, error) {
				quoted := []string{id}
				for _, arg := range args {
					quoted = append(quoted, oracleShellArg(arg))
				}
				return "/actual/native " + strings.Join(quoted, " "), nil
			})
			if err != nil {
				t.Fatal(err)
			}
			if len(operations) != 5 {
				t.Fatal("route plan incomplete")
			}
			for i, operation := range operations {
				want := filepath.Join(home, layout.CommandDir, definitions.Commands[i].Route+"."+layout.Extension)
				if filepath.Join(target, operation.TargetPath) != want {
					t.Fatal("route home override ignored")
				}
				text := operation.Content.CoerceString()
				if strings.Contains(text, "node ") || strings.Contains(text, "scripts/ctx-agent.mjs") || !strings.Contains(text, "/actual/native ") {
					t.Fatal("native route binding left Node bridge or omitted command")
				}
			}
		})
	}
}
func TestCanonicalRoutesMatchOriginalNode(t *testing.T) {
	oracle := original(t)
	definitions, err := routes.Load(oracle.Root)
	if err != nil {
		t.Fatal(err)
	}
	manifest, err := catalog.Load(oracle.Root)
	if err != nil {
		t.Fatal(err)
	}
	for _, row := range oracle.Routes {
		var expected struct{ Client, Route, TargetPath, Content string }
		if err = json.Unmarshal(row, &expected); err != nil {
			t.Fatal(err)
		}
		t.Run(expected.Client+"/"+expected.Route, func(t *testing.T) {
			layout := definitions.Layouts[expected.Client]
			var client catalog.Client
			for _, item := range manifest.Clients {
				if item.ID == expected.Client {
					client = item
				}
			}
			var definition routes.Definition
			for _, item := range definitions.Commands {
				if item.Route == expected.Route {
					definition = item
				}
			}
			entry := filepath.Join(oracle.Root, "scripts", "ctx-agent.mjs")
			args := append([]string{entry}, routes.Arguments(client, layout, definition.Route)...)
			quoted := []string{}
			for _, arg := range args {
				quoted = append(quoted, oracleShellArg(arg))
			}
			body := routes.Render(client.ID, layout, definition, "node "+strings.Join(quoted, " "))
			// Captured command bodies use the original Windows launcher path.
			capturedEntry := oracle.Root + "\\scripts\\ctx-agent.mjs"
			want := strings.ReplaceAll(expected.Content, oracleShellArg(capturedEntry), oracleShellArg(entry))
			if body != want {
				t.Fatalf("route producer bytes differ\ngot:%s\nwant:%s", body, want)
			}
		})
	}
}
