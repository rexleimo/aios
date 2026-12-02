package views_test

import (
	"bytes"
	"context"
	"errors"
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

type providerFixture struct {
	Providers      map[string]views.ProviderInfo
	AgentProviders map[string]string
	Choices        []string
}

func (f providerFixture) Provider(_ context.Context, name string) (views.ProviderInfo, error) {
	info := f.Providers[name]
	info.Choices = append([]string{}, f.Choices...)
	return info, nil
}

func (f providerFixture) FromRuntime(_ context.Context, runtime string) (string, bool, error) {
	provider := f.AgentProviders[runtime]
	return provider, f.Providers[provider].TeamSupported, nil
}

func defaultRegistry() providerFixture {
	return providerFixture{
		Providers: map[string]views.ProviderInfo{
			"codex":    {Agent: "codex-cli", TeamSupported: true},
			"claude":   {Agent: "claude-code", TeamSupported: true},
			"gemini":   {Agent: "gemini-cli", TeamSupported: true},
			"opencode": {Agent: "opencode-cli", TeamSupported: false},
		},
		AgentProviders: map[string]string{
			"codex-cli":    "codex",
			"claude-code":  "claude",
			"gemini-cli":   "gemini",
			"opencode-cli": "opencode",
		},
		Choices: []string{"codex", "claude", "gemini"},
	}
}

func writeFiles(t *testing.T, root string, files map[string]string) {
	t.Helper()
	for rel, content := range files {
		abs := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(abs), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(abs, []byte(content), 0644); err != nil {
			t.Fatal(err)
		}
	}
}

func testContext(root string, extraEnv ...string) *executioncontext.Context {
	env := map[string]string{
		"AIOS_PROJECT_ROOT":          root,
		"AIOS_PROJECT_STATE_DIR":     filepath.Join(root, ".aios"),
		"AIOS_NO_WORKSPACE_REGISTRY": "1",
	}
	for i := 0; i+1 < len(extraEnv); i += 2 {
		env[extraEnv[i]] = extraEnv[i+1]
	}
	return &executioncontext.Context{Workspace: root, Env: env}
}

func parseJSON(t *testing.T, raw string) j.Value {
	t.Helper()
	v, err := j.Parse([]byte(raw))
	if err != nil {
		t.Fatalf("parseJSON(%s): %v", raw, err)
	}
	return v
}

func TestActualCandidateListAndExportAgainstOriginalPublicOperations(t *testing.T) {
	registry := defaultRegistry()
	skillFile := ".claude/skills/fixture-skill/SKILL.md"
	skillBody := "Original public fixture skill.\n"

	candAlpha := `{"kind":"learn-eval.skill-candidate","persistedAt":"2026-04-01T11:55:00.000Z","generatedAt":"2026-04-01T11:55:00.000Z","candidate":{"skillId":"fixture-skill","scope":"repo","patchHint":"Check lockfile before running build"},"lessonCluster":{"failureClass":"build-failure","kind":"regression","count":3},"evidence":{"sourceArtifactPath":"memory/context-db/sessions/s-01/artifacts/dispatch-run-1.json"},"review":{"mode":"manual","status":"candidate","sourceDraftTargetId":"draft-alpha"}}`
	candBeta := `{"kind":"learn-eval.skill-candidate","persistedAt":"2026-04-01T11:50:00.000Z","generatedAt":"2026-04-01T11:50:00.000Z","candidate":{"skillId":"other-skill","scope":"general","patchHint":"Verify lint rules"},"lessonCluster":{"failureClass":"lint-error","kind":"repeated","count":1},"evidence":{"sourceArtifactPath":"memory/context-db/sessions/s-01/artifacts/dispatch-run-0.json"},"review":{"mode":"manual","status":"candidate","sourceDraftTargetId":"draft-beta"}}`

	populatedFiles := map[string]string{
		skillFile: skillBody,
		".aios/context-db/sessions/s-01/meta.json":                                       `{"sessionId":"s-01","agent":"codex-cli","status":"running","createdAt":"2026-04-01T11:00:00.000Z","updatedAt":"2026-04-01T11:59:00.000Z"}`,
		".aios/context-db/sessions/s-01/artifacts/skill-candidate-20260401T115500Z.json": candAlpha,
		".aios/context-db/sessions/s-01/artifacts/skill-candidate-20260401T115000Z.json": candBeta,
	}

	const expectedExportMD = "# Skill Candidate Patch Templates\n\n" +
		"- generatedAt: 2026-04-01T12:00:00.000Z\n" +
		"- sessionId: s-01\n" +
		"- candidateCount: 1\n\n" +
		"## Candidate 1: fixture-skill / build-failure\n" +
		"- scope: repo\n" +
		"- lesson: regression x3\n" +
		"- sourceDraftTargetId: draft-alpha\n" +
		"- artifactPath: .aios/context-db/sessions/s-01/artifacts/skill-candidate-20260401T115500Z.json\n" +
		"- suggestedSkillFile: .claude/skills/fixture-skill/SKILL.md\n" +
		"- patchHint: Check lockfile before running build\n\n" +
		"```diff\n" +
		"*** Begin Patch\n" +
		"*** Update File: .claude/skills/fixture-skill/SKILL.md\n" +
		"@@\n" +
		"+## Candidate: build-failure (repo) [manual-review]\n" +
		"+- Trigger: regression x3\n" +
		"+- Patch hint: Check lockfile before running build\n" +
		"+- Evidence artifact: .aios/context-db/sessions/s-01/artifacts/skill-candidate-20260401T115500Z.json\n" +
		"+- Source draft target: draft-alpha\n" +
		"+- Session: s-01\n" +
		"*** End Patch\n" +
		"```\n"

	cases := []struct {
		name     string
		files    map[string]string
		action   string
		options  string
		clocks   []string
		expected string
		stdout   string
		artifact string
	}{
		{
			name:     "list-latest-session",
			files:    populatedFiles,
			action:   "list",
			options:  `{"provider":"codex","skillCandidateLimit":2}`,
			clocks:   []string{"2026-04-01T12:00:00.000Z"},
			expected: `{"exitCode":0,"result":{"schemaVersion":1,"generatedAt":"2026-04-01T12:00:00.000Z","provider":"codex","sessionId":"s-01","draftId":null,"skillCandidateLimit":2,"candidateCount":2,"candidates":[{"skillId":"fixture-skill","scope":"repo","failureClass":"build-failure","lessonKind":"regression","lessonCount":3,"reviewMode":"manual","reviewStatus":"candidate","sourceDraftTargetId":"draft-alpha","sourceArtifactPath":"memory/context-db/sessions/s-01/artifacts/dispatch-run-1.json","artifactPath":".aios/context-db/sessions/s-01/artifacts/skill-candidate-20260401T115500Z.json","patchHint":"Check lockfile before running build"},{"skillId":"other-skill","scope":"general","failureClass":"lint-error","lessonKind":"repeated","lessonCount":1,"reviewMode":"manual","reviewStatus":"candidate","sourceDraftTargetId":"draft-beta","sourceArtifactPath":"memory/context-db/sessions/s-01/artifacts/dispatch-run-0.json","artifactPath":".aios/context-db/sessions/s-01/artifacts/skill-candidate-20260401T115000Z.json","patchHint":"Verify lint rules"}]}}`,
			stdout: "Skill Candidates:\n" +
				"- skill=fixture-skill scope=repo failure=build-failure lessons=3 review=manual/candidate draft=draft-alpha artifact=.aios/context-db/sessions/s-01/artifacts/skill-candidate-20260401T115500Z.json hint=\"Check lockfile before running build\"\n" +
				"- skill=other-skill scope=general failure=lint-error lessons=1 review=manual/candidate draft=draft-beta artifact=.aios/context-db/sessions/s-01/artifacts/skill-candidate-20260401T115000Z.json hint=\"Verify lint rules\"\n\n",
		},
		{
			name:     "list-filtered-draft-json",
			files:    populatedFiles,
			action:   "list",
			options:  `{"provider":"codex","draftId":"draft-alpha","json":true}`,
			clocks:   []string{"2026-04-01T12:00:00.000Z"},
			expected: `{"exitCode":0,"result":{"schemaVersion":1,"generatedAt":"2026-04-01T12:00:00.000Z","provider":"codex","sessionId":"s-01","draftId":"draft-alpha","skillCandidateLimit":6,"candidateCount":1,"candidates":[{"skillId":"fixture-skill","scope":"repo","failureClass":"build-failure","lessonKind":"regression","lessonCount":3,"reviewMode":"manual","reviewStatus":"candidate","sourceDraftTargetId":"draft-alpha","sourceArtifactPath":"memory/context-db/sessions/s-01/artifacts/dispatch-run-1.json","artifactPath":".aios/context-db/sessions/s-01/artifacts/skill-candidate-20260401T115500Z.json","patchHint":"Check lockfile before running build"}]}}`,
			stdout: "{\n" +
				"  \"schemaVersion\": 1,\n" +
				"  \"generatedAt\": \"2026-04-01T12:00:00.000Z\",\n" +
				"  \"provider\": \"codex\",\n" +
				"  \"sessionId\": \"s-01\",\n" +
				"  \"draftId\": \"draft-alpha\",\n" +
				"  \"skillCandidateLimit\": 6,\n" +
				"  \"candidateCount\": 1,\n" +
				"  \"candidates\": [\n" +
				"    {\n" +
				"      \"skillId\": \"fixture-skill\",\n" +
				"      \"scope\": \"repo\",\n" +
				"      \"failureClass\": \"build-failure\",\n" +
				"      \"lessonKind\": \"regression\",\n" +
				"      \"lessonCount\": 3,\n" +
				"      \"reviewMode\": \"manual\",\n" +
				"      \"reviewStatus\": \"candidate\",\n" +
				"      \"sourceDraftTargetId\": \"draft-alpha\",\n" +
				"      \"sourceArtifactPath\": \"memory/context-db/sessions/s-01/artifacts/dispatch-run-1.json\",\n" +
				"      \"artifactPath\": \".aios/context-db/sessions/s-01/artifacts/skill-candidate-20260401T115500Z.json\",\n" +
				"      \"patchHint\": \"Check lockfile before running build\"\n" +
				"    }\n" +
				"  ]\n" +
				"}\n",
		},
		{
			name:     "list-no-session-exit-1",
			files:    map[string]string{skillFile: skillBody},
			action:   "list",
			options:  `{"provider":"codex"}`,
			clocks:   []string{"2026-04-01T12:00:00.000Z"},
			expected: `{"exitCode":1,"result":{"schemaVersion":1,"generatedAt":"2026-04-01T12:00:00.000Z","provider":"codex","sessionId":null,"draftId":null,"skillCandidateLimit":6,"candidateCount":0,"candidates":[]}}`,
			stdout:   "Skill Candidates:\n- (none)\n\n",
		},
		{
			name:     "list-with-output-path-cli-rejects",
			files:    populatedFiles,
			action:   "list",
			options:  `{"provider":"codex","draftId":"draft-alpha","outputPath":"reports/ignored.md"}`,
			clocks:   []string{"2026-04-01T12:00:00.000Z"},
			expected: `{"exitCode":0,"result":{"schemaVersion":1,"generatedAt":"2026-04-01T12:00:00.000Z","provider":"codex","sessionId":"s-01","draftId":"draft-alpha","skillCandidateLimit":6,"candidateCount":1,"candidates":[{"skillId":"fixture-skill","scope":"repo","failureClass":"build-failure","lessonKind":"regression","lessonCount":3,"reviewMode":"manual","reviewStatus":"candidate","sourceDraftTargetId":"draft-alpha","sourceArtifactPath":"memory/context-db/sessions/s-01/artifacts/dispatch-run-1.json","artifactPath":".aios/context-db/sessions/s-01/artifacts/skill-candidate-20260401T115500Z.json","patchHint":"Check lockfile before running build"}]}}`,
			stdout: "Skill Candidates:\n" +
				"- skill=fixture-skill scope=repo failure=build-failure lessons=3 review=manual/candidate draft=draft-alpha artifact=.aios/context-db/sessions/s-01/artifacts/skill-candidate-20260401T115500Z.json hint=\"Check lockfile before running build\"\n\n",
		},
		{
			name:     "export-default-path",
			files:    populatedFiles,
			action:   "export",
			options:  `{"provider":"codex","draftId":"draft-alpha"}`,
			clocks:   []string{"2026-04-01T12:00:00.000Z", "2026-04-01T12:00:01.000Z"},
			expected: `{"exitCode":0,"result":{"schemaVersion":1,"generatedAt":"2026-04-01T12:00:01.000Z","provider":"codex","sessionId":"s-01","draftId":"draft-alpha","skillCandidateLimit":6,"candidateCount":1,"exported":true,"requestedOutputPath":null,"artifactPath":"memory/context-db/sessions/s-01/artifacts/skill-candidate-patch-template-20260401T120000Z.md","message":"Skill candidate patch template artifact: memory/context-db/sessions/s-01/artifacts/skill-candidate-patch-template-20260401T120000Z.md"}}`,
			stdout:   "Skill candidate patch template artifact: memory/context-db/sessions/s-01/artifacts/skill-candidate-patch-template-20260401T120000Z.md\n",
			artifact: expectedExportMD,
		},
		{
			name:     "export-custom-output-path-json",
			files:    populatedFiles,
			action:   "export",
			options:  `{"provider":"codex","draftId":"draft-alpha","outputPath":"reports/custom-template.md","json":true}`,
			clocks:   []string{"2026-04-01T12:00:00.000Z", "2026-04-01T12:00:01.000Z"},
			expected: `{"exitCode":0,"result":{"schemaVersion":1,"generatedAt":"2026-04-01T12:00:01.000Z","provider":"codex","sessionId":"s-01","draftId":"draft-alpha","skillCandidateLimit":6,"candidateCount":1,"exported":true,"requestedOutputPath":"reports/custom-template.md","artifactPath":"reports/custom-template.md","message":"Skill candidate patch template artifact: reports/custom-template.md"}}`,
			stdout: "{\n" +
				"  \"schemaVersion\": 1,\n" +
				"  \"generatedAt\": \"2026-04-01T12:00:01.000Z\",\n" +
				"  \"provider\": \"codex\",\n" +
				"  \"sessionId\": \"s-01\",\n" +
				"  \"draftId\": \"draft-alpha\",\n" +
				"  \"skillCandidateLimit\": 6,\n" +
				"  \"candidateCount\": 1,\n" +
				"  \"exported\": true,\n" +
				"  \"requestedOutputPath\": \"reports/custom-template.md\",\n" +
				"  \"artifactPath\": \"reports/custom-template.md\",\n" +
				"  \"message\": \"Skill candidate patch template artifact: reports/custom-template.md\"\n" +
				"}\n",
			artifact: expectedExportMD,
		},
		{
			name:     "export-no-session-exit-1",
			files:    map[string]string{skillFile: skillBody},
			action:   "export",
			options:  `{"provider":"codex"}`,
			clocks:   []string{"2026-04-01T12:00:00.000Z"},
			expected: `{"exitCode":1,"result":{"schemaVersion":1,"generatedAt":"2026-04-01T12:00:00.000Z","provider":"codex","sessionId":null,"draftId":null,"skillCandidateLimit":6,"candidateCount":0,"exported":false,"requestedOutputPath":null,"artifactPath":null,"message":"Skill candidate patch template export skipped: no session selected."}}`,
			stdout:   "Skill candidate patch template export skipped: no session selected.\n",
		},
	}

	for _, row := range cases {
		t.Run(row.name, func(t *testing.T) {
			root := t.TempDir()
			install := t.TempDir()
			writeFiles(t, root, row.files)
			data := testContext(root)
			defer data.Close()

			clockCalls := 0
			clock := func() time.Time {
				if clockCalls >= len(row.clocks) {
					t.Fatal("extra clock observation")
				}
				at, err := time.Parse(time.RFC3339Nano, row.clocks[clockCalls])
				if err != nil {
					t.Fatal(err)
				}
				clockCalls++
				return at
			}
			options := parseJSON(t, row.options)
			wantVal := parseJSON(t, row.expected)
			want, _ := j.Stringify(wantVal, 0)

			owner := &views.Operations{Context: data, Registry: registry, Now: clock}
			result, err := owner.Candidates(context.Background(), row.action, options)
			if err != nil {
				t.Fatal(err)
			}
			actual := j.Obj(j.Field("exitCode", j.Num(float64(result.ExitCode))), j.Field("result", result.Result))
			got, _ := j.Stringify(actual, 0)
			if !bytes.Equal(got, want) {
				t.Fatalf("original complete operation result\nnative=%s\nsource=%s", got, want)
			}
			if result.Output != row.stdout {
				t.Fatalf("original operation output\nnative=%q\nsource=%q", result.Output, row.stdout)
			}
			if clockCalls != len(row.clocks) {
				t.Fatalf("source clock ordering changed: got %d want %d", clockCalls, len(row.clocks))
			}
			if row.artifact != "" {
				actualBytes, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(result.Result.Get("artifactPath").Text)))
				if err != nil {
					t.Fatal(err)
				}
				if !bytes.Equal(actualBytes, []byte(row.artifact)) {
					t.Fatalf("actual public template artifact bytes\nnative=%q\nsource=%q", actualBytes, row.artifact)
				}
			}
			skill, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(skillFile)))
			if err != nil || string(skill) != skillBody {
				t.Fatal("operation promoted candidate into skill", err, string(skill))
			}

			// Public closed SDK uses the same actual application port.
			clockCalls = 0
			request, err := j.Stringify(j.Obj(j.Field("schemaVersion", j.Num(1)), j.Field("op", j.Str("skill-candidates-"+row.action)), j.Field("inputs", options)), 0)
			if err != nil {
				t.Fatal(err)
			}
			var output bytes.Buffer
			if err = cli.SDK(context.Background(), bytes.NewReader(request), &output, team.Application{Operations: owner}); err != nil {
				t.Fatal(err)
			}
			value, err := j.Parse(output.Bytes())
			if err != nil {
				t.Fatal(err)
			}
			wire, _ := j.Stringify(value, 0)
			if !bytes.Equal(wire, want) {
				t.Fatalf("public SDK changed original operation return\nnative=%s\nsource=%s", wire, want)
			}

			clockCalls = 0
			output.Reset()
			args := []string{"skill-candidates", row.action}
			for _, field := range []struct{ key, flag string }{
				{"provider", "--provider"},
				{"sessionId", "--session"},
				{"resumeSessionId", "--resume"},
				{"draftId", "--draft-id"},
				{"outputPath", "--output"},
				{"skillCandidateLimit", "--skill-candidate-limit"},
			} {
				if v := options.Get(field.key); v.Truthy() {
					args = append(args, field.flag, v.JSString())
				}
			}
			if options.Get("json").Bool {
				args = append(args, "--json")
			}
			var stderr bytes.Buffer
			err = cli.Run(context.Background(), "team", args, bytes.NewReader(nil), cli.Config{
				Workspace:    root,
				Installation: install,
				Output:       &output,
				Error:        &stderr,
				Application:  team.Application{Operations: owner},
			})
			if row.action == "list" && options.Get("outputPath").Truthy() {
				if err == nil || err.Error() != "--output is only supported by team skill-candidates export" || output.Len() != 0 {
					t.Fatal("source CLI output/action interaction changed", err, output.String())
				}
				return
			}
			if result.ExitCode == 0 && err != nil {
				t.Fatal(err)
			}
			if result.ExitCode != 0 {
				var status interface{ ExitCode() int }
				if !errors.As(err, &status) || status.ExitCode() != result.ExitCode {
					t.Fatal("public CLI business exit changed", err)
				}
			}
			if output.String() != text16.UTF8(row.stdout) || stderr.Len() != 0 {
				t.Fatalf("actual CLI stdout/stderr bytes differ\nstdout=%q\nsource=%q\nstderr=%q", output.String(), text16.UTF8(row.stdout), stderr.String())
			}
		})
	}
}
