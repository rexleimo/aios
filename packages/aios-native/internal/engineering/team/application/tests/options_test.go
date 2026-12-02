package team_test

import (
	"testing"

	team "github.com/rexleimo/aios/packages/aios-native/internal/engineering/team"
	p "github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow/plan"
)

func TestWorkOptionsNormalizationAndValidation(t *testing.T) {
	t.Run("defaults and whitespace trimming", func(t *testing.T) {
		in := p.Obj(
			p.Field("taskTitle", p.Str("  ship feature  ")),
			p.Field("contextSummary", p.Str("  brief context  ")),
			p.Field("planPath", p.Str(" plan.json ")),
		)
		got, err := team.NormalizeWorkValue(in, p.Obj())
		if err != nil {
			t.Fatalf("NormalizeWorkValue: %v", err)
		}
		if got.Get("taskTitle").Text != "ship feature" ||
			got.Get("contextSummary").Text != "brief context" ||
			got.Get("planPath").Text != "plan.json" ||
			got.Get("clientId").Text != "codex-cli" ||
			got.Get("concurrency").Num != 3 ||
			got.Get("limit").Num != 10 ||
			got.Get("executionMode").Text != "live" ||
			got.Get("dispatchMode").Text != "local" ||
			got.Get("blueprint").Text != "feature" ||
			got.Get("preflightMode").Text != "none" ||
			got.Get("format").Text != "text" {
			raw, _ := p.Stringify(got, 0)
			t.Fatalf("unexpected defaults: %s", raw)
		}
	})

	t.Run("flags, env fallback, session preflight, and bounds", func(t *testing.T) {
		in := p.Obj(
			p.Field("resumeSessionId", p.Str("  sess-42  ")),
			p.Field("sessionId", p.Str("  sess-42  ")),
			p.Field("blueprint", p.Str("  BUGFIX ")),
			p.Field("json", p.Bool(true)),
			p.Field("serial", p.Bool(true)),
			p.Field("dryRun", p.Bool(true)),
			p.Field("concurrency", p.Num(8)),
			p.Field("limit", p.Str("25")),
			p.Field("retryBlocked", p.Bool(true)),
			p.Field("force", p.Bool(true)),
		)
		env := p.Obj(p.Field("AIOS_SUBAGENT_CLIENT", p.Str("claude-code")))
		got, err := team.NormalizeWorkValue(in, env)
		if err != nil {
			t.Fatalf("NormalizeWorkValue: %v", err)
		}
		if got.Get("resumeSessionId").Text != "sess-42" ||
			got.Get("clientId").Text != "claude-code" ||
			got.Get("blueprint").Text != "bugfix" ||
			got.Get("format").Text != "json" ||
			got.Get("concurrency").Num != 1 ||
			got.Get("executionMode").Text != "dry-run" ||
			got.Get("preflightMode").Text != "auto" ||
			got.Get("limit").Num != 25 ||
			!got.Get("retryBlocked").Bool ||
			!got.Get("force").Bool {
			raw, _ := p.Stringify(got, 0)
			t.Fatalf("unexpected normalized options: %s", raw)
		}
	})

	t.Run("invalid numeric inputs fall back to defaults", func(t *testing.T) {
		for _, bad := range []p.Value{p.Null(), p.Num(0), p.Num(-3), p.Str("abc"), p.Bool(false)} {
			in := p.Obj(
				p.Field("taskTitle", p.Str("task")),
				p.Field("concurrency", bad),
				p.Field("limit", bad),
			)
			got, err := team.NormalizeWorkValue(in, p.Obj())
			if err != nil {
				t.Fatalf("unexpected error for %v: %v", bad, err)
			}
			if got.Get("concurrency").Num != 3 || got.Get("limit").Num != 10 {
				t.Fatalf("bad=%v gave concurrency=%v limit=%v", bad, got.Get("concurrency").Num, got.Get("limit").Num)
			}
		}
	})

	t.Run("validation errors", func(t *testing.T) {
		cases := []struct {
			in   p.Value
			want string
		}{
			{p.Obj(), "work requires --task <title> (or --resume <session-id>)"},
			{p.Obj(p.Field("taskTitle", p.Str("x")), p.Field("blueprint", p.Str("unknown"))), "orchestrate blueprint must be one of: feature, bugfix, refactor, security"},
			{p.Obj(p.Field("taskTitle", p.Str("x")), p.Field("format", p.Str("yaml"))), "--format must be one of: text, json"},
		}
		for _, tc := range cases {
			_, err := team.NormalizeWorkValue(tc.in, p.Obj())
			if err == nil || err.Error() != tc.want {
				t.Fatalf("got err=%v, want %q", err, tc.want)
			}
		}
	})
}
