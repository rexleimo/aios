// Package preflight exposes neutral callable diagnostic producers. Team parses
// its own action grammar and adapts its DTOs; this package never executes an
// action string or owns Team scheduling, ContextDB delivery or entropy policy.
package preflight

import (
	"bytes"
	"context"
	"fmt"
	"strings"

	"github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/application/ops/doctor"
)

type Identity struct {
	Type     string  `json:"type"`
	SourceID *string `json:"sourceId"`
	Command  string  `json:"action"`
}
type ActionResult struct {
	Identity
	Status   string `json:"status"`
	Runner   string `json:"runner"`
	Summary  string `json:"summary"`
	ExitCode *int   `json:"exitCode"`
}
type Request struct {
	Identity      Identity
	Family        string
	Root, Session string
	Doctor        doctor.Options
	Quality       QualityOptions
	Release       ReleaseOptions
}
type Service struct {
	Doctor  doctor.Service
	Quality QualityService
	Release ReleaseService
}

func lastLine(text, fallback string) string {
	text = strings.TrimSuffix(strings.ReplaceAll(text, "\r\n", "\n"), "\n")
	if text == "" {
		return fallback
	}
	lines := strings.Split(text, "\n")
	if lines[len(lines)-1] == "" {
		return fallback
	}
	return lines[len(lines)-1]
}
func (s Service) Execute(ctx context.Context, request Request) (ActionResult, error) {
	identity := request.Identity
	if identity.SourceID != nil {
		copy := *identity.SourceID
		identity.SourceID = &copy
	}
	out := ActionResult{Identity: identity, Status: "skipped", Runner: "unsupported", Summary: "unsupported orchestrate action"}
	if identity.Type != "command" {
		out.Summary = "artifact-only action is not executable in preflight"
		return out, nil
	}
	if err := ctx.Err(); err != nil {
		return out, err
	}
	complete := func(code int, runner, summary string) {
		out.Status = "failed"
		if code == 0 {
			out.Status = "passed"
		}
		out.Runner, out.Summary, out.ExitCode = runner, summary, &code
	}
	switch request.Family {
	case "doctor":
		var log bytes.Buffer
		owner := s.Doctor
		owner.Output = &log
		result, err := owner.Run(ctx, request.Doctor)
		if err != nil {
			return out, err
		}
		complete(result.ExitCode, "doctor", lastLine(log.String(), "doctor completed"))
	case "quality-gate":
		options := request.Quality
		if options.Session == "" {
			options.Session = request.Session
		}
		owner := s.Quality
		owner.Root = request.Root
		result, err := owner.Run(ctx, options)
		if err != nil {
			return out, err
		}
		complete(result.ExitCode, "quality-gate", result.Summary)
	case "release-status":
		options := request.Release
		options.Strict = true
		result, err := s.Release.Run(ctx, request.Root, options)
		if err != nil {
			return out, err
		}
		if result.Missing {
			complete(0, "release-status", "release state unavailable (guard bypassed)")
			break
		}
		summary := fmt.Sprintf("release-status healthy samples=%d", result.Health.Samples)
		if result.ExitCode != 0 {
			summary = strings.Join(result.Health.Reasons, ", ")
			if summary == "" {
				summary = "release-status strict gate failed"
			}
		}
		complete(result.ExitCode, "release-status", summary)
	default:
		out.Summary = "unsupported command: " + request.Family
	}
	return out, nil
}
