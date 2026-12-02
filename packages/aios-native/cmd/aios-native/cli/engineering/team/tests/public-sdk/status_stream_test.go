package team_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"testing"
	"time"

	cli "github.com/rexleimo/aios/packages/aios-native/cmd/aios-native/cli/engineering/team"
	"github.com/rexleimo/aios/packages/aios-native/internal/contextdb"
	executioncontext "github.com/rexleimo/aios/packages/aios-native/internal/engineering/execution/lifecycle"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/team"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/team/bindings/orchestration/learning/views"
	j "github.com/rexleimo/aios/packages/aios-native/internal/interception/jsonvalue"
)

type statusRegistry struct {
	Providers      map[string]views.ProviderInfo
	AgentProviders map[string]string
}

func (r statusRegistry) Provider(_ context.Context, name string) (views.ProviderInfo, error) {
	return r.Providers[name], nil
}
func (r statusRegistry) FromRuntime(_ context.Context, name string) (string, bool, error) {
	provider := r.AgentProviders[name]
	return provider, r.Providers[provider].TeamSupported, nil
}

func defaultStatusRegistry() statusRegistry {
	return statusRegistry{
		Providers: map[string]views.ProviderInfo{
			"codex": {Agent: "codex-cli", TeamSupported: true},
		},
		AgentProviders: map[string]string{
			"codex-cli": "codex",
		},
	}
}

func seedStatusWorkspace(t *testing.T, extraEnv map[string]string) (*executioncontext.Context, string) {
	t.Helper()
	root := t.TempDir()
	env := map[string]string{
		"AIOS_PROJECT_ROOT":          root,
		"AIOS_PROJECT_STATE_DIR":     filepath.Join(root, ".aios"),
		"AIOS_NO_WORKSPACE_REGISTRY": "1",
	}
	for k, v := range extraEnv {
		env[k] = v
	}
	owner := &executioncontext.Context{Workspace: root, Env: env}
	if err := owner.Open(); err != nil {
		t.Fatal(err)
	}
	const sessionID = "sess-watch-1"
	const stamp = "2026-04-01T10:00:00.000Z"
	if _, err := owner.Data.CreateSession(context.Background(), contextdb.Record{
		"sessionId": sessionID,
		"agent":     "codex-cli",
		"project":   "status-stream-fixture",
		"goal":      "Verify canonical status stream",
		"status":    "running",
	}); err != nil {
		t.Fatal(err)
	}
	paths := owner.Data.SessionPaths(sessionID)
	meta := `{"schemaVersion":1,"sessionId":"` + sessionID + `","agent":"codex-cli","project":"status-stream-fixture","goal":"Verify canonical status stream","status":"running","createdAt":"` + stamp + `","updatedAt":"` + stamp + `"}` + "\n"
	if err := os.WriteFile(paths.Meta, []byte(meta), 0644); err != nil {
		t.Fatal(err)
	}
	artifactPath := filepath.Join(paths.Dir, "artifacts", "dispatch-run-20260401T100000Z.json")
	if err := os.MkdirAll(filepath.Dir(artifactPath), 0755); err != nil {
		t.Fatal(err)
	}
	artifact := `{
		"schemaVersion":1,
		"kind":"orchestration.dispatch-run",
		"persistedAt":"` + stamp + `",
		"sessionId":"` + sessionID + `",
		"dispatchRun":{
			"mode":"live",
			"ok":false,
			"executorRegistry":["codex-cli"],
			"jobRuns":[
				{"jobId":"phase.plan","role":"planner","jobType":"phase","status":"done","executor":"codex-cli"},
				{"jobId":"phase.implement","role":"implementer","jobType":"phase","status":"blocked","executor":"codex-cli"}
			]
		}
	}` + "\n"
	if err := os.WriteFile(artifactPath, []byte(artifact), 0644); err != nil {
		t.Fatal(err)
	}
	return owner, sessionID
}

