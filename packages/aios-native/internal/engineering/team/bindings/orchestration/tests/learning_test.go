package orchestration_test

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"github.com/rexleimo/aios/packages/aios-native/internal/contextdb/store"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/team/bindings/orchestration/learning"
	j "github.com/rexleimo/aios/packages/aios-native/internal/interception/jsonvalue"
)

type fixtureRegistry struct {
	runtime, provider string
	team              bool
}

func (f fixtureRegistry) FromRuntime(_ context.Context, runtime string) (string, bool, error) {
	if runtime != f.runtime {
		return "", false, nil
	}
	return f.provider, f.team, nil
}
func withoutGeneratedAt(value any) any {
	switch v := value.(type) {
	case map[string]any:
		out := map[string]any{}
		for key, item := range v {
			if key == "generatedAt" {
				out[key] = "<clock>"
			} else {
				out[key] = withoutGeneratedAt(item)
			}
		}
		return out
	case []any:
		out := []any{}
		for _, item := range v {
			out = append(out, withoutGeneratedAt(item))
		}
		return out
	default:
		return value
	}
}

func TestLearningFullOriginalNodeReportsFromActualCanonicalStores(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join(os.Getenv("TEAM_COMPLETION_SANDBOX"), "learning-source-fixtures.json"))
	if err != nil {
		t.Fatal(err)
	}
	var fixture struct {
		Cases []struct {
			Name, Root, Session, Agent, Provider string
			Limit                                int
			TeamSupported                        bool
			Expected                             json.RawMessage
			Error                                *struct{ Name, Message string }
		}
	}
	if err = json.Unmarshal(raw, &fixture); err != nil {
		t.Fatal(err)
	}
	if len(fixture.Cases) != 8 {
		t.Fatal("eight original source cases required")
	}
	for _, c := range fixture.Cases {
		t.Run(c.Name, func(t *testing.T) {
			data, err := store.Open(store.Config{Workspace: c.Root, Env: map[string]string{"AIOS_PROJECT_STATE_DIR": filepath.Join(c.Root, ".aios"), "HOME": c.Root, "USERPROFILE": c.Root}})
			if err != nil {
				t.Fatal(err)
			}
			defer data.Close()
			actual, err := learning.Build(context.Background(), data, c.Session, c.Limit, time.UnixMilli(1700000000000), fixtureRegistry{runtime: c.Agent, provider: c.Provider, team: c.TeamSupported})
			if c.Error != nil {
				if err == nil {
					t.Fatal("original source rejected malformed JSONL but native silently accepted it")
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			encoded, err := j.Stringify(actual, 0)
			if err != nil {
				t.Fatal(err)
			}
			var got, want any
			if err = json.Unmarshal(encoded, &got); err != nil {
				t.Fatal(err)
			}
			if err = json.Unmarshal(c.Expected, &want); err != nil {
				t.Fatal(err)
			}
			got, want = withoutGeneratedAt(got), withoutGeneratedAt(want)
			if !reflect.DeepEqual(got, want) {
				gotJSON, _ := json.MarshalIndent(got, "", "  ")
				wantJSON, _ := json.MarshalIndent(want, "", "  ")
				t.Fatalf("complete original source report mismatch\nnative=%s\nsource=%s", gotJSON, wantJSON)
			}
		})
	}
}
