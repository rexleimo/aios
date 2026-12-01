package team_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"io/fs"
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
func copyStatusFiles(t *testing.T, source, target string) {
	t.Helper()
	if err := filepath.WalkDir(source, func(file string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		relative, err := filepath.Rel(source, file)
		if err != nil {
			return err
		}
		destination := filepath.Join(target, relative)
		if entry.IsDir() {
			return os.MkdirAll(destination, 0755)
		}
		raw, err := os.ReadFile(file)
		if err != nil {
			return err
		}
		return os.WriteFile(destination, raw, 0644)
	}); err != nil {
		t.Fatal(err)
	}
}

func TestSDKStatusStreamActualCanonicalWatchMatchesOriginalFramesAndJoins(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join(os.Getenv("TEAM_COMPLETION_SANDBOX"), "status-public-source-fixtures.json"))
	if err != nil {
		t.Fatal(err)
	}
	fixture, err := j.Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	var registry statusRegistry
	if err = text16.Unmarshal(raw, &registry); err != nil {
		t.Fatal(err)
	}
	row := fixture.Get("cases").Items[12]
	root := t.TempDir()
	copyStatusFiles(t, row.Get("nativeRoot").Text, root)
	owner := &executioncontext.Context{Workspace: root, Env: map[string]string{"AIOS_PROJECT_ROOT": root, "AIOS_PROJECT_STATE_DIR": filepath.Join(root, ".aios"), "AIOS_NO_WORKSPACE_REGISTRY": "1", "AIOS_WATCH_STALLED_MS": "1000"}}
	defer owner.Close()
	at := time.UnixMilli(int64(row.Get("times").Items[0].Num))
	operations := &views.Operations{Context: owner, Registry: registry, Now: func() time.Time { return at }, CacheNow: func() time.Time { return at }}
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
	if err = encoder.Encode(map[string]any{"schemaVersion": 1, "op": "team-status", "inputs": row.Get("options"), "callbacks": []string{"status"}}); err != nil {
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
				want, _ := j.Stringify(row.Get("loopOptions"), 0)
				if !bytes.Equal(got, want) {
					t.Fatalf("watch metadata native=%s source=%s", got, want)
				}
			case "frame":
				frames.Items = append(frames.Items, call.Get("input"))
				next := len(frames.Items)
				more := next < len(row.Get("frames").Items)
				if more {
					at = time.UnixMilli(int64(row.Get("times").Items[next].Num))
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
			want, _ := j.Stringify(row.Get("expected"), 0)
			if !bytes.Equal(got, want) {
				t.Fatalf("original status return native=%s source=%s", got, want)
			}
			got, _ = j.Stringify(frames, 0)
			want, _ = j.Stringify(row.Get("frames"), 0)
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
