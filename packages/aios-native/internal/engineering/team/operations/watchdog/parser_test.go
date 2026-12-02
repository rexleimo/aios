package watchdog_test

import (
	"context"
	"testing"

	cli "github.com/rexleimo/aios/packages/aios-native/cmd/aios-native/cli/engineering/team"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/team/bindings/orchestration/learning/views"
	p "github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow/plan"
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
		expected p.Value
	}{
		{
			name: "defaults",
			args: nil,
			expected: p.Obj(
				p.Field("provider", p.Str("codex")),
				p.Field("sessionId", p.Str("")),
				p.Field("resumeSessionId", p.Str("")),
				p.Field("workers", p.Num(2)),
				p.Field("json", p.Bool(false)),
			),
		},
		{
			name: "positional-and-json",
			args: []string{"sess-pos", "--json"},
			expected: p.Obj(
				p.Field("provider", p.Str("codex")),
				p.Field("sessionId", p.Str("sess-pos")),
				p.Field("resumeSessionId", p.Str("")),
				p.Field("workers", p.Num(2)),
				p.Field("json", p.Bool(true)),
			),
		},
		{
			name: "explicit-provider-workers-resume",
			args: []string{"--provider=CLAUDE", "--workers", "4", "--resume", "sess-res"},
			expected: p.Obj(
				p.Field("provider", p.Str("claude")),
				p.Field("sessionId", p.Str("sess-res")),
				p.Field("resumeSessionId", p.Str("sess-res")),
				p.Field("workers", p.Num(4)),
				p.Field("json", p.Bool(false)),
			),
		},
		{
			name: "session-wins-over-resume",
			args: []string{"--session", "sess-primary", "--resume", "sess-fallback"},
			expected: p.Obj(
				p.Field("provider", p.Str("codex")),
				p.Field("sessionId", p.Str("sess-primary")),
				p.Field("resumeSessionId", p.Str("sess-fallback")),
				p.Field("workers", p.Num(2)),
				p.Field("json", p.Bool(false)),
			),
		},
		{
			name: "help-flag",
			args: []string{"--help"},
			help: true,
			expected: p.Obj(
				p.Field("provider", p.Str("codex")),
				p.Field("sessionId", p.Str("")),
				p.Field("resumeSessionId", p.Str("")),
				p.Field("workers", p.Num(2)),
				p.Field("json", p.Bool(false)),
			),
		},
		{
			name: "dangling-value-triggers-help",
			args: []string{"--session"},
			help: true,
			expected: p.Obj(
				p.Field("provider", p.Str("codex")),
				p.Field("sessionId", p.Str("")),
				p.Field("resumeSessionId", p.Str("")),
				p.Field("workers", p.Num(2)),
				p.Field("json", p.Bool(false)),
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
			projected := p.Obj()
			for _, field := range fields {
				projected.Set(field, actual.Get(field))
			}
			equalJSON(t, projected, tc.expected)
		})
	}
}
