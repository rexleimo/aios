package orchestration_test

import (
	"context"
	"strings"
	"testing"

	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/team/bindings/orchestration/projection/clarity"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/team/bindings/orchestration/projection/routing"
	j "github.com/rexleimo/aios/packages/aios-native/internal/interception/jsonvalue"
	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
)

func compareProjection(t *testing.T, got, want j.Value) {
	t.Helper()
	gb, err := j.Stringify(got, 0)
	if err != nil {
		t.Fatal(err)
	}
	wb, err := j.Stringify(want, 0)
	if err != nil {
		t.Fatal(err)
	}
	var actual, expected any
	if err = text16.Unmarshal(gb, &actual); err != nil {
		t.Fatal(err)
	}
	if err = text16.Unmarshal(wb, &expected); err != nil {
		t.Fatal(err)
	}
	diffs := []string{}
	differences("projection", actual, expected, &diffs)
	if len(diffs) > 0 {
		t.Fatal(strings.Join(diffs, "\n"))
	}
}

func parseJSONValue(t *testing.T, raw string) j.Value {
	t.Helper()
	v, err := j.Parse([]byte(raw))
	if err != nil {
		t.Fatal(err)
	}
	return v
}

func TestNativeRoleRoutingAllOriginalModelOverrides(t *testing.T) {
	clients := defaultModelClients()
	cases := []struct {
		name        string
		role        string
		description string
		env         map[string]string
		expected    string
	}{
		{
			name:        "planner-primary-match",
			role:        "planner",
			description: "Clarify scope",
			expected: `{
				"role":"planner","taskType":"planning","modelId":"glm-5.2","modelLabel":"GLM-5.2 (智谱)",
				"provider":"claude","clientId":"claude-code","explicit":false,"contractMode":"",
				"modelProtocols":["claude","openai-chat"],"requestedModelId":"glm-5.2","executionClientId":"claude-code",
				"skipped":[],"ownDefaultModel":false,"degradedChannel":false,"channelDown":false,"incompatible":null,
				"reason":"primary match for taskType=\"planning\"","cost":"low","speed":"medium","contextWindow":"200K",
				"cliCommand":"claude --model glm-5.2 --dangerously-skip-permissions -p \"[planning] Clarify scope\"",
				"fallback":["gpt-6-astra","claude-opus-5","claude-opus"],"profile":"","confidence":null,
				"matchedSignals":[],"why":[],"recommendedPhases":[],"intentGate":null
			}`,
		},
		{
			name:        "implementer-tasktype-env-override",
			role:        "implementer",
			description: "Write core logic",
			env:         map[string]string{"AIOS_MODEL_IMPLEMENTATION": "gpt-6-astra"},
			expected: `{
				"role":"implementer","taskType":"implementation","modelId":"gpt-6-astra","modelLabel":"GPT-6-Astra (OpenAI)",
				"provider":"codex","clientId":"codex-cli","explicit":false,"contractMode":"",
				"modelProtocols":["openai-response"],"requestedModelId":"gpt-6-astra","executionClientId":"codex-cli",
				"skipped":[],"ownDefaultModel":false,"degradedChannel":false,"channelDown":false,"incompatible":null,
				"reason":"env override AIOS_MODEL_* for taskType=\"implementation\"","cost":"highest","speed":"fast","contextWindow":"1M",
				"cliCommand":"codex exec --dangerously-bypass-approvals-and-sandbox -m gpt-6-astra \"[implementation] Write core logic\"",
				"fallback":["deepseek-v4-flash","claude-sonnet-5","gpt-6-astra"],"profile":"","confidence":null,
				"matchedSignals":[],"why":[],"recommendedPhases":[],"intentGate":null
			}`,
		},
		{
			name:        "role-env-override-explicit",
			role:        "security-reviewer",
			description: "Audit secrets",
			env:         map[string]string{"AIOS_MODEL_SECURITY_REVIEWER": "gemini-3.8-flash"},
			expected: `{
				"role":"security-reviewer","taskType":"security-review","modelId":"gemini-3.8-flash","modelLabel":"Gemini-3.8-Flash (Google)",
				"provider":"gemini","clientId":"gemini-cli","explicit":true,"contractMode":"explicit",
				"modelProtocols":["gemini"],"requestedModelId":"gemini-3.8-flash","executionClientId":"gemini-cli",
				"skipped":[],"ownDefaultModel":false,"degradedChannel":false,"channelDown":false,"incompatible":null,
				"reason":"env override AIOS_MODEL_SECURITY_REVIEWER for role=\"security-reviewer\"","cost":"medium","speed":"medium","contextWindow":"1M",
				"cliCommand":"gemini -m gemini-3.8-flash --yolo -p \"[security-review] Audit secrets\"",
				"fallback":["glm-5.2","claude-opus-4-8","gpt-6-astra"],"profile":"","confidence":null,
				"matchedSignals":[],"why":[],"recommendedPhases":[],"intentGate":null
			}`,
		},
		{
			name:        "discipline-role-preferred-model",
			role:        "discipline-explorer",
			description: "",
			expected: `{
				"role":"discipline-explorer","taskType":"research","modelId":"gemini-3.8-flash","modelLabel":"Gemini-3.8-Flash (Google)",
				"provider":"gemini","clientId":"gemini-cli","explicit":false,"contractMode":"",
				"modelProtocols":["gemini"],"requestedModelId":"gemini-3.8-flash","executionClientId":"gemini-cli",
				"skipped":[],"ownDefaultModel":false,"degradedChannel":false,"channelDown":false,"incompatible":null,
				"reason":"discipline agent preferred model for role=\"discipline-explorer\"","cost":"medium","speed":"medium","contextWindow":"1M",
				"cliCommand":"gemini -m gemini-3.8-flash --yolo -p \"[research] discipline-explorer\"",
				"fallback":["deepseek-v4","claude-sonnet-5","gpt-5.6-sol"],"profile":"","confidence":null,
				"matchedSignals":[],"why":[],"recommendedPhases":[],"intentGate":null
			}`,
		},
		{
			name:        "unknown-role-uses-active-model",
			role:        "custom-unknown-role",
			description: "Do custom work",
			expected: `{
				"role":"custom-unknown-role","taskType":"general","modelId":"claude-sonnet","modelLabel":"Claude Sonnet 4.6 (Anthropic)",
				"provider":"claude","clientId":"claude-code","explicit":false,"contractMode":"",
				"modelProtocols":["claude"],"requestedModelId":"claude-sonnet","executionClientId":"claude-code",
				"skipped":[],"ownDefaultModel":false,"degradedChannel":false,"channelDown":false,"incompatible":null,
				"reason":"no role default, using active model","cost":"medium","speed":"fast","contextWindow":"200K",
				"cliCommand":"claude --model claude-sonnet-4-6 --dangerously-skip-permissions -p \"[general] Do custom work\"",
				"fallback":["deepseek-v4","glm-5.2","claude-sonnet-5"],"profile":"","confidence":null,
				"matchedSignals":[],"why":[],"recommendedPhases":[],"intentGate":null
			}`,
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			actual, err := routing.Role(context.Background(), c.role, c.description, c.env, clients)
			if err != nil {
				t.Fatal(err)
			}
			compareProjection(t, actual, parseJSONValue(t, c.expected))
		})
	}
}

