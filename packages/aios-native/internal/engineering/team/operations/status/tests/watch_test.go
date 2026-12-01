package status_test

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	cli "github.com/rexleimo/aios/packages/aios-native/cmd/aios-native/cli/engineering/team"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/team"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/team/operations/status"
	j "github.com/rexleimo/aios/packages/aios-native/internal/interception/jsonvalue"
)

func TestWatchSourceCadenceMetadataAndStallThroughPublicSDK(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join(os.Getenv("TEAM_COMPLETION_SANDBOX"), "watch-source-fixtures.json"))
	if err != nil {
		t.Fatal(err)
	}
	fixture, err := j.Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	for _, row := range fixture.Get("cases").Items {
		t.Run(row.Get("name").Text, func(t *testing.T) {
			request, _ := j.Stringify(j.Obj(j.Field("schemaVersion", j.Num(1)), j.Field("op", row.Get("op")), j.Field("inputs", row.Get("inputs"))), 0)
			var output bytes.Buffer
			if err := cli.SDK(context.Background(), bytes.NewReader(request), &output, team.Application{}); err != nil {
				t.Fatal(err)
			}
			actual, err := j.Parse(output.Bytes())
			if err != nil {
				t.Fatal(err)
			}
			native, _ := j.Stringify(actual, 0)
			source, _ := j.Stringify(row.Get("expected"), 0)
			if !bytes.Equal(native, source) {
				t.Fatalf("original watch projection changed\nnative=%s\nsource=%s", native, source)
			}
		})
	}
}
func TestNativeWatchLoopOriginalANSIErrorAndAdaptiveTiming(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join(os.Getenv("TEAM_COMPLETION_SANDBOX"), "watch-source-fixtures.json"))
	if err != nil {
		t.Fatal(err)
	}
	fixture, err := j.Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	for _, row := range fixture.Get("loops").Items {
		t.Run(row.Get("name").Text, func(t *testing.T) {
			var output, stderr bytes.Buffer
			calls := 0
			delays := j.Arr()
			loop := status.NativeLoop{Output: &output, Error: &stderr, TTY: func() bool { return row.Get("tty").Bool }, Env: map[string]string{"CI": row.Get("env").Get("CI").Text}, Wait: func(_ context.Context, delay time.Duration) error {
				delays.Items = append(delays.Items, j.Num(float64(delay/time.Millisecond)))
				if calls >= len(row.Get("values").Items) {
					return status.ErrStopped
				}
				return nil
			}}
			render := func(context.Context) (string, error) {
				index := calls
				calls++
				if fail := row.Get("failAt"); fail.Kind == j.Number && int(fail.Num) == index {
					return "", errors.New("original render failure")
				}
				return row.Get("values").Items[min(index, len(row.Get("values").Items)-1)].Text, nil
			}
			code, err := loop.Watch(context.Background(), render, j.Obj(j.Field("intervalMs", row.Get("intervalMs")), j.Field("adaptiveInterval", row.Get("adaptiveInterval"))))
			if err != nil || code != int(row.Get("exitCode").Num) || output.String() != row.Get("stdout").Text || stderr.String() != row.Get("stderr").Text {
				t.Fatalf("native loop source exit/ANSI/error mismatch code=%d err=%v\nnative=%q stderr=%q\nsource=%q stderr=%q", code, err, output.String(), stderr.String(), row.Get("stdout").Text, row.Get("stderr").Text)
			}
			if !row.Get("adaptiveInterval").Nullish() {
				got, _ := j.Stringify(delays, 0)
				want, _ := j.Stringify(row.Get("delays"), 0)
				if !bytes.Equal(got, want) {
					t.Fatalf("source adaptive wake timing native=%s source=%s", got, want)
				}
			} else {
				for _, delay := range delays.Items {
					if delay.Num != row.Get("intervalMs").Num {
						t.Fatal("fixed cadence drifted", delays)
					}
				}
			}
		})
	}
}
func TestNativeWatchTimerCancellationRestoresCursorAndPreservesContextError(t *testing.T) {
	var output, stderr bytes.Buffer
	ctx, cancel := context.WithCancel(context.Background())
	loop := status.NativeLoop{Output: &output, Error: &stderr, TTY: func() bool { return true }}
	code, err := loop.Watch(ctx, func(context.Context) (string, error) { cancel(); return "last frame\n", nil }, j.Obj(j.Field("intervalMs", j.Num(250))))
	if err != context.Canceled || code != 0 || stderr.Len() != 0 || !bytes.HasSuffix(output.Bytes(), []byte("\x1b[?25h\x1b[2J\x1b[H")) {
		t.Fatal("cancelled native timer leaked cursor/error contract", code, err, output.String(), stderr.String())
	}
}
