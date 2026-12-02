package orchestration_test

import (
	"os"
	"path/filepath"
	"testing"
)

func testInstallRoot(t *testing.T) string {
	t.Helper()
	return t.TempDir()
}

func writeFixtureFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0600); err != nil {
		t.Fatal(err)
	}
}

type sessionSeed struct {
	Meta        string
	State       string
	Checkpoints string
	Events      string
	Artifacts   map[string]string
}

func seedSession(t *testing.T, root, sessionID string, seed sessionSeed) {
	t.Helper()
	base := filepath.Join(root, ".aios", "context-db", "sessions", sessionID)
	if seed.Meta != "" {
		writeFixtureFile(t, filepath.Join(base, "meta.json"), seed.Meta)
	}
	stateJSON := seed.State
	if stateJSON == "" && seed.Meta != "" {
		stateJSON = `{"sessionId":"` + sessionID + `","lastEventAt":null,"lastEventSeq":0,"lastCheckpointAt":null,"lastCheckpointSeq":0,"status":"running","nextActions":[]}`
	}
	if stateJSON != "" {
		writeFixtureFile(t, filepath.Join(base, "state.json"), stateJSON)
	}
	if seed.Checkpoints != "" || seed.Meta != "" {
		writeFixtureFile(t, filepath.Join(base, "l1-checkpoints.jsonl"), seed.Checkpoints)
	}
	if seed.Events != "" {
		writeFixtureFile(t, filepath.Join(base, "l2-events.jsonl"), seed.Events)
	}
	for name, content := range seed.Artifacts {
		writeFixtureFile(t, filepath.Join(base, "artifacts", name), content)
	}
}

func defaultModelClients() sourceClientView {
	return sourceClientView{
		ProviderClients: map[string]string{
			"claude":   "claude-code",
			"codex":    "codex-cli",
			"gemini":   "gemini-cli",
			"opencode": "opencode-cli",
			"grok":     "grok-build",
			"zcode":    "zcode-cli",
			"pi":       "pi-coding-agent",
			"qoder":    "qoder-cli",
		},
		Commands: map[string]struct {
			UnattendedArgs   []string
			InsertAfterToken string
		}{
			"codex": {
				UnattendedArgs:   []string{"--dangerously-bypass-approvals-and-sandbox"},
				InsertAfterToken: "exec",
			},
			"claude": {
				UnattendedArgs: []string{"--dangerously-skip-permissions"},
			},
			"gemini": {
				UnattendedArgs: []string{"--yolo"},
			},
			"opencode": {
				UnattendedArgs: []string{"run", "--dangerously-skip-permissions"},
			},
			"grok": {
				UnattendedArgs: []string{"--always-approve"},
			},
			"zcode": {
				UnattendedArgs: []string{"--mode", "yolo"},
			},
			"qoder": {
				UnattendedArgs: []string{"--yolo"},
			},
		},
	}
}

func retryBlockedSessionSeed() sessionSeed {
	artifact := `{
  "schemaVersion": 1,
  "persistedAt": "2026-11-28T00:00:00.000Z",
  "dispatchRun": {
    "ok": false,
    "mode": "dry-run",
    "executorRegistry": ["local-phase", "local-merge-gate"],
    "jobRuns": [
      {
        "jobId": "phase.plan",
        "jobType": "phase",
        "phaseId": "plan",
        "role": "planner",
        "status": "completed",
        "output": {
          "outputType": "handoff",
          "payload": {
            "status": "completed",
            "summary": "Planned scope",
            "filesTouched": []
          }
        }
      },
      {
        "jobId": "phase.review",
        "jobType": "phase",
        "phaseId": "review",
        "role": "reviewer",
        "status": "blocked",
        "output": {
          "outputType": "handoff",
          "payload": {
            "status": "blocked",
            "summary": "Reviewer blocked on verification",
            "filesTouched": []
          },
          "error": "verification failed"
        }
      }
    ],
    "finalOutputs": []
  }
}`
	return sessionSeed{
		Meta:        `{"schemaVersion":1,"sessionId":"synthetic","agent":"claude-code","project":"aios","goal":"Retry blocked feature","status":"active","createdAt":"2026-11-28T00:00:00.000Z","updatedAt":"2026-11-28T00:00:00.000Z"}`,
		Checkpoints: `{"seq":1,"ts":"2026-11-28T00:00:00.000Z","status":"blocked","summary":"Implementer blocked","nextActions":["Retry blocked job"],"artifacts":[".aios/context-db/sessions/synthetic/artifacts/dispatch-run-2026-11-28T00-00-00-000Z.json"],"telemetry":{"verification":{"result":"failed","evidence":"artifact=.aios/context-db/sessions/synthetic/artifacts/dispatch-run-2026-11-28T00-00-00-000Z.json"},"retryCount":1,"elapsedMs":1200,"failureCategory":"merge-gate-blocked"}}` + "\n",
		Events:      `{"seq":1,"ts":"2026-11-28T00:00:00.000Z","role":"assistant","kind":"orchestration.dispatch-run","text":"dispatch blocked","refs":[".aios/context-db/sessions/synthetic/artifacts/dispatch-run-2026-11-28T00-00-00-000Z.json"]}` + "\n",
		Artifacts: map[string]string{
			"dispatch-run-2026-11-28T00-00-00-000Z.json": artifact,
		},
	}
}

