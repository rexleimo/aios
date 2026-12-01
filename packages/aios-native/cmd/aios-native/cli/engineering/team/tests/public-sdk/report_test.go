package team_test

import (
	"bytes"
	"context"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	cli "github.com/rexleimo/aios/packages/aios-native/cmd/aios-native/cli/engineering/team"
	domain "github.com/rexleimo/aios/packages/aios-native/internal/engineering/team/application"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/team/operations/reporting"
	j "github.com/rexleimo/aios/packages/aios-native/internal/interception/jsonvalue"
	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
)

func sourceReports(t *testing.T) []j.Value {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(os.Getenv("TEAM_COMPLETION_SANDBOX"), "report-source-fixtures.json"))
	if err != nil {
		t.Fatal(err)
	}
	value, err := j.Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	return value.Get("cases").Items
}

func TestNativeCLIForwardsOriginalDeclaredOptions(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join(os.Getenv("TEAM_COMPLETION_SANDBOX"), "cli-option-source-fixtures.json"))
	if err != nil {
		t.Fatal(err)
	}
	var fixtures struct {
		Cases []struct {
			Command            string
			Args, Fields       []string
			FullNormalizedWork bool
			Expected           struct{ Options map[string]any }
		}
	}
	if err = text16.Unmarshal(raw, &fixtures); err != nil {
		t.Fatal(err)
	}
	for n, c := range fixtures.Cases {
		t.Run(c.Command+"-"+j.Num(float64(n)).JSString(), func(t *testing.T) {
			options, help, err := cli.Parse(c.Command, c.Args)
			if err != nil || help {
				t.Fatal(options, help, err)
			}
			raw, err := text16.Marshal(options)
			if err != nil {
				t.Fatal(err)
			}
			var actual any
			if c.FullNormalizedWork {
				value, err := j.Parse(raw)
				if err != nil {
					t.Fatal(err)
				}
				normalized, err := domain.NormalizeWorkValue(value, j.Obj())
				if err != nil {
					t.Fatal(err)
				}
				raw, err = j.Stringify(normalized, 0)
				if err != nil {
					t.Fatal(err)
				}
				if err = text16.Unmarshal(raw, &actual); err != nil {
					t.Fatal(err)
				}
			} else {
				var value map[string]any
				if err = text16.Unmarshal(raw, &value); err != nil {
					t.Fatal(err)
				}
				selected := map[string]any{}
				for _, field := range c.Fields {
					selected[field] = value[field]
				}
				actual = selected
			}
			want := map[string]any{}
			if c.FullNormalizedWork {
				want = c.Expected.Options
			} else {
				for _, field := range c.Fields {
					want[field] = c.Expected.Options[field]
				}
			}
			if !reflect.DeepEqual(actual, want) {
				t.Fatalf("declared source flags native=%#v source=%#v", actual, want)
			}
		})
	}
}

func TestPublicWorkExplicitTextFormatOverridesJsonFlag(t *testing.T) {
	expected := ""
	for _, row := range sourceReports(t) {
		if row.Get("name").Text == "no-session" {
			expected = row.Get("expected").Text
		}
	}
	if expected == "" {
		t.Fatal("original source text report required")
	}
	for _, flags := range [][]string{{"--json", "--format", "text"}, {"--format", "text", "--json"}} {
		t.Run(strings.Join(flags, " "), func(t *testing.T) {
			root := t.TempDir()
			for _, key := range []string{"HOME", "USERPROFILE", "APPDATA", "LOCALAPPDATA", "AIOS_PROJECT_ROOT"} {
				t.Setenv(key, root)
			}
			t.Setenv("AIOS_PROJECT_STATE_DIR", filepath.Join(root, ".aios"))
			t.Setenv("AIOS_NO_WORKSPACE_REGISTRY", "1")
			var output bytes.Buffer
			args := append([]string{"--task", "Untitled task", "--dry-run"}, flags...)
			if err := cli.Run(context.Background(), "work", args, bytes.NewReader(nil), cli.Config{Workspace: root, Installation: os.Getenv("TEAM_COMPLETION_INSTALLATION"), Output: &output, Error: io.Discard}); err != nil {
				t.Fatal(err)
			}
			if output.String() != text16.UTF8(expected)+"\n" {
				t.Fatal("explicit source format was overridden by json boolean", output.String())
			}
		})
	}
}
func TestPreparedTextReportsMatchOriginalNodeIncludingUTF16(t *testing.T) {
	for _, row := range sourceReports(t) {
		t.Run(row.Get("name").Text, func(t *testing.T) {
			actual, err := reporting.Render(row.Get("input"))
			if err != nil {
				t.Fatal(err)
			}
			expected := row.Get("expected").Text
			if !reflect.DeepEqual(text16.Units(actual), text16.Units(expected)) {
				t.Fatalf("source report mismatch\nnative=%q\nsource=%q", actual, expected)
			}
		})
	}
}
func TestDefaultPublicCLITextReportMatchesOriginalStdoutBytes(t *testing.T) {
	expected := ""
	for _, row := range sourceReports(t) {
		if row.Get("name").Text == "no-session" {
			expected = row.Get("expected").Text
		}
	}
	if expected == "" {
		t.Fatal("original no-session report required")
	}
	root := t.TempDir()
	for _, key := range []string{"HOME", "USERPROFILE", "APPDATA", "LOCALAPPDATA", "AIOS_PROJECT_ROOT"} {
		t.Setenv(key, root)
	}
	t.Setenv("AIOS_PROJECT_STATE_DIR", filepath.Join(root, ".aios"))
	t.Setenv("AIOS_NO_WORKSPACE_REGISTRY", "1")
	var output bytes.Buffer
	if err := cli.Run(context.Background(), "orchestrate", nil, bytes.NewReader(nil), cli.Config{Workspace: root, Installation: os.Getenv("TEAM_COMPLETION_INSTALLATION"), Output: &output, Error: io.Discard}); err != nil {
		t.Fatal(err)
	}
	if output.String() != text16.UTF8(expected)+"\n" {
		t.Fatalf("default stdout mismatch\nnative=%q\nsource=%q", output.String(), text16.UTF8(expected)+"\n")
	}
}
