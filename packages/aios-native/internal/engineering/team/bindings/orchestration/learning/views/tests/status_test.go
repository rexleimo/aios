package views_test

import (
	"bytes"
	"context"
	"encoding/base64"
	"os"
	"path/filepath"
	"testing"
	"time"

	cli "github.com/rexleimo/aios/packages/aios-native/cmd/aios-native/cli/engineering/team"
	executioncontext "github.com/rexleimo/aios/packages/aios-native/internal/engineering/execution/lifecycle"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/team"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/team/bindings/orchestration/learning/views"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/team/operations/status"
	j "github.com/rexleimo/aios/packages/aios-native/internal/interception/jsonvalue"
	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
)

type finiteWatch struct {
	frames  []string
	options j.Value
	clock   *time.Time
	times   []j.Value
}

func (f *finiteWatch) Watch(ctx context.Context, render status.Render, options j.Value) (int, error) {
	f.options = options
	for _, at := range f.times {
		*f.clock = time.UnixMilli(int64(at.Num))
		output, err := render(ctx)
		if err != nil {
			return 0, err
		}
		f.frames = append(f.frames, output)
	}
	return 0, nil
}
func TestActualStatusWatchCadenceStallWarningsAndTemplateBytesMatchSource(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join(os.Getenv("TEAM_COMPLETION_SANDBOX"), "status-public-source-fixtures.json"))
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
			data := &executioncontext.Context{Workspace: root, Env: map[string]string{"AIOS_PROJECT_ROOT": root, "AIOS_PROJECT_STATE_DIR": filepath.Join(root, ".aios"), "AIOS_NO_WORKSPACE_REGISTRY": "1", "AIOS_WATCH_STALLED_MS": "1000"}}
			defer data.Close()
			at, err := time.Parse(time.RFC3339Nano, row.Get("now").Text)
			if err != nil {
				t.Fatal(err)
			}
			watch := &finiteWatch{clock: &at, times: row.Get("times").Items}
			owner := &views.Operations{Context: data, Registry: registry, Now: func() time.Time { return at }, CacheNow: func() time.Time { return at }, WatchLoop: watch}
			result, err := owner.Status(context.Background(), row.Get("options"))
			if err != nil {
				t.Fatal(err)
			}
			if result.ExitCode != int(row.Get("expected").Get("exitCode").Num) || result.Output != row.Get("stdout").Text {
				t.Fatalf("original status result/output changed\nnative=%d %q\nsource=%s %q", result.ExitCode, result.Output, row.Get("expected").JSString(), row.Get("stdout").Text)
			}
			actual := j.Arr()
			for _, frame := range watch.frames {
				actual.Items = append(actual.Items, j.Str(frame))
			}
			got, _ := j.Stringify(actual, 0)
			want, _ := j.Stringify(row.Get("frames"), 0)
			if !bytes.Equal(got, want) {
				t.Fatalf("original watch/throttle/stall frames changed\nnative=%s\nsource=%s", got, want)
			}
			if !row.Get("loopOptions").Nullish() {
				got, _ := j.Stringify(watch.options, 0)
				want, _ := j.Stringify(row.Get("loopOptions"), 0)
				if !bytes.Equal(got, want) {
					t.Fatalf("original watch cadence native=%s source=%s", got, want)
				}
			}
			if artifact := row.Get("artifact"); artifact.Kind == j.String {
				raw, err := os.ReadFile(filepath.Join(root, row.Get("artifactPath").Text))
				if err != nil {
					t.Fatal(err)
				}
				expected, err := base64.StdEncoding.DecodeString(artifact.Text)
				if err != nil || !bytes.Equal(raw, expected) {
					t.Fatal("original actual status template bytes changed", err)
				}
			}
			if row.Get("frames").Kind == j.Array && len(row.Get("frames").Items) == 0 {
				at, _ = time.Parse(time.RFC3339Nano, row.Get("now").Text)
				request, _ := j.Stringify(j.Obj(j.Field("schemaVersion", j.Num(1)), j.Field("op", j.Str("team-status")), j.Field("inputs", row.Get("options"))), 0)
				var output bytes.Buffer
				if err = cli.SDK(context.Background(), bytes.NewReader(request), &output, team.Application{Operations: owner}); err != nil {
					t.Fatal(err)
				}
				actual, err := j.Parse(output.Bytes())
				if err != nil {
					t.Fatal(err)
				}
				got, _ := j.Stringify(actual, 0)
				want, _ := j.Stringify(row.Get("expected"), 0)
				if !bytes.Equal(got, want) {
					t.Fatalf("original status SDK return native=%s source=%s", got, want)
				}
			}
		})
	}
}
