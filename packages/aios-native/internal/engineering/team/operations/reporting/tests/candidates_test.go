package reporting_test

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"os"
	"path/filepath"
	"testing"

	cli "github.com/rexleimo/aios/packages/aios-native/cmd/aios-native/cli/engineering/team"
	domain "github.com/rexleimo/aios/packages/aios-native/internal/engineering/team"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/team/operations/reporting"
	j "github.com/rexleimo/aios/packages/aios-native/internal/interception/jsonvalue"
)

func TestCandidateOriginalSourceProjectionThroughPublicSDK(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join(os.Getenv("TEAM_COMPLETION_SANDBOX"), "candidate-source-fixtures.json"))
	if err != nil {
		t.Fatal(err)
	}
	fixture, err := j.Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	for _, row := range fixture.Get("cases").Items {
		t.Run(row.Get("name").Text, func(t *testing.T) {
			request, err := j.Stringify(j.Obj(j.Field("schemaVersion", j.Num(1)), j.Field("op", row.Get("op")), j.Field("inputs", row.Get("inputs"))), 0)
			if err != nil {
				t.Fatal(err)
			}
			var output bytes.Buffer
			if err := cli.SDK(context.Background(), bytes.NewReader(request), &output, domain.Application{}); err != nil {
				t.Fatal(err)
			}
			actual, err := j.Parse(output.Bytes())
			if err != nil {
				t.Fatal(err)
			}
			got, err := j.Stringify(actual, 0)
			if err != nil {
				t.Fatal(err)
			}
			want, err := j.Stringify(row.Get("expected"), 0)
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(got, want) {
				t.Fatalf("original candidate projection differs\nnative=%s\nsource=%s", got, want)
			}
		})
	}
}

func TestCandidateTemplateExportOriginalPathAndActualUTF8Bytes(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join(os.Getenv("TEAM_COMPLETION_SANDBOX"), "candidate-export-source-fixtures.json"))
	if err != nil {
		t.Fatal(err)
	}
	fixture, err := j.Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	for _, row := range fixture.Get("cases").Items {
		t.Run(row.Get("name").Text, func(t *testing.T) {
			request, err := j.Stringify(j.Obj(j.Field("schemaVersion", j.Num(1)), j.Field("op", j.Str("skill-candidates-template-export")), j.Field("inputs", row.Get("inputs"))), 0)
			if err != nil {
				t.Fatal(err)
			}
			var output bytes.Buffer
			if err := cli.SDK(context.Background(), bytes.NewReader(request), &output, domain.Application{}); err != nil {
				t.Fatal(err)
			}
			actual, err := j.Parse(output.Bytes())
			if err != nil {
				t.Fatal(err)
			}
			got, _ := j.Stringify(actual, 0)
			want, _ := j.Stringify(row.Get("expected"), 0)
			if !bytes.Equal(got, want) {
				t.Fatalf("source export return native=%s source=%s", got, want)
			}
			root := row.Get("nativeRoot").Text
			if !actual.Nullish() {
				content, err := os.ReadFile(filepath.Join(root, actual.Get("artifactPath").Text))
				if err != nil {
					t.Fatal(err)
				}
				expected, err := base64.StdEncoding.DecodeString(row.Get("bytes").Text)
				if err != nil {
					t.Fatal(err)
				}
				if !bytes.Equal(content, expected) {
					t.Fatalf("template file bytes differ\nnative=%q\nsource=%q", content, expected)
				}
			}
			skill, err := os.ReadFile(filepath.Join(root, ".claude/skills/fixture-skill/SKILL.md"))
			if err != nil || string(skill) != "Unmodified fixture skill.\n" {
				t.Fatal("export changed existing skill", err, string(skill))
			}
			if _, err = os.Stat(filepath.Join(root, ".aios/memo")); !os.IsNotExist(err) {
				t.Fatal("template projection promoted a memo", err)
			}
		})
	}
}

func TestCandidateTemplateFailureAndCancellationCannotPublishSuccess(t *testing.T) {
	state, err := j.Parse([]byte(`{"selection":{"sessionId":"synthetic"},"latestSkillCandidate":{"skillId":"fixture"}}`))
	if err != nil {
		t.Fatal(err)
	}
	failure := errors.New("original candidate writer failure")
	calls := 0
	exporter := reporting.CandidateExporter{Root: t.TempDir(), Write: func(string, []byte) error { calls++; return failure }}
	result, err := exporter.Export(context.Background(), state, j.Obj())
	if err != failure || result.Kind != j.Undefined || calls != 1 {
		t.Fatal("original writer error or success barrier lost", result, err, calls)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err = exporter.Export(ctx, state, j.Obj())
	if err != context.Canceled || calls != 1 {
		t.Fatal("cancelled export wrote or flattened original cancellation", err, calls)
	}
	before, _ := j.Stringify(state, 0)
	_ = reporting.CandidateFilter(state, "missing")
	after, _ := j.Stringify(state, 0)
	if !bytes.Equal(before, after) {
		t.Fatal("candidate view modified original prepared state")
	}
}
