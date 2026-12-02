package status_test

import (
	"bytes"
	"context"
	"errors"
	"testing"
	"time"

	cli "github.com/rexleimo/aios/packages/aios-native/cmd/aios-native/cli/engineering/team"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/team"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/team/operations/status"
	j "github.com/rexleimo/aios/packages/aios-native/internal/interception/jsonvalue"
)

func mustJSON(t *testing.T, raw string) j.Value {
	t.Helper()
	v, err := j.Parse([]byte(raw))
	if err != nil {
		t.Fatalf("parse fixture json: %v", err)
	}
	return v
}

func TestWatchSourceCadenceMetadataAndStallThroughPublicSDK(t *testing.T) {
	cases := []struct {
		name     string
		op       string
		inputs   string
		expected string
	}{
		{
			name:     "cadence-auto-case-insensitive",
			op:       "team-watch-cadence",
			inputs:   `{"value":"  AUTO  "}`,
			expected: `{"renderIntervalMs":250,"renderIntervalLabel":"auto(250-2000ms)","adaptiveInterval":{"minIntervalMs":250,"maxIntervalMs":2000,"backoffMultiplier":2}}`,
		},
		{
			name:     "cadence-clamp-below-minimum",
			op:       "team-watch-cadence",
			inputs:   `{"value":"100ms","fallbackMs":1000}`,
			expected: `{"renderIntervalMs":250,"renderIntervalLabel":"250ms","adaptiveInterval":null}`,
		},
		{
			name:     "cadence-explicit-ms",
			op:       "team-watch-cadence",
			inputs:   `{"value":"1500","fallbackMs":1000}`,
			expected: `{"renderIntervalMs":1500,"renderIntervalLabel":"1500ms","adaptiveInterval":null}`,
		},
		{
			name:     "cadence-invalid-uses-fallback",
			op:       "team-watch-cadence",
			inputs:   `{"value":"0","fallbackMs":750}`,
			expected: `{"renderIntervalMs":750,"renderIntervalLabel":"750ms","adaptiveInterval":null}`,
		},
		{
			name:     "next-interval-changed-resets-to-min",
			op:       "team-watch-next-interval",
			inputs:   `{"current":1000,"options":{"minIntervalMs":250,"maxIntervalMs":2000,"backoffMultiplier":2,"changed":true}}`,
			expected: `250`,
		},
		{
			name:     "next-interval-unchanged-backs-off",
			op:       "team-watch-next-interval",
			inputs:   `{"current":500,"options":{"minIntervalMs":250,"maxIntervalMs":2000,"backoffMultiplier":2,"changed":false}}`,
			expected: `1000`,
		},
		{
			name:     "next-interval-caps-at-max",
			op:       "team-watch-next-interval",
			inputs:   `{"current":1500,"options":{"minIntervalMs":250,"maxIntervalMs":2000,"backoffMultiplier":2,"changed":false}}`,
			expected: `2000`,
		},
		{
			name:     "next-interval-custom-multiplier",
			op:       "team-watch-next-interval",
			inputs:   `{"current":300,"options":{"minIntervalMs":250,"maxIntervalMs":1000,"backoffMultiplier":1.5,"changed":false}}`,
			expected: `450`,
		},
		{
			name: "watch-meta-from-dispatch-persisted-at-bucketed",
			op:   "team-watch-meta",
			inputs: `{
				"state":{"latestDispatch":{"persistedAt":"2026-04-01T10:00:00.000Z"},"session":{"updatedAt":"2026-04-01T09:50:00.000Z"}},
				"options":{"renderIntervalMs":250,"dataRefreshMs":1000,"renderIntervalLabel":"auto(250-2000ms)","fast":true,"ageBucketMs":5000},
				"now":"2026-04-01T10:00:17.500Z"
			}`,
			expected: `{"renderIntervalMs":250,"dataRefreshMs":1000,"renderIntervalLabel":"auto(250-2000ms)","dataRefreshLabel":"1000ms","fast":true,"dataAgeMs":15000}`,
		},
		{
			name: "watch-meta-falls-back-to-session-updated-at",
			op:   "team-watch-meta",
			inputs: `{
				"state":{"session":{"updatedAt":"2026-04-01T10:00:00.000Z"},"generatedAt":"2026-04-01T09:00:00.000Z"},
				"options":{"nowMs":1775037625000,"ageBucketMs":10000},
				"now":"2026-04-01T10:00:00.000Z"
			}`,
			expected: `{"renderIntervalMs":1000,"dataRefreshMs":1000,"renderIntervalLabel":"1000ms","dataRefreshLabel":"1000ms","fast":false,"dataAgeMs":20000}`,
		},
		{
			name: "watch-meta-missing-timestamps-yields-null-age",
			op:   "team-watch-meta",
			inputs: `{
				"state":{},
				"options":{"renderIntervalMs":500,"dataRefreshMs":2000,"dataRefreshLabel":"2s"},
				"now":"2026-04-01T10:00:00.000Z"
			}`,
			expected: `{"renderIntervalMs":500,"dataRefreshMs":2000,"renderIntervalLabel":"500ms","dataRefreshLabel":"2s","fast":false,"dataAgeMs":null}`,
		},
		{
			name: "stall-tracks-threshold-sorting-reset-and-completion",
			op:   "team-watch-stall",
			inputs: `{
				"thresholdMs":500,
				"observations":[
					{
						"nowMs":1000,
						"state":{"latestDispatch":{"ok":true,"mode":"live","jobProgress":{"total":4,"done":1,"running":2,"blocked":1,"queued":0},"toolProgress":[
							{"tool":"codex","total":1,"done":0,"running":1,"blocked":0,"queued":0},
							{"tool":"claude","total":2,"done":1,"running":0,"blocked":1,"queued":0},
							{"tool":"gemini","total":1,"done":0,"running":1,"blocked":0,"queued":0}
						]}}
					},
					{
						"nowMs":1500,
						"state":{"latestDispatch":{"ok":true,"mode":"live","jobProgress":{"total":4,"done":1,"running":2,"blocked":1,"queued":0},"toolProgress":[
							{"tool":"codex","total":1,"done":0,"running":1,"blocked":0,"queued":0},
							{"tool":"claude","total":2,"done":1,"running":0,"blocked":1,"queued":0},
							{"tool":"gemini","total":1,"done":0,"running":1,"blocked":0,"queued":0}
						]}}
					},
					{
						"nowMs":2200,
						"state":{"latestDispatch":{"ok":true,"mode":"live","jobProgress":{"total":4,"done":1,"running":2,"blocked":1,"queued":0},"toolProgress":[
							{"tool":"codex","total":1,"done":0,"running":1,"blocked":0,"queued":0},
							{"tool":"claude","total":2,"done":1,"running":0,"blocked":1,"queued":0},
							{"tool":"gemini","total":1,"done":0,"running":1,"blocked":0,"queued":0}
						]}}
					},
					{
						"nowMs":3000,
						"state":{"latestDispatch":{"ok":true,"mode":"live","jobProgress":{"total":4,"done":2,"running":2,"blocked":0,"queued":0},"toolProgress":[
							{"tool":"codex","total":1,"done":0,"running":1,"blocked":0,"queued":0},
							{"tool":"claude","total":2,"done":2,"running":0,"blocked":0,"queued":0},
							{"tool":"gemini","total":1,"done":0,"running":1,"blocked":0,"queued":0}
						]}}
					},
					{
						"nowMs":5000,
						"state":{"latestDispatch":{"ok":true,"mode":"live","jobProgress":{"total":4,"done":4,"running":0,"blocked":0,"queued":0}}}
					}
				]
			}`,
			expected: `{"thresholdMs":1000,"signals":[null,null,{"stalled":true,"stalledForMs":1200,"stalledThresholdMs":1000,"stalledJobCounts":{"total":4,"done":1,"running":2,"blocked":1,"queued":0},"stalledToolSummary":"claude:1/2(r=0 b=1 q=0) | codex:0/1(r=1 b=0 q=0) | +1"},null,null]}`,
		},
		{
			name:     "stall-default-threshold-clamped-upper-bound",
			op:       "team-watch-stall",
			inputs:   `{"thresholdMs":999999,"observations":[]}`,
			expected: `{"thresholdMs":600000,"signals":[]}`,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			request, err := j.Stringify(j.Obj(
				j.Field("schemaVersion", j.Num(1)),
				j.Field("op", j.Str(tc.op)),
				j.Field("inputs", mustJSON(t, tc.inputs)),
			), 0)
			if err != nil {
				t.Fatal(err)
			}
			var output bytes.Buffer
			if err := cli.SDK(context.Background(), bytes.NewReader(request), &output, team.Application{}); err != nil {
				t.Fatal(err)
			}
			actual, err := j.Parse(output.Bytes())
			if err != nil {
				t.Fatal(err)
			}
			native, _ := j.Stringify(actual, 0)
			source, _ := j.Stringify(mustJSON(t, tc.expected), 0)
			if !bytes.Equal(native, source) {
				t.Fatalf("original watch projection changed\nnative=%s\nsource=%s", native, source)
			}
		})
	}
}

