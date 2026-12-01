package preflight

import (
	"context"
	"fmt"
	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
	"strings"
	"time"
)

type QualityOptions struct {
	Mode, Profile, Session string
	GlobalSecurity         bool
	Disabled               []string
}
type QualityCheck struct{ Label, Status, Detail string }
type CheckObservation struct {
	ExitCode               int
	Status, Stdout, Stderr string
}
type QualityChecks interface {
	Check(context.Context, string, string, QualityOptions) (CheckObservation, error)
}
type EvidenceResult struct {
	Persisted        bool   `json:"persisted"`
	Mode             string `json:"mode"`
	ArtifactPath     string `json:"artifactPath"`
	EventKind        string `json:"eventKind,omitempty"`
	EventID          string `json:"eventId,omitempty"`
	CheckpointID     string `json:"checkpointId,omitempty"`
	CheckpointStatus string `json:"checkpointStatus,omitempty"`
	Error            string `json:"error,omitempty"`
}
type QualityEvidence interface {
	PersistQuality(context.Context, string, string, QualityResult) (EvidenceResult, error)
}
type QualityService struct {
	Root        string
	Checks      QualityChecks
	Release     ReleaseService
	Evidence    QualityEvidence
	Environment []string
}
type QualityResult struct {
	OK                                      bool
	ExitCode                                int
	Mode, Profile, Summary, FailureCategory string
	Checks                                  []QualityCheck
	FailedChecks                            []string
	ElapsedMS                               int64
	VerificationEvidence                    *EvidenceResult
}

// Run owns order, enabled profiles and result projection. Check IDs are closed
// domain operations, never executable action strings. An absent native check is
// a failing observed gate; it cannot produce a ready/success report.
func (s QualityService) Run(ctx context.Context, o QualityOptions) (QualityResult, error) {
	started := time.Now()
	if o.Mode == "" {
		o.Mode = "full"
	}
	if o.Profile == "" {
		o.Profile = "standard"
	}
	if o.Mode != "quick" && o.Mode != "full" && o.Mode != "pre-pr" {
		return QualityResult{}, fmt.Errorf("--mode must be one of: quick, full, pre-pr")
	}
	if o.Profile != "minimal" && o.Profile != "standard" && o.Profile != "strict" {
		return QualityResult{}, fmt.Errorf("--profile must be one of: minimal, standard, strict")
	}
	out := QualityResult{Mode: o.Mode, Profile: o.Profile, Checks: []QualityCheck{}, FailedChecks: []string{}}
	for _, pair := range s.Environment {
		if strings.HasPrefix(pair, "AIOS_DISABLED_GATES=") {
			o.Disabled = append(append([]string{}, o.Disabled...), strings.Split(strings.TrimPrefix(pair, "AIOS_DISABLED_GATES="), ",")...)
		}
	}
	selected := []struct {
		label, id string
		minimal   bool
	}{{"Build", "build", true}, {"Types", "types", true}}
	if o.Mode != "quick" {
		selected = append(selected, struct {
			label, id string
			minimal   bool
		}{"Scripts", "scripts", false}, struct {
			label, id string
			minimal   bool
		}{"ContextDB", "contextdb", false}, struct {
			label, id string
			minimal   bool
		}{"Logs", "logs", false}, struct {
			label, id string
			minimal   bool
		}{"Architecture", "architecture", false})
	}
	if o.Mode == "pre-pr" {
		selected = append(selected, struct {
			label, id string
			minimal   bool
		}{"Security", "security", false})
	}
	selected = append(selected, struct {
		label, id string
		minimal   bool
	}{"Release", "release", false}, struct {
		label, id string
		minimal   bool
	}{"Git", "git", true})
	categories := []string{}
	for _, gate := range selected {
		if err := ctx.Err(); err != nil {
			return out, err
		}
		check := QualityCheck{Label: gate.label, Status: "SKIP", Detail: "disabled by profile/gates"}
		disabled := o.Profile == "minimal" && !gate.minimal
		for _, id := range o.Disabled {
			if strings.TrimSpace(id) == "quality:"+gate.id {
				disabled = true
			}
		}
		if !disabled {
			check.Status = "FAIL"
			if gate.id == "release" {
				thresholds, thresholdErr := qualityReleaseThresholds(s.Environment)
				if thresholdErr != nil {
					check.Detail = "invalid release threshold env: " + thresholdErr.Error()
					out.Checks = append(out.Checks, check)
					out.FailedChecks = append(out.FailedChecks, check.Label)
					categories = append(categories, "quality-release")
					continue
				}
				result, err := s.Release.Run(ctx, s.Root, thresholds)
				if err != nil {
					return out, err
				}
				if result.Missing {
					check.Status, check.Detail = "SKIP", "release state unavailable (state file not found)"
				} else if result.ExitCode == 0 {
					check.Status = "OK"
					check.Detail = fmt.Sprintf("status=%s samples=%d thresholds=min=%d,failure<=%s,fallback<=%s", result.Health.Status, result.Health.Samples, thresholds.MinSamples, text16.FiniteNumberString(*thresholds.MaxFailureRate), text16.FiniteNumberString(*thresholds.MaxFallbackRate))
				} else {
					check.Detail = strings.Join(result.Health.Reasons, ", ")
				}
			} else if s.Checks == nil {
				check.Detail = "canonical native quality check unavailable: " + gate.id
			} else {
				actual, err := s.Checks.Check(ctx, gate.id, s.Root, o)
				if err != nil {
					if ctx.Err() != nil {
						return out, ctx.Err()
					}
					check.Detail = err.Error()
				} else {
					if actual.ExitCode == 0 {
						check.Status = "OK"
					}
					if actual.Status != "" {
						check.Status = actual.Status
					}
					check.Detail = actual.Stderr
					if check.Detail == "" {
						check.Detail = actual.Stdout
					}
					if gate.id == "git" {
						count := nonempty(actual.Stdout)
						check.Detail = "clean working tree"
						if count > 0 {
							check.Detail = fmt.Sprintf("%d changed paths", count)
						}
					}
					if gate.id == "logs" {
						if actual.ExitCode == 1 {
							check.Status, check.Detail = "OK", "0 console.log hits"
						} else if actual.ExitCode == 0 {
							count := nonempty(actual.Stdout)
							check.Detail = fmt.Sprintf("%d console.log hits", count)
							if count > 0 {
								check.Status = "FAIL"
							}
						}
					}
				}
			}
		}
		out.Checks = append(out.Checks, check)
		if check.Status == "FAIL" {
			out.FailedChecks = append(out.FailedChecks, check.Label)
			categories = append(categories, "quality-"+gate.id)
		}
	}
	out.OK = len(out.FailedChecks) == 0
	out.Summary = "Ready for PR: YES"
	if !out.OK {
		out.ExitCode = 1
		out.Summary = "Ready for PR: NO"
	}
	if len(categories) == 1 {
		out.FailureCategory = categories[0]
	} else if len(categories) > 1 {
		out.FailureCategory = "quality-multi"
	}
	if o.Session != "" {
		if s.Evidence == nil {
			return out, fmt.Errorf("canonical quality verification evidence owner unavailable")
		}
		out.ElapsedMS = time.Since(started).Milliseconds()
		result, err := s.Evidence.PersistQuality(ctx, s.Root, o.Session, out)
		if err != nil {
			return out, err
		}
		out.VerificationEvidence = &result
	}
	return out, nil
}
func nonempty(text string) int {
	count := 0
	for _, line := range strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n") {
		if line != "" {
			count++
		}
	}
	return count
}