func TestSDKStatusStreamActualCanonicalWatchMatchesOriginalFramesAndJoins(t *testing.T) {
	owner, sessionID := seedStatusWorkspace(t, map[string]string{"AIOS_WATCH_STALLED_MS": "1000"})
	defer owner.Close()

	baseTime, err := time.Parse(time.RFC3339Nano, "2026-04-01T10:00:00.000Z")
	if err != nil {
		t.Fatal(err)
	}
	times := []time.Time{baseTime, baseTime.Add(1500 * time.Millisecond)}
	at := times[0]
	operations := &views.Operations{
		Context:  owner,
		Registry: defaultStatusRegistry(),
		Now:      func() time.Time { return at },
		CacheNow: func() time.Time { return at },
	}

	options, err := j.Parse([]byte(`{"sessionId":"` + sessionID + `","provider":"codex","preset":"minimal","watch":true,"intervalMs":"auto"}`))
	if err != nil {
		t.Fatal(err)
	}
	wantLoopOptions, err := j.Parse([]byte(`{"intervalMs":250,"adaptiveInterval":{"minIntervalMs":250,"maxIntervalMs":2000,"backoffMultiplier":2}}`))
	if err != nil {
		t.Fatal(err)
	}
	wantFrames := j.Arr(
		j.Str("session="+sessionID+" | provider=codex | agent=codex-cli | status=running | updatedAt=2026-04-01T10:00:00.000Z\n"+
			"dispatch=blocked(1) jobs=1/2 blk=1 tool=codex-cli:1/2\n"+
			"watch: render=auto(250-2000ms) data-refresh=auto(250-2000ms) fast=off data-age=0ms\n"),
		j.Str("session="+sessionID+" | provider=codex | agent=codex-cli | status=running | updatedAt=2026-04-01T10:00:00.000Z\n"+
			"dispatch=blocked(1) jobs=1/2 blk=1 tool=codex-cli:1/2\n"+
			"watch: render=auto(250-2000ms) data-refresh=auto(250-2000ms) fast=off data-age=0ms stalled=on(1500ms>=1000ms tools=codex-cli:1/2(r=0 b=1 q=0))\n"),
	)
	wantResult := j.Obj(j.Field("exitCode", j.Num(0)))

	input, inputWriter := io.Pipe()
	outputReader, output := io.Pipe()
	defer input.Close()
	defer inputWriter.Close()
	defer outputReader.Close()
	defer output.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	watcherJoined := make(chan struct{})
	go func() {
		defer close(watcherJoined)
		<-ctx.Done()
		inputWriter.CloseWithError(ctx.Err())
		outputReader.CloseWithError(ctx.Err())
	}()
	defer func() { cancel(); <-watcherJoined }()
	done := make(chan error, 1)
	go func() { done <- cli.SDK(ctx, input, output, team.Application{Operations: operations}); output.Close() }()
	encoder, decoder := json.NewEncoder(inputWriter), json.NewDecoder(outputReader)
	if err = encoder.Encode(map[string]any{"schemaVersion": 1, "op": "team-status", "inputs": options, "callbacks": []string{"status"}}); err != nil {
		t.Fatal(err)
	}
	frames := j.Arr()
	closed, opened := 0, 0
	finished := false
	for {
		var message struct {
			Protocol, Type, Kind string
			ID                   uint64
			Inputs               json.RawMessage
			Result               json.RawMessage
			Error                string
		}
		if err = decoder.Decode(&message); err != nil {
			t.Fatal("SDK status stream ended without result", err)
		}
		if message.Protocol != "aios.collaboration.callback.v1" {
			t.Fatal("protocol changed", message.Protocol)
		}
		switch message.Type {
		case "call":
			if message.Kind != "status" {
				t.Fatal("unexpected callback", message.Kind)
			}
			call, err := j.Parse(message.Inputs)
			if err != nil {
				t.Fatal(err)
			}
			reply := j.Value{Kind: j.Null}
			switch call.Get("method").Text {
			case "open":
				opened++
				got, _ := j.Stringify(call.Get("input"), 0)
				want, _ := j.Stringify(wantLoopOptions, 0)
				if !bytes.Equal(got, want) {
					t.Fatalf("watch metadata native=%s source=%s", got, want)
				}
			case "frame":
				frames.Items = append(frames.Items, call.Get("input"))
				next := len(frames.Items)
				more := next < len(wantFrames.Items)
				if more {
					at = times[next]
				}
				reply = j.Obj(j.Field("continue", j.Bool(more)))
			case "close":
				closed++
			default:
				t.Fatal("unexpected status method", call.Get("method").Text)
			}
			if err = encoder.Encode(map[string]any{"protocol": message.Protocol, "type": "reply", "id": message.ID, "result": reply}); err != nil {
				t.Fatal(err)
			}
		case "callbacks-finished":
			finished = true
			if opened != 1 || closed != 1 {
				t.Fatal("status callback owner not joined before barrier", opened, closed)
			}
			if err = encoder.Encode(map[string]any{"protocol": message.Protocol, "type": "end"}); err != nil {
				t.Fatal(err)
			}
		case "result":
			if !finished || message.Error != "" {
				t.Fatal("result before owner barrier or operation failure", finished, message.Error)
			}
			actual, err := j.Parse(message.Result)
			if err != nil {
				t.Fatal(err)
			}
			got, _ := j.Stringify(actual, 0)
			want, _ := j.Stringify(wantResult, 0)
			if !bytes.Equal(got, want) {
				t.Fatalf("original status return native=%s source=%s", got, want)
			}
			got, _ = j.Stringify(frames, 0)
			want, _ = j.Stringify(wantFrames, 0)
			if !bytes.Equal(got, want) {
				t.Fatalf("actual stream lost original watch frames\nnative=%s\nsource=%s", got, want)
			}
			if err = <-done; err != nil {
				t.Fatal(err)
			}
			return
		default:
			t.Fatal("unexpected SDK frame", message.Type)
		}
	}
}
