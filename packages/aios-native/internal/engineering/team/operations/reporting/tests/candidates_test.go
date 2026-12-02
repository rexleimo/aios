package reporting_test

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	cli "github.com/rexleimo/aios/packages/aios-native/cmd/aios-native/cli/engineering/team"
	domain "github.com/rexleimo/aios/packages/aios-native/internal/engineering/team"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/team/operations/reporting"
	p "github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow/plan"
)

func TestCandidateOriginalSourceProjectionThroughPublicSDK(t *testing.T) {
	baseState := `{
		"selection":{"sessionId":"sess-42"},
		"latestSkillCandidate":{"skillId":"fixture-skill","scope":"repo","failureClass":"timeout","lessonKind":"repeat-blocked","lessonCount":3,"reviewMode":"manual","reviewStatus":"candidate","sourceDraftTargetId":"draft-1","artifactPath":".aios/cand-1.json","patchHint":"Avoid external fixtures"},
		"recentSkillCandidates":[
			{"skillId":"fixture-skill","scope":"repo","failureClass":"timeout","lessonKind":"repeat-blocked","lessonCount":3,"reviewMode":"manual","reviewStatus":"candidate","sourceDraftTargetId":"draft-1","artifactPath":".aios/cand-1.json","patchHint":"Avoid external fixtures"},
			{"skillId":"other-skill","scope":"cli","failureClass":"lint","lessonKind":"regression","lessonCount":1,"reviewMode":"draft","reviewStatus":"pending","sourceDraftTargetId":"draft-2","artifactPath":".aios/cand-2.json","patchHint":"Check formatting"}
		]
	}`

	cases := []struct {
		name     string
		op       string
		inputs   string
		expected p.Value
	}{
		{
			name:     "filter-by-draft-id",
			op:       "skill-candidates-filter",
			inputs:   `{"state":` + baseState + `,"options":{"draftId":"draft-2"}}`,
			expected: mustJSON(t, `{"selection":{"sessionId":"sess-42"},"latestSkillCandidate":{"skillId":"other-skill","scope":"cli","failureClass":"lint","lessonKind":"regression","lessonCount":1,"reviewMode":"draft","reviewStatus":"pending","sourceDraftTargetId":"draft-2","artifactPath":".aios/cand-2.json","patchHint":"Check formatting"},"recentSkillCandidates":[{"skillId":"other-skill","scope":"cli","failureClass":"lint","lessonKind":"regression","lessonCount":1,"reviewMode":"draft","reviewStatus":"pending","sourceDraftTargetId":"draft-2","artifactPath":".aios/cand-2.json","patchHint":"Check formatting"}]}`),
		},
		{
			name:     "filter-missing-draft-returns-empty-and-null-latest",
			op:       "skill-candidates-filter",
			inputs:   `{"state":` + baseState + `,"options":{"draftId":"draft-missing"}}`,
			expected: mustJSON(t, `{"selection":{"sessionId":"sess-42"},"latestSkillCandidate":null,"recentSkillCandidates":[]}`),
		},
		{
			name:     "details-standalone-with-limit",
			op:       "skill-candidates-details",
			inputs:   `{"state":` + baseState + `,"options":{"standalone":true,"limit":1}}`,
			expected: p.Str("Skill Candidates:\n- skill=fixture-skill scope=repo failure=timeout lessons=3 review=manual/candidate draft=draft-1 artifact=.aios/cand-1.json hint=\"Avoid external fixtures\""),
		},
		{
			name:     "details-embedded-empty-state",
			op:       "skill-candidates-details",
			inputs:   `{"state":{},"options":{}}`,
			expected: p.Str("\nSkill Candidates:\n- (none)"),
		},
		{
			name:   "template-single-candidate",
			op:     "skill-candidates-template",
			inputs: `{"state":` + baseState + `,"options":{"draftId":"draft-1","generatedAt":"2026-04-01T12:00:00.000Z"}}`,
			expected: p.Str("# Skill Candidate Patch Templates\n\n" +
				"- generatedAt: 2026-04-01T12:00:00.000Z\n" +
				"- sessionId: sess-42\n" +
				"- candidateCount: 1\n\n" +
				"## Candidate 1: fixture-skill / timeout\n" +
				"- scope: repo\n" +
				"- lesson: repeat-blocked x3\n" +
				"- sourceDraftTargetId: draft-1\n" +
				"- artifactPath: .aios/cand-1.json\n" +
				"- suggestedSkillFile: .codex/skills/fixture-skill/SKILL.md\n" +
				"- patchHint: Avoid external fixtures\n\n" +
				"```diff\n" +
				"*** Begin Patch\n" +
				"*** Update File: .codex/skills/fixture-skill/SKILL.md\n" +
				"@@\n" +
				"+## Candidate: timeout (repo) [manual-review]\n" +
				"+- Trigger: repeat-blocked x3\n" +
				"+- Patch hint: Avoid external fixtures\n" +
				"+- Evidence artifact: .aios/cand-1.json\n" +
				"+- Source draft target: draft-1\n" +
				"+- Session: sess-42\n" +
				"*** End Patch\n" +
				"```"),
		},
		{
			name:   "template-empty-candidates",
			op:     "skill-candidates-template",
			inputs: `{"state":{"selection":{"sessionId":"sess-42"}},"options":{"generatedAt":"2026-04-01T12:00:00.000Z"}}`,
			expected: p.Str("# Skill Candidate Patch Templates\n\n" +
				"- generatedAt: 2026-04-01T12:00:00.000Z\n" +
				"- sessionId: sess-42\n" +
				"- candidateCount: 0\n\n" +
				"No skill-candidate artifacts were available for patch-template export."),
		},
		{
			name: "artifact-valid-learn-eval",
			op:   "skill-candidate-artifact",
			inputs: `{
				"rootDir":"/workspace",
				"absPath":"/workspace/.aios/artifacts/cand-1.json",
				"artifact":{
					"kind":"learn-eval.skill-candidate",
					"persistedAt":"2026-04-01T12:00:00.000Z",
					"generatedAt":"2026-04-01T11:59:00.000Z",
					"candidate":{"skillId":"fixture-skill","scope":"repo","patchHint":"  Keep   hermetic  "},
					"lessonCluster":{"failureClass":"timeout","kind":"repeat-blocked","count":3.9},
					"evidence":{"sourceArtifactPath":".aios/dispatch.json"},
					"review":{"sourceDraftTargetId":"draft-1","status":"candidate","mode":"manual"}
				}
			}`,
			expected: mustJSON(t, `{
				"artifactPath":".aios/artifacts/cand-1.json",
				"persistedAt":"2026-04-01T12:00:00.000Z",
				"generatedAt":"2026-04-01T11:59:00.000Z",
				"kind":"learn-eval.skill-candidate",
				"skillId":"fixture-skill",
				"scope":"repo",
				"failureClass":"timeout",
				"lessonKind":"repeat-blocked",
				"lessonCount":3,
				"patchHint":"Keep hermetic",
				"sourceArtifactPath":".aios/dispatch.json",
				"sourceDraftTargetId":"draft-1",
				"reviewStatus":"candidate",
				"reviewMode":"manual",
				"raw":{
					"kind":"learn-eval.skill-candidate",
					"persistedAt":"2026-04-01T12:00:00.000Z",
					"generatedAt":"2026-04-01T11:59:00.000Z",
					"candidate":{"skillId":"fixture-skill","scope":"repo","patchHint":"  Keep   hermetic  "},
					"lessonCluster":{"failureClass":"timeout","kind":"repeat-blocked","count":3.9},
					"evidence":{"sourceArtifactPath":".aios/dispatch.json"},
					"review":{"sourceDraftTargetId":"draft-1","status":"candidate","mode":"manual"}
				},
				"parseError":""
			}`),
		},
		{
			name:   "artifact-kind-mismatch",
			op:     "skill-candidate-artifact",
			inputs: `{"rootDir":"/workspace","absPath":"/workspace/.aios/other.json","artifact":{"kind":"other.kind"}}`,
			expected: mustJSON(t, `{
				"artifactPath":".aios/other.json",
				"persistedAt":"",
				"generatedAt":"",
				"kind":"other.kind",
				"skillId":"",
				"scope":"",
				"failureClass":"",
				"lessonKind":"",
				"lessonCount":0,
				"patchHint":"",
				"sourceArtifactPath":"",
				"sourceDraftTargetId":"",
				"reviewStatus":"",
				"reviewMode":"",
				"raw":{"kind":"other.kind"},
				"parseError":"kind-mismatch"
			}`),
		},
		{
			name:   "artifact-invalid-json-null",
			op:     "skill-candidate-artifact",
			inputs: `{"rootDir":"/workspace","absPath":"/workspace/.aios/bad.json","artifact":null}`,
			expected: mustJSON(t, `{
				"artifactPath":".aios/bad.json",
				"persistedAt":"",
				"generatedAt":"",
				"kind":"",
				"skillId":"",
				"scope":"",
				"failureClass":"",
				"lessonKind":"",
				"lessonCount":0,
				"patchHint":"",
				"sourceArtifactPath":"",
				"sourceDraftTargetId":"",
				"reviewStatus":"",
				"reviewMode":"",
				"raw":null,
				"parseError":"invalid-json"
			}`),
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			request, err := p.Stringify(p.Obj(
				p.Field("schemaVersion", p.Num(1)),
				p.Field("op", p.Str(tc.op)),
				p.Field("inputs", mustJSON(t, tc.inputs)),
			), 0)
			if err != nil {
				t.Fatal(err)
			}
			var output bytes.Buffer
			if err := cli.SDK(context.Background(), bytes.NewReader(request), &output, domain.Application{}); err != nil {
				t.Fatal(err)
			}
			actual, err := p.Parse(output.Bytes())
			if err != nil {
				t.Fatal(err)
			}
			got, err := p.Stringify(actual, 0)
			if err != nil {
				t.Fatal(err)
			}
			want, err := p.Stringify(tc.expected, 0)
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
	expectedDoc := "# Skill Candidate Patch Templates\n\n" +
		"- generatedAt: 2026-04-01T12:34:56.000Z\n" +
		"- sessionId: sess-export\n" +
		"- candidateCount: 1\n\n" +
		"## Candidate 1: fixture-skill / timeout\n" +
		"- scope: repo\n" +
		"- lesson: repeat-blocked x2\n" +
		"- sourceDraftTargetId: draft-9\n" +
		"- artifactPath: .aios/cand-9.json\n" +
		"- suggestedSkillFile: .claude/skills/fixture-skill/SKILL.md\n" +
		"- patchHint: Keep export read-only\n\n" +
		"```diff\n" +
		"*** Begin Patch\n" +
		"*** Update File: .claude/skills/fixture-skill/SKILL.md\n" +
		"@@\n" +
		"+## Candidate: timeout (repo) [manual-review]\n" +
		"+- Trigger: repeat-blocked x2\n" +
		"+- Patch hint: Keep export read-only\n" +
		"+- Evidence artifact: .aios/cand-9.json\n" +
		"+- Source draft target: draft-9\n" +
		"+- Session: sess-export\n" +
		"*** End Patch\n" +
		"```\n"

	cases := []struct {
		name         string
		state        string
		options      string
		expected     string
		expectedFile string
	}{
		{
			name: "default-legacy-artifact-path-resolves-claude-skill",
			state: `{
				"selection":{"sessionId":"sess-export"},
				"latestSkillCandidate":{"skillId":"fixture-skill","scope":"repo","failureClass":"timeout","lessonKind":"repeat-blocked","lessonCount":2,"sourceDraftTargetId":"draft-9","artifactPath":".aios/cand-9.json","patchHint":"Keep export read-only"}
			}`,
			options:      `{}`,
			expected:     `{"artifactPath":"memory/context-db/sessions/sess-export/artifacts/skill-candidate-patch-template-20260401T123456Z.md","generatedAt":"2026-04-01T12:34:56.000Z"}`,
			expectedFile: expectedDoc,
		},
		{
			name: "explicit-output-path-override",
			state: `{
				"selection":{"sessionId":"sess-export"},
				"latestSkillCandidate":{"skillId":"fixture-skill","scope":"repo","failureClass":"timeout","lessonKind":"repeat-blocked","lessonCount":2,"sourceDraftTargetId":"draft-9","artifactPath":".aios/cand-9.json","patchHint":"Keep export read-only"}
			}`,
			options:      `{"outputPath":"reports/custom-template.md"}`,
			expected:     `{"artifactPath":"reports/custom-template.md","generatedAt":"2026-04-01T12:34:56.000Z"}`,
			expectedFile: expectedDoc,
		},
		{
			name:     "missing-session-returns-null",
			state:    `{"latestSkillCandidate":{"skillId":"fixture-skill"}}`,
			options:  `{}`,
			expected: `null`,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			skillPath := filepath.Join(root, ".claude", "skills", "fixture-skill", "SKILL.md")
			if err := os.MkdirAll(filepath.Dir(skillPath), 0755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(skillPath, []byte("Unmodified fixture skill.\n"), 0644); err != nil {
				t.Fatal(err)
			}
			inputs := p.Obj(
				p.Field("rootDir", p.Str(root)),
				p.Field("now", p.Str("2026-04-01T12:34:56.000Z")),
				p.Field("state", mustJSON(t, tc.state)),
				p.Field("options", mustJSON(t, tc.options)),
			)
			request, err := p.Stringify(p.Obj(
				p.Field("schemaVersion", p.Num(1)),
				p.Field("op", p.Str("skill-candidates-template-export")),
				p.Field("inputs", inputs),
			), 0)
			if err != nil {
				t.Fatal(err)
			}
			var output bytes.Buffer
			if err := cli.SDK(context.Background(), bytes.NewReader(request), &output, domain.Application{}); err != nil {
				t.Fatal(err)
			}
			actual, err := p.Parse(output.Bytes())
			if err != nil {
				t.Fatal(err)
			}
			got, _ := p.Stringify(actual, 0)
			want, _ := p.Stringify(mustJSON(t, tc.expected), 0)
			if !bytes.Equal(got, want) {
				t.Fatalf("source export return native=%s source=%s", got, want)
			}
			if !actual.Nullish() {
				content, err := os.ReadFile(filepath.Join(root, actual.Get("artifactPath").Text))
				if err != nil {
					t.Fatal(err)
				}
				if !bytes.Equal(content, []byte(tc.expectedFile)) {
					t.Fatalf("template file bytes differ\nnative=%q\nsource=%q", content, tc.expectedFile)
				}
			}
			skill, err := os.ReadFile(skillPath)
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
	state, err := p.Parse([]byte(`{"selection":{"sessionId":"synthetic"},"latestSkillCandidate":{"skillId":"fixture"}}`))
	if err != nil {
		t.Fatal(err)
	}
	failure := errors.New("original candidate writer failure")
	calls := 0
	exporter := reporting.CandidateExporter{Root: t.TempDir(), Write: func(string, []byte) error { calls++; return failure }}
	result, err := exporter.Export(context.Background(), state, p.Obj())
	if err != failure || result.Kind != p.Missing || calls != 1 {
		t.Fatal("original writer error or success barrier lost", result, err, calls)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err = exporter.Export(ctx, state, p.Obj())
	if err != context.Canceled || calls != 1 {
		t.Fatal("cancelled export wrote or flattened original cancellation", err, calls)
	}
	before, _ := p.Stringify(state, 0)
	_ = reporting.CandidateFilter(state, "missing")
	after, _ := p.Stringify(state, 0)
	if !bytes.Equal(before, after) {
		t.Fatal("candidate view modified original prepared state")
	}
}