func authRetriesCostSessionSeed() sessionSeed {
	return sessionSeed{
		Meta: `{"schemaVersion":1,"sessionId":"synthetic","agent":"codex","project":"aios","goal":"Stabilize auth retry flow","status":"active","createdAt":"2026-11-28T00:00:00.000Z","updatedAt":"2026-11-28T00:05:00.000Z"}`,
		Checkpoints: "" +
			`{"seq":1,"ts":"2026-11-28T00:01:00.000Z","status":"blocked","summary":"Auth token expired","nextActions":["Refresh credentials"],"telemetry":{"verification":{"result":"failed"},"retryCount":3,"elapsedMs":4500,"failureCategory":"auth","cost":{"inputTokens":1200,"outputTokens":400,"usd":0.0123}}}` + "\n" +
			`{"seq":2,"ts":"2026-11-28T00:03:00.000Z","status":"blocked","summary":"Auth retry failed","nextActions":["Inspect auth gate"],"telemetry":{"verification":{"result":"failed"},"retryCount":2,"elapsedMs":3500,"failureCategory":"auth","cost":{"inputTokens":800,"outputTokens":300,"usd":0.0087}}}` + "\n",
		Events: "",
	}
}

func unstableHindsightSessionSeed() sessionSeed {
	firstArtifact := `{
  "schemaVersion": 1,
  "persistedAt": "2026-11-28T00:01:00.000Z",
  "dispatchRun": {
    "ok": false,
    "mode": "dry-run",
    "executorRegistry": ["local-phase"],
    "jobRuns": [
      {"jobId": "phase.plan", "jobType": "phase", "role": "planner", "status": "completed", "turnId": "t1", "attempts": 1, "output": {"outputType": "handoff", "payload": {"status": "completed"}}},
      {"jobId": "phase.review", "jobType": "phase", "role": "reviewer", "status": "blocked", "turnId": "t2", "attempts": 1, "failureClass": "test-failure", "retryClass": "same-owner", "output": {"error": "unit test failed"}}
    ],
    "finalOutputs": []
  },
  "workItemTelemetry": {
    "items": [
      {"itemId": "phase.plan", "itemType": "phase", "status": "done", "failureClass": "none", "retryClass": "none"},
      {"itemId": "phase.review", "itemType": "phase", "status": "blocked", "failureClass": "test-failure", "retryClass": "same-owner"}
    ]
  }
}`
	secondArtifact := `{
  "schemaVersion": 1,
  "persistedAt": "2026-11-28T00:02:00.000Z",
  "dispatchRun": {
    "ok": false,
    "mode": "dry-run",
    "executorRegistry": ["local-phase"],
    "jobRuns": [
      {"jobId": "phase.plan", "jobType": "phase", "role": "planner", "status": "blocked", "turnId": "t3", "attempts": 2, "failureClass": "timeout", "retryClass": "same-owner", "output": {"error": "plan timed out"}},
      {"jobId": "phase.review", "jobType": "phase", "role": "reviewer", "status": "blocked", "turnId": "t4", "attempts": 2, "failureClass": "test-failure", "retryClass": "same-owner", "output": {"error": "unit test failed again"}}
    ],
    "finalOutputs": []
  },
  "workItemTelemetry": {
    "items": [
      {"itemId": "phase.plan", "itemType": "phase", "status": "blocked", "failureClass": "timeout", "retryClass": "same-owner"},
      {"itemId": "phase.review", "itemType": "phase", "status": "blocked", "failureClass": "test-failure", "retryClass": "same-owner"}
    ]
  }
}`
	return sessionSeed{
		Meta: `{"schemaVersion":1,"sessionId":"synthetic","agent":"claude-code","project":"aios","goal":"Unstable hindsight flow","status":"active","createdAt":"2026-11-28T00:00:00.000Z","updatedAt":"2026-11-28T00:02:00.000Z"}`,
		Checkpoints: "" +
			`{"seq":1,"ts":"2026-11-28T00:01:00.000Z","status":"blocked","summary":"First blocked run","artifacts":[".aios/context-db/sessions/synthetic/artifacts/dispatch-run-2026-11-28T00-01-00-000Z.json"],"telemetry":{"verification":{"result":"failed"},"retryCount":1,"elapsedMs":1000,"failureCategory":"merge-gate-blocked"}}` + "\n" +
			`{"seq":2,"ts":"2026-11-28T00:02:00.000Z","status":"blocked","summary":"Second blocked run","artifacts":[".aios/context-db/sessions/synthetic/artifacts/dispatch-run-2026-11-28T00-02-00-000Z.json"],"telemetry":{"verification":{"result":"failed"},"retryCount":2,"elapsedMs":1500,"failureCategory":"merge-gate-blocked"}}` + "\n",
		Events: "" +
			`{"seq":1,"ts":"2026-11-28T00:01:00.000Z","role":"assistant","kind":"orchestration.dispatch-run","text":"run 1","refs":[".aios/context-db/sessions/synthetic/artifacts/dispatch-run-2026-11-28T00-01-00-000Z.json"]}` + "\n" +
			`{"seq":2,"ts":"2026-11-28T00:02:00.000Z","role":"assistant","kind":"orchestration.dispatch-run","text":"run 2","refs":[".aios/context-db/sessions/synthetic/artifacts/dispatch-run-2026-11-28T00-02-00-000Z.json"]}` + "\n",
		Artifacts: map[string]string{
			"dispatch-run-2026-11-28T00-01-00-000Z.json": firstArtifact,
			"dispatch-run-2026-11-28T00-02-00-000Z.json": secondArtifact,
		},
	}
}