func TestNativeWatchLoopOriginalANSIErrorAndAdaptiveTiming(t *testing.T) {
	loops := []struct {
		name             string
		tty              bool
		ci               string
		intervalMs       float64
		adaptiveInterval string
		values           []string
		failAt           int
		exitCode         int
		stdout           string
		stderr           string
		delays           string
	}{
		{
			name:       "non-tty-without-ci-rejected",
			tty:        false,
			ci:         "",
			intervalMs: 500,
			values:     []string{"frame-1"},
			failAt:     -1,
			exitCode:   1,
			stdout:     "",
			stderr:     "Watch mode requires a TTY (or CI=1).\n",
		},
		{
			name:       "ci-fixed-cadence-skips-duplicate-frames",
			tty:        false,
			ci:         "1",
			intervalMs: 500,
			values:     []string{"frame-1", "frame-1", "frame-2"},
			failAt:     -1,
			exitCode:   0,
			stdout:     "\x1b[?25l\x1b[2J\x1b[Hframe-1\x1b[K\n\x1b[J\x1b[Hframe-2\x1b[K\n\x1b[J\x1b[?25h\x1b[2J\x1b[H",
			stderr:     "",
		},
		{
			name:             "tty-adaptive-backoff-and-reset",
			tty:              true,
			intervalMs:       250,
			adaptiveInterval: `{"minIntervalMs":250,"maxIntervalMs":1000,"backoffMultiplier":2}`,
			values:           []string{"frame-1", "frame-1", "frame-1", "frame-1", "frame-2"},
			failAt:           -1,
			exitCode:         0,
			stdout:           "\x1b[?25l\x1b[2J\x1b[Hframe-1\x1b[K\n\x1b[J\x1b[Hframe-2\x1b[K\n\x1b[J\x1b[?25h\x1b[2J\x1b[H",
			stderr:           "",
			delays:           `[250,500,1000,1000,250]`,
		},
		{
			name:       "render-error-restores-cursor-and-reports-stderr",
			tty:        true,
			intervalMs: 300,
			values:     []string{"frame-1", "frame-2"},
			failAt:     1,
			exitCode:   1,
			stdout:     "\x1b[?25l\x1b[2J\x1b[Hframe-1\x1b[K\n\x1b[J\x1b[?25h\x1b[2J\x1b[H",
			stderr:     "Watch render failed: original render failure\n",
		},
	}

	for _, tc := range loops {
		t.Run(tc.name, func(t *testing.T) {
			var output, stderr bytes.Buffer
			calls := 0
			delays := j.Arr()
			loop := status.NativeLoop{
				Output: &output,
				Error:  &stderr,
				TTY:    func() bool { return tc.tty },
				Env:    map[string]string{"CI": tc.ci},
				Wait: func(_ context.Context, delay time.Duration) error {
					delays.Items = append(delays.Items, j.Num(float64(delay/time.Millisecond)))
					if calls >= len(tc.values) {
						return status.ErrStopped
					}
					return nil
				},
			}
			render := func(context.Context) (string, error) {
				index := calls
				calls++
				if tc.failAt >= 0 && tc.failAt == index {
					return "", errors.New("original render failure")
				}
				return tc.values[min(index, len(tc.values)-1)], nil
			}
			adaptive := j.Value{Kind: j.Null}
			if tc.adaptiveInterval != "" {
				adaptive = mustJSON(t, tc.adaptiveInterval)
			}
			code, err := loop.Watch(context.Background(), render, j.Obj(
				j.Field("intervalMs", j.Num(tc.intervalMs)),
				j.Field("adaptiveInterval", adaptive),
			))
			if err != nil || code != tc.exitCode || output.String() != tc.stdout || stderr.String() != tc.stderr {
				t.Fatalf("native loop source exit/ANSI/error mismatch code=%d err=%v\nnative=%q stderr=%q\nsource=%q stderr=%q", code, err, output.String(), stderr.String(), tc.stdout, tc.stderr)
			}
			if !adaptive.Nullish() {
				got, _ := j.Stringify(delays, 0)
				want, _ := j.Stringify(mustJSON(t, tc.delays), 0)
				if !bytes.Equal(got, want) {
					t.Fatalf("source adaptive wake timing native=%s source=%s", got, want)
				}
			} else {
				for _, delay := range delays.Items {
					if delay.Num != tc.intervalMs {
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
