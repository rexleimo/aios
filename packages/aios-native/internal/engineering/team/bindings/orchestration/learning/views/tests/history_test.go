package views_test

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	cli "github.com/rexleimo/aios/packages/aios-native/cmd/aios-native/cli/engineering/team"
	executioncontext "github.com/rexleimo/aios/packages/aios-native/internal/engineering/execution/lifecycle"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/team"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/team/application"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/team/bindings/orchestration/learning/views"
	j "github.com/rexleimo/aios/packages/aios-native/internal/interception/jsonvalue"
	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
)

func TestActualHistoryCanonicalSessionsAndSourceFilteringThroughPublicSDK(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join(os.Getenv("TEAM_COMPLETION_SANDBOX"), "history-public-source-fixtures.json"))
	if err != nil {
		t.Fatal(err)
	}
	fixture, err := j.Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	var registry providerFixture
	if err = text16.Unmarshal(raw, &registry); err != nil {
		t.Fatal(err)
	}
	for _, row := range fixture.Get("cases").Items {
		t.Run(row.Get("name").Text, func(t *testing.T) {
			root := t.TempDir()
			copyTree(t, row.Get("nativeRoot").Text, root)
			data := &executioncontext.Context{Workspace: root, Env: map[string]string{"AIOS_PROJECT_ROOT": root, "AIOS_PROJECT_STATE_DIR": filepath.Join(root, ".aios"), "AIOS_NO_WORKSPACE_REGISTRY": "1"}}
			defer data.Close()
			at, err := time.Parse(time.RFC3339Nano, row.Get("now").Text)
			if err != nil {
				t.Fatal(err)
			}
			owner := &views.Operations{Context: data, Registry: registry, Now: func() time.Time { return at }}
			request, _ := j.Stringify(j.Obj(j.Field("schemaVersion", j.Num(1)), j.Field("op", j.Str("team-history")), j.Field("inputs", row.Get("options"))), 0)
			var output bytes.Buffer
			if err = cli.SDK(context.Background(), bytes.NewReader(request), &output, team.Application{Operations: owner}); err != nil {
				t.Fatal(err)
			}
			value, err := j.Parse(output.Bytes())
			if err != nil {
				t.Fatal(err)
			}
			actual, _ := j.Stringify(value, 0)
			expected, _ := j.Stringify(row.Get("expected"), 0)
			if !bytes.Equal(actual, expected) {
				t.Fatalf("original public return native=%s source=%s", actual, expected)
			}
			historyOwner, ok := any(owner).(interface {
				History(context.Context, j.Value) (application.OperationResult, error)
			})
			if !ok {
				t.Fatal("canonical public history operation absent")
			}
			result, err := historyOwner.History(context.Background(), row.Get("options"))
			if err != nil {
				t.Fatal(err)
			}
			if result.Output != row.Get("stdout").Text {
				t.Fatalf("original history bytes changed\nnative=%s\nsource=%s", result.Output, row.Get("stdout").Text)
			}
		})
	}
}
