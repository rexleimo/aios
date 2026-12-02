package team_test

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"strings"
	"testing"
	"time"

	cli "github.com/rexleimo/aios/packages/aios-native/cmd/aios-native/cli/engineering/team"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/team"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/team/bindings/orchestration/learning/views"
	p "github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow/plan"
)

func TestSDKStatusStreamRejectsMissingContinuationAndJoinsAfterErrorsOrEOF(t *testing.T) {
	at, err := time.Parse(time.RFC3339Nano, "2026-04-01T10:00:00.000Z")
	if err != nil {
		t.Fatal(err)
	}
	registry := defaultStatusRegistry()

	for _, scenario := range []struct{ name, want string }{
		{"missing-continue", "status frame reply requires an explicit boolean continue"},
		{"frame-error", "original stream frame error"},
		{"close-error", "original stream close error"},
		{"host-eof", "collaboration callback host closed"},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			data, sessionID := seedStatusWorkspace(t, nil)
			defer data.Close()
			options, err := p.Parse([]byte(`{"sessionId":"` + sessionID + `","provider":"codex","preset":"minimal","watch":true,"intervalMs":"auto"}`))
			if err != nil {
				t.Fatal(err)
			}
			owner := &views.Operations{Context: data, Registry: registry, Now: func() time.Time { return at }}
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
			go func() { done <- cli.SDK(ctx, input, output, team.Application{Operations: owner}); output.Close() }()
			encoder, decoder := json.NewEncoder(inputWriter), json.NewDecoder(outputReader)
			if err := encoder.Encode(map[string]any{"schemaVersion": 1, "op": "team-status", "inputs": options, "callbacks": []string{"status"}}); err != nil {
				t.Fatal(err)
			}
			closes := 0
			finished := false
			for {
				var message struct {
					Protocol, Type, Kind, Error string
					ID                          uint64
					Inputs                      json.RawMessage
				}
				err := decoder.Decode(&message)
				if err != nil {
					if scenario.name != "host-eof" || !errors.Is(err, io.EOF) {
						t.Fatal("stream closed before joined error", err)
					}
					sdkError := <-done
					if sdkError == nil || !strings.Contains(sdkError.Error(), scenario.want) || !finished || closes != 1 {
						t.Fatal("EOF did not join actual callback owner", sdkError, finished, closes)
					}
					return
				}
				switch message.Type {
				case "call":
					call, err := p.Parse(message.Inputs)
					if err != nil {
						t.Fatal(err)
					}
					reply := map[string]any{"protocol": message.Protocol, "type": "reply", "id": message.ID, "result": nil}
					switch call.Get("method").Text {
					case "open":
					case "frame":
						switch scenario.name {
						case "host-eof":
							if err = inputWriter.Close(); err != nil {
								t.Fatal(err)
							}
							continue
						case "missing-continue":
							reply["result"] = map[string]any{}
						case "frame-error":
							reply["error"] = scenario.want
						default:
							reply["result"] = map[string]any{"continue": false}
						}
					case "close":
						closes++
						if scenario.name == "host-eof" {
							continue
						}
						if scenario.name == "close-error" {
							reply["error"] = scenario.want
						}
					default:
						t.Fatal("unknown stream method", call.Get("method").Text)
					}
					if err = encoder.Encode(reply); err != nil {
						t.Fatal(err)
					}
				case "callbacks-finished":
					finished = true
					if scenario.name != "host-eof" {
						if closes != 1 {
							t.Fatal("barrier before stream joined", closes)
						}
						if err = encoder.Encode(map[string]any{"protocol": message.Protocol, "type": "end"}); err != nil {
							t.Fatal(err)
						}
					}
				case "result":
					if scenario.name == "host-eof" || !finished || !strings.Contains(message.Error, scenario.want) || closes != 1 {
						t.Fatal("error result violated stream/owner barrier", scenario.name, message.Error, finished, closes)
					}
					sdkError := <-done
					if sdkError == nil || !strings.Contains(sdkError.Error(), scenario.want) {
						t.Fatal("original stream error changed", sdkError, scenario.want)
					}
					return
				default:
					t.Fatal("unknown SDK message", message.Type)
				}
			}
		})
	}
}