func TestNativeClarityOriginalThresholdsSignalsNegationAndUTF16(t *testing.T) {
	longUTF16Prefix := strings.Repeat("😀", 75) + " auth token " + strings.Repeat("a", 20)
	// 75*2 = 150 UTF-16 units + 12 (" auth token ") = 162 > 160 -> clipped at 159 UTF-16 units + "..."
	clippedSample := text16.FromUnits(text16.Units(longUTF16Prefix)[:159]) + "..."

	cases := []struct {
		name      string
		sessionID string
		report    string
		run       string
		env       map[string]string
		expected  string
	}{
		{
			name:      "clear-below-thresholds",
			sessionID: "s1",
			report:    `{"status":{"counts":{"blocked":1}},"signals":{"failures":{"top":[]}},"recommendations":{"fix":[],"promote":[]}}`,
			run:       `{"jobRuns":[{"turnId":"t1","workItemRefs":["wi.1"],"output":{"payload":{"taskTitle":"Refactor helper","filesTouched":["scripts/a.mjs"]}}}]}`,
			expected: `{
				"sessionId":"s1","needsHuman":false,"decision":"allow","status":"clear","reasons":[],"warnings":[],
				"question":"","recommendedAction":"Continue automation.","resumeCommand":"",
				"metrics":{
					"blockedCheckpoints":1,"blockedCheckpointsTotal":1,"blockedCheckpointsExcluded":0,
					"conflictingRecommendations":false,"fixRecommendations":0,"promoteRecommendations":0,
					"filesTouched":1,"filesTouchedList":["scripts/a.mjs"],"blockedCheckpointThreshold":2,"maxFilesTouched":25,
					"payloadSnippetCount":1,"boundarySnippetCount":1,
					"sensitiveCommandSignals":[],"externalWriteSignals":[],"boundaryCrossingSignals":[],"riskSignalCount":0,
					"dispatchTurnIds":["t1"],"dispatchWorkItemRefs":["wi.1"]
				},
				"nextActions":["Continue automation"]
			}`,
		},
		{
			name:      "blocked-threshold-with-clarity-exclusion-and-conflict",
			sessionID: "s2",
			report: `{
				"status":{"counts":{"blocked":3}},
				"signals":{"failures":{"top":[{"category":"clarity-needs-input","count":1}]}},
				"recommendations":{"fix":[{"targetId":"fix.1"}],"promote":[{"targetId":"promote.1"}]}
			}`,
			run: `{"jobRuns":[]}`,
			env: map[string]string{"AIOS_HUMAN_GATE_BLOCKED_THRESHOLD": "2"},
			expected: `{
				"sessionId":"s2","needsHuman":true,"decision":"clarify","status":"needs-input",
				"reasons":[
					"blocked checkpoints (2) reached threshold (2) after excluding clarity checkpoints (1)",
					"learn-eval has conflicting fix (1) and promote (1) recommendations"
				],
				"warnings":[],
				"question":"Please clarify before automation continues: how should the harness resolve this gate? Reason: blocked checkpoints (2) reached threshold (2) after excluding clarity checkpoints (1)",
				"recommendedAction":"Pause automation until the operator answers the gate question.",
				"resumeCommand":"aios orchestrate --session s2 --dispatch local --execute live --format json",
				"metrics":{
					"blockedCheckpoints":2,"blockedCheckpointsTotal":3,"blockedCheckpointsExcluded":1,
					"conflictingRecommendations":true,"fixRecommendations":1,"promoteRecommendations":1,
					"filesTouched":0,"filesTouchedList":[],"blockedCheckpointThreshold":2,"maxFilesTouched":25,
					"payloadSnippetCount":0,"boundarySnippetCount":0,
					"sensitiveCommandSignals":[],"externalWriteSignals":[],"boundaryCrossingSignals":[],"riskSignalCount":0,
					"dispatchTurnIds":[],"dispatchWorkItemRefs":[]
				},
				"nextActions":[
					"Answer the clarity-gate question or resolve the unclear signal",
					"Rerun: aios orchestrate --session s2 --dispatch local --execute live --format json",
					"Checkpoint the decision before retrying automation"
				]
			}`,
		},
		{
			name:      "negated-sensitive-commands-suppressed",
			sessionID: "s3",
			report:    `{}`,
			run: `{
				"jobRuns":[{
					"output":{"payload":{
						"taskTitle":"Cleanup guide",
						"findings":["Do not run sudo apt-get upgrade in CI","rm -rf is not allowed on shared roots"]
					}}
				}]
			}`,
			expected: `{
				"sessionId":"s3","needsHuman":false,"decision":"allow","status":"clear","reasons":[],"warnings":[],
				"question":"","recommendedAction":"Continue automation.","resumeCommand":"",
				"metrics":{
					"blockedCheckpoints":0,"blockedCheckpointsTotal":0,"blockedCheckpointsExcluded":0,
					"conflictingRecommendations":false,"fixRecommendations":0,"promoteRecommendations":0,
					"filesTouched":0,"filesTouchedList":[],"blockedCheckpointThreshold":2,"maxFilesTouched":25,
					"payloadSnippetCount":3,"boundarySnippetCount":1,
					"sensitiveCommandSignals":[],"externalWriteSignals":[],"boundaryCrossingSignals":[],"riskSignalCount":0,
					"dispatchTurnIds":[],"dispatchWorkItemRefs":[]
				},
				"nextActions":["Continue automation"]
			}`,
		},
		{
			name:      "sensitive-external-boundary-and-utf16-clip",
			sessionID: "",
			report:    `{}`,
			run: `{
				"jobRuns":[{
					"output":{"payload":{
						"taskTitle":` + mustQuote(t, longUTF16Prefix) + `,
						"recommendations":["Run git push origin main after build"],
						"filesTouched":["../outside.txt","src/ok.go"]
					}}
				}]
			}`,
			env: map[string]string{"AIOS_HUMAN_GATE_MAX_FILES": "1"},
			expected: `{
				"sessionId":"","needsHuman":true,"decision":"approval-required","status":"needs-input",
				"reasons":[
					"files touched (2) exceed safety threshold (1)",
					"sensitive command signals detected (1)",
					"external write signals detected (1)",
					"auth/payment/policy boundary signals detected (1)"
				],
				"warnings":[],
				"question":"Please confirm before automation continues: may the harness proceed past this sensitive gate? Reason: files touched (2) exceed safety threshold (1)",
				"recommendedAction":"Pause automation until the operator answers the gate question.",
				"resumeCommand":"aios orchestrate --dispatch local --execute live --format json",
				"metrics":{
					"blockedCheckpoints":0,"blockedCheckpointsTotal":0,"blockedCheckpointsExcluded":0,
					"conflictingRecommendations":false,"fixRecommendations":0,"promoteRecommendations":0,
					"filesTouched":2,"filesTouchedList":["../outside.txt","src/ok.go"],"blockedCheckpointThreshold":2,"maxFilesTouched":1,
					"payloadSnippetCount":2,"boundarySnippetCount":1,
					"sensitiveCommandSignals":[{"id":"git-push","label":"git push","sample":"Run git push origin main after build"}],
					"externalWriteSignals":[{"id":"path-outside-repo","label":"outside-repo write target","sample":"../outside.txt"}],
					"boundaryCrossingSignals":[{"id":"auth","label":"auth boundary","sample":` + mustQuote(t, clippedSample) + `}],
					"riskSignalCount":3,
					"dispatchTurnIds":[],"dispatchWorkItemRefs":[]
				},
				"nextActions":[
					"Review the gate question and confirm whether the sensitive next action is allowed",
					"Rerun: aios orchestrate --dispatch local --execute live --format json",
					"If not approved, revise the plan to avoid the sensitive action"
				]
			}`,
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			actual := clarity.Evaluate(c.sessionID, parseJSONValue(t, c.report), parseJSONValue(t, c.run), c.env)
			compareProjection(t, actual, parseJSONValue(t, c.expected))
		})
	}
}

func mustQuote(t *testing.T, s string) string {
	t.Helper()
	raw, err := text16.Marshal(s)
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}
