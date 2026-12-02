package watchdog_test

import (
	"context"
	"testing"

	cli "github.com/rexleimo/aios/packages/aios-native/cmd/aios-native/cli/engineering/team"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/team/bindings/orchestration/learning/views"
	j "github.com/rexleimo/aios/packages/aios-native/internal/interception/jsonvalue"
)

type providerRegistry struct{ choices []string }

func (r providerRegistry) Provider(_ context.Context, name string) (views.ProviderInfo, error) {
	for _, choice := range r.choices {
		if choice == name {
			return views.ProviderInfo{Agent: name, TeamSupported: true, Choices: r.choices}, nil
		}
	}
	return views.ProviderInfo{Choices: r.choices}, nil
}
func (r providerRegistry) FromRuntime(_ context.Context, name string) (string, bool, error) {
	return name, true, nil
}

func TestWatchdogOriginalCLIParserAndCanonicalRegistryErrors(t *testing.T) {
	registry := providerRegistry{choices: []string{"codex", "claude", "gemini"}}
	fields := []string{"provider", "sessionId", "resumeSessionId", "workers", "json"}
	cases := []struct {
		name     string
		args     []string
		help     bool
		errText  string
		expected j.Value
	}{
		{
			name: "defaults",
			args: nil,
			expected: j.Obj(
				j.Field("provider", j.Str("codex")),
				j.Field("sessionId", j.Str("")),
				j.Field("resumeSessionId", j.Str("")),
				j.Field("workers", j.Num(2)),
				j.Field("json", j.Bool(false)),
			),
		},
		{
			name: "positional-and-json",
			args: []string{"sess-pos", "--json"},
			expected: j.Obj(
				j.Field("provider", j.Str("codex")),
				j.Field("sessionId", j.Str("sess-pos")),
				j.Field("resumeSessionId", j.Str("")),
				j.Field("workers", j.Num(2)),
				j.Field("json", j.Bool(true)),
			),
		},
		{
			name: "explicit-provider-workers-resume",
			args: []string{"--provider=CLAUDE", "--workers", "4", "--resume", "sess-res"},
			expected: j.Obj(
				j.Field("provider", j.Str("claude")),
				j.Field("sessionId", j.Str("sess-res")),
				j.Field("resumeSessionId", j.Str("sess-res")),
				j.Field("workers", j.Num(4)),
				j.Field("json", j.Bool(false)),
			),
		},
		{
			name: "session-wins-over-resume",
			args: []string{"--session", "sess-primary", "--resume", "sess-fallback"},
			expected: j.Obj(
				j.Field("provider", j.Str("codex")),
				j.Field("sessionId", j.Str("sess-primary")),
				j.Field("resumeSessionId", j.Str("sess-fallback")),
				j.Field("workers", j.Num(2)),
				j.Field("json", j.Bool(false)),
			),
		},
		{
			name: "help-flag",
			args: []string{"--help"},
			help: true,
			expected: j.Obj(
				j.Field("provider", j.Str("codex")),
				j.Field("sessionId", j.Str("")),
				j.Field("resumeSessionId", j.Str("")),
				j.Field("workers", j.Num(2)),
				j.Field("json", j.Bool(false)),
			),
		},
		{
			name: "dangling-value-triggers-help",
			args: []string{"--session"},
			help: true,
			expected: j.Obj(
				j.Field("provider", j.Str("codex")),
				j.Field("sessionId", j.Str("")),
				j.Field("resumeSessionId", j.Str("")),
				j.Field("workers", j.Num(2)),
				j.Field("json", j.Bool(false)),
			),
		},
		{
			name:    "invalid-workers-zero",
			args:    []string{"--workers", "0"},
			errText: "--workers must be a positive integer",
		},
		{
			name:    "invalid-workers-nan",
			args:    []string{"--workers=nope"},
			errText: "--workers must be a positive integer",
		},
		{
			name:    "unknown-provider-rejected-by-registry",
			args:    []string{"--provider", "unknown"},
			errText: "--provider must be one of: codex, claude, gemini",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			actual, help, err := cli.ParseWatchdog(tc.args)
			if err == nil && actual.Get("providerExplicit").Bool {
				err = (&views.Operations{Registry: registry}).ValidateProvider(context.Background(), actual.Get("provider").Text)
			}
			if tc.errText != "" {
				if err == nil || err.Error() != tc.errText {
					t.Fatalf("parser error=%v want=%q", err, tc.errText)
				}
				return
			}
			if err != nil || help != tc.help {
				t.Fatalf("err=%v help=%v wantHelp=%v", err, help, tc.help)
			}
			projected := j.Obj()
			for _, field := range fields {
				projected.Set(field, actual.Get(field))
			}
			equalJSON(t, projected, tc.expected)
		})
	}
}
