package views_test

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"testing"
	"time"

	cli "github.com/rexleimo/aios/packages/aios-native/cmd/aios-native/cli/engineering/team"
	executioncontext "github.com/rexleimo/aios/packages/aios-native/internal/engineering/execution/lifecycle"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/team"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/team/bindings/orchestration/learning/views"
	j "github.com/rexleimo/aios/packages/aios-native/internal/interception/jsonvalue"
	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
)

func TestStatusCLIOriginalParserAndActualTerminalOutput(t *testing.T) {
	base := os.Getenv("TEAM_COMPLETION_SANDBOX")
	raw, err := os.ReadFile(filepath.Join(base, "status-cli-source-fixtures.json"))
	if err != nil {
		t.Fatal(err)
	}
	fixture, err := j.Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	source, err := os.ReadFile(filepath.Join(base, "status-public-source-fixtures.json"))
	if err != nil {
		t.Fatal(err)
	}
	var registry providerFixture
	if err = text16.Unmarshal(source, &registry); err != nil {
		t.Fatal(err)
	}
	for _, choice := range fixture.Get("choices").Items {
		registry.Choices = append(registry.Choices, choice.Text)
	}
	for index, row := range fixture.Get("cases").Items {
		t.Run("parser-"+j.Num(float64(index)).JSString(), func(t *testing.T) {
			args := []string{}
			for _, arg := range row.Get("args").Items {
				args = append(args, arg.Text)
			}
			if message := row.Get("error"); message.Kind == j.String {
				var output bytes.Buffer
				err := cli.Run(context.Background(), "team", append([]string{"status"}, args...), nil, cli.Config{Workspace: t.TempDir(), Installation: os.Getenv("TEAM_COMPLETION_INSTALLATION"), Application: team.Application{Operations: &views.Operations{Registry: registry}}, Output: &output, Error: io.Discard})
				if err == nil || err.Error() != message.Text || output.Len() != 0 {
					t.Fatal("original parser error changed", err, message.Text, output.String())
				}
				return
			}
			value, help, err := cli.ParseStatus(args)
			if err != nil || help != row.Get("help").Bool {
				t.Fatal(value, help, err)
			}
			selected := j.Obj()
			for _, field := range fixture.Get("fields").Items {
				selected.Set(field.Text, value.Get(field.Text))
			}
			actual, _ := j.Stringify(selected, 0)
			expected, _ := j.Stringify(row.Get("expected"), 0)
			if !bytes.Equal(actual, expected) {
				t.Fatalf("original status options native=%s source=%s", actual, expected)
			}
		})
	}
	for index, row := range fixture.Get("operations").Items {
		t.Run("actual-"+j.Num(float64(index)).JSString(), func(t *testing.T) {
			root := t.TempDir()
			copyTree(t, row.Get("nativeRoot").Text, root)
			data := &executioncontext.Context{Workspace: root, Env: map[string]string{"AIOS_PROJECT_ROOT": root, "AIOS_PROJECT_STATE_DIR": filepath.Join(root, ".aios"), "AIOS_NO_WORKSPACE_REGISTRY": "1", "AIOS_WATCH_STALLED_MS": "1000"}}
			defer data.Close()
			at, err := time.Parse(time.RFC3339Nano, row.Get("now").Text)
			if err != nil {
				t.Fatal(err)
			}
			owner := &views.Operations{Context: data, Registry: registry, Now: func() time.Time { return at }}
			args := []string{"status"}
			for _, arg := range row.Get("args").Items {
				args = append(args, arg.Text)
			}
			var output, stderr bytes.Buffer
			err = cli.Run(context.Background(), "team", args, nil, cli.Config{Workspace: root, Installation: os.Getenv("TEAM_COMPLETION_INSTALLATION"), Application: team.Application{Operations: owner}, Output: &output, Error: &stderr})
			code := int(row.Get("expected").Get("exitCode").Num)
			if code == 0 && err != nil {
				t.Fatal(err)
			}
			if code != 0 {
				var status interface{ ExitCode() int }
				if !errors.As(err, &status) || status.ExitCode() != code {
					t.Fatal("source status exit changed", err)
				}
			}
			if output.String() != text16.UTF8(row.Get("stdout").Text) || stderr.Len() != 0 {
				t.Fatalf("actual CLI status bytes native=%q source=%q stderr=%q", output.String(), text16.UTF8(row.Get("stdout").Text), stderr.String())
			}
		})
	}
}
