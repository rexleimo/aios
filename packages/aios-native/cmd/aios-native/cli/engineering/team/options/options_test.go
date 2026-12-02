package options_test

import (
	"strings"
	"testing"

	"github.com/rexleimo/aios/packages/aios-native/cmd/aios-native/cli/engineering/team/options"
)

func TestParseRejectsUnknownFlagsAndBooleanValues(t *testing.T) {
	cases := []struct {
		name    string
		command string
		args    []string
		wantSub string
	}{
		{"team unknown long flag", "team", []string{"--not-a-real-flag"}, "unknown option"},
		{"team unknown short flag", "team", []string{"-z"}, "unknown option"},
		{"orchestrate unknown flag", "orchestrate", []string{"--bogus-option"}, "unknown option"},
		{"work unknown flag", "work", []string{"--bogus=1"}, "unknown option"},
		{"team boolean with value", "team", []string{"--dry-run=true"}, "does not take a value"},
		{"orchestrate json with value", "orchestrate", []string{"--json=false"}, "does not take a value"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, _, err := options.Parse(tc.command, tc.args)
			if err == nil {
				t.Fatalf("expected error for %s %v, got nil", tc.command, tc.args)
			}
			if !strings.Contains(err.Error(), tc.wantSub) {
				t.Fatalf("expected error %q to contain %q", err.Error(), tc.wantSub)
			}
		})
	}
}

func TestParseValidTeamAndOrchestrateOptions(t *testing.T) {
	teamOpts, help, err := options.Parse("team", []string{"2:codex", "--task", "verify build", "--dry-run", "--json"})
	if err != nil || help {
		t.Fatalf("team parse failed: help=%v err=%v", help, err)
	}
	if teamOpts.Concurrency != 2 || teamOpts.Client != "codex-cli" || teamOpts.Task != "verify build" || teamOpts.Format != "json" {
		t.Fatalf("unexpected team opts: %+v", teamOpts)
	}

	orchOpts, help, err := options.Parse("orchestrate", []string{"feature", "--task", "ship", "--dry-run"})
	if err != nil || help {
		t.Fatalf("orchestrate parse failed: help=%v err=%v", help, err)
	}
	if orchOpts.Blueprint != "feature" || orchOpts.Task != "ship" || orchOpts.Mode != "dry-run" {
		t.Fatalf("unexpected orchestrate opts: %+v", orchOpts)
	}
}

func TestSubcommandParsersRejectUnknownFlags(t *testing.T) {
	if _, _, err := options.ParseHistory([]string{"--bogus"}); err == nil || !strings.Contains(err.Error(), "unknown option") {
		t.Fatalf("ParseHistory should reject --bogus, got %v", err)
	}
	if _, _, err := options.ParseCandidates([]string{"list", "--bogus"}); err == nil || !strings.Contains(err.Error(), "unknown option") {
		t.Fatalf("ParseCandidates should reject --bogus, got %v", err)
	}
	if _, _, err := options.ParseStatus([]string{"--bogus"}); err == nil || !strings.Contains(err.Error(), "unknown option") {
		t.Fatalf("ParseStatus should reject --bogus, got %v", err)
	}
	if _, _, err := options.ParseWatchdog([]string{"--bogus"}); err == nil || !strings.Contains(err.Error(), "unknown option") {
		t.Fatalf("ParseWatchdog should reject --bogus, got %v", err)
	}
}
