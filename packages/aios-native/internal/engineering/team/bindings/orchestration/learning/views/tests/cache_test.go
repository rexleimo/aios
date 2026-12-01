package views_test

import (
	"bytes"
	"context"
	"encoding/base64"
	cli "github.com/rexleimo/aios/packages/aios-native/cmd/aios-native/cli/engineering/team"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/team"
	"os"
	"path/filepath"
	"testing"
	"time"

	executioncontext "github.com/rexleimo/aios/packages/aios-native/internal/engineering/execution/lifecycle"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/team/bindings/orchestration/learning/views"
	j "github.com/rexleimo/aios/packages/aios-native/internal/interception/jsonvalue"
	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
)

func TestHUDRepeatedFileTailAndSessionIndexCacheMatchesOriginalPublicSDK(t *testing.T) {
	base := os.Getenv("TEAM_COMPLETION_SANDBOX")
	file := os.Getenv("TEAM_COMPLETION_HUD_CACHE_FIXTURES")
	if file == "" {
		file = filepath.Join(base, "hud-cache-source-fixtures.json")
	}
	raw, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	fixture, err := j.Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	source, err := os.ReadFile(filepath.Join(base, "hud-state-source-fixtures.json"))
	if err != nil {
		t.Fatal(err)
	}
	var registry providerFixture
	if err = text16.Unmarshal(source, &registry); err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	copyTree(t, fixture.Get("nativeRoot").Text, root)
	if initial := fixture.Get("initialMtimeMs"); initial.Kind == j.Number {
		stamp := time.UnixMilli(int64(initial.Num))
		if err = filepath.Walk(root, func(file string, _ os.FileInfo, err error) error {
			if err != nil {
				return err
			}
			return os.Chtimes(file, stamp, stamp)
		}); err != nil {
			t.Fatal(err)
		}
	}
	data := &executioncontext.Context{Workspace: root, Env: map[string]string{"AIOS_PROJECT_ROOT": root, "AIOS_PROJECT_STATE_DIR": filepath.Join(root, ".aios"), "AIOS_NO_WORKSPACE_REGISTRY": "1"}}
	defer data.Close()
	at := time.Time{}
	owner := &views.Operations{Context: data, Registry: registry, Now: func() time.Time { return at }, CacheNow: func() time.Time { return at }}
	for _, step := range fixture.Get("steps").Items {
		t.Run(step.Get("name").Text, func(t *testing.T) {
			at = time.UnixMilli(int64(step.Get("clock").Num))
			stamps := map[string]os.FileInfo{}
			for _, file := range step.Get("preserve").Items {
				info, err := os.Stat(filepath.Join(root, file.Text))
				if err != nil {
					t.Fatal(err)
				}
				stamps[file.Text] = info
			}
			for _, file := range step.Get("put").Items {
				raw, err := base64.StdEncoding.DecodeString(file.Get("bytes").Text)
				if err != nil {
					t.Fatal(err)
				}
				absolute := filepath.Join(root, file.Get("path").Text)
				if err = os.MkdirAll(filepath.Dir(absolute), 0755); err != nil {
					t.Fatal(err)
				}
				if err = os.WriteFile(absolute, raw, 0644); err != nil {
					t.Fatal(err)
				}
			}
			for file, info := range stamps {
				if err = os.Chtimes(filepath.Join(root, file), info.ModTime(), info.ModTime()); err != nil {
					t.Fatal(err)
				}
			}
			request, _ := j.Stringify(j.Obj(j.Field("schemaVersion", j.Num(1)), j.Field("op", j.Str("team-hud-state")), j.Field("inputs", step.Get("options"))), 0)
			var output bytes.Buffer
			if err = cli.SDK(context.Background(), bytes.NewReader(request), &output, team.Application{Operations: owner}); err != nil {
				t.Fatal(err)
			}
			actual, err := j.Parse(output.Bytes())
			if err != nil {
				t.Fatal(err)
			}
			got, _ := j.Stringify(actual, 0)
			want, _ := j.Stringify(step.Get("expected"), 0)
			if !bytes.Equal(got, want) {
				t.Fatalf("original repeated HUD observation changed\nnative=%s\nsource=%s", got, want)
			}
		})
	}
}

func TestCandidateLatestNameCachePreservesOriginalRepeatedReadQuirks(t *testing.T) {
	base := os.Getenv("TEAM_COMPLETION_SANDBOX")
	raw, err := os.ReadFile(filepath.Join(base, "candidate-cache-source-fixtures.json"))
	if err != nil {
		t.Fatal(err)
	}
	fixture, err := j.Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	original, err := os.ReadFile(filepath.Join(base, "candidate-public-source-fixtures.json"))
	if err != nil {
		t.Fatal(err)
	}
	var registry providerFixture
	if err = text16.Unmarshal(original, &registry); err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	copyTree(t, fixture.Get("nativeRoot").Text, root)
	data := &executioncontext.Context{Workspace: root, Env: map[string]string{"AIOS_PROJECT_STATE_DIR": filepath.Join(root, ".aios"), "AIOS_PROJECT_ROOT": root, "AIOS_NO_WORKSPACE_REGISTRY": "1"}}
	defer data.Close()
	owner := &views.Operations{Context: data, Registry: registry}
	for _, step := range fixture.Get("steps").Items {
		t.Run(step.Get("name").Text, func(t *testing.T) {
			for _, file := range step.Get("put").Items {
				raw, err := base64.StdEncoding.DecodeString(file.Get("bytes").Text)
				if err != nil {
					t.Fatal(err)
				}
				if err = os.WriteFile(filepath.Join(root, file.Get("path").Text), raw, 0644); err != nil {
					t.Fatal(err)
				}
			}
			for _, file := range step.Get("remove").Items {
				if err = os.Remove(filepath.Join(root, file.Text)); err != nil {
					t.Fatal(err)
				}
			}
			at, err := time.Parse(time.RFC3339Nano, step.Get("expected").Get("result").Get("generatedAt").Text)
			if err != nil {
				t.Fatal(err)
			}
			owner.Now = func() time.Time { return at }
			owner.CacheNow = func() time.Time { return time.UnixMilli(int64(step.Get("cacheMs").Num)) }
			result, err := owner.Candidates(context.Background(), "list", j.Obj(j.Field("sessionId", j.Str("synthetic")), j.Field("json", j.Bool(true))))
			if err != nil {
				t.Fatal(err)
			}
			actual, _ := j.Stringify(result.Result, 0)
			expected, _ := j.Stringify(step.Get("expected").Get("result"), 0)
			if !bytes.Equal(actual, expected) {
				t.Fatalf("original repeated-read cache contract changed\nnative=%s\nsource=%s", actual, expected)
			}
			if result.Output != step.Get("stdout").Text {
				t.Fatal("cache changed public output")
			}
		})
	}
}
