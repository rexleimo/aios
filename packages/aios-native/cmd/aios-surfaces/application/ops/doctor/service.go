// Package doctor composes diagnostics; readiness remains owned by Workflow/Rex.
package doctor

import (
	"context"
	"fmt"
	"io"
	"strings"
)

type Options struct {
	CodexDelivery                                            *Check
	Profile, Client                                          string
	Strict, Fix, DryRun, NativeOnly, Verbose, GlobalSecurity bool
	Disabled                                                 []string
}
type Check struct {
	ID     string `json:"id"`
	Status string `json:"status"`
	Note   string `json:"note"`
	Fix    string `json:"fix"`
}
type Result struct {
	Checks         []Check `json:"checks"`
	EffectiveWarns int     `json:"effectiveWarns"`
	ExitCode       int     `json:"exitCode"`
}
type Readiness struct {
	Runtime, Ready   bool
	Version, FixHint string
	Errors, Warnings int
}
type Reconciliation struct {
	Status             string
	Removed, Conflicts int
}
type Workflow interface {
	Readiness(context.Context, bool) (Readiness, error)
	Reconcile(context.Context, bool) (Reconciliation, error)
}
type Gates interface {
	Inspect(context.Context, string, Options) (Check, int, error)
}
type Service struct {
	Workflow Workflow
	Gates    Gates
	Output   io.Writer
}

var gates = []struct {
	id      string
	minimal bool
}{
	{"token-discipline", true}, {"shell", true}, {"skills", true}, {"native", true}, {"pi-bridge", false}, {"zcode-agents", false},
	{"security", false}, {"bootstrap", true}, {"browser", false}, {"codemap", false}, {"mcp-build", false}, {"projection-drift", true},
}

func CountEffectiveWarnLines(text string) int {
	count := 0
	for _, line := range strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n") {
		if !strings.HasPrefix(line, "[warn] ") {
			continue
		}
		ignored := false
		for _, client := range []string{"codex", "claude", "gemini", "opencode"} {
			if line == "[warn] "+client+" not found in PATH" {
				ignored = true
			}
		}
		if !ignored {
			count++
		}
	}
	return count
}
func (s Service) Run(ctx context.Context, o Options) (Result, error) {
	result := Result{Checks: []Check{}}
	if o.Profile == "" {
		o.Profile = "standard"
	}
	if o.Client == "" {
		o.Client = "all"
	}
	if o.Profile != "minimal" && o.Profile != "standard" && o.Profile != "strict" {
		return result, fmt.Errorf("--profile must be one of: minimal, standard, strict")
	}
	log := func(format string, args ...any) {
		if s.Output != nil {
			fmt.Fprintf(s.Output, format+"\n", args...)
		}
	}
	log("AIOS Verify\n-----------")
	log("Strict: %t\nClient: %s\nProfile: %s\nFix: %t\nDryRun: %t", o.Strict, o.Client, o.Profile, o.Fix, o.DryRun)
	if o.NativeOnly {
		if s.Gates == nil {
			return result, fmt.Errorf("native-only diagnostic owner unavailable")
		}
		check, warnings, err := s.Gates.Inspect(ctx, "doctor:native", o)
		if err != nil {
			return result, err
		}
		check.ID = "doctor:native"
		result.Checks = append(result.Checks, check)
		result.EffectiveWarns = warnings
		if check.Status == "error" || warnings > 0 {
			result.ExitCode = 1
		}
		log("[check] doctor:native\n  status: %s\n  note: %s", check.Status, check.Note)
		log("[summary] effective_warn=%d", warnings)
		return result, nil
	}
	if s.Workflow == nil {
		return result, fmt.Errorf("canonical Workflow readiness owner unavailable")
	}
	// Dry-run never invokes readiness repair. Reconciliation remains canonical.
	rex, err := s.Workflow.Readiness(ctx, o.Fix && !o.DryRun)
	if err != nil {
		return result, err
	}
	check := Check{ID: "doctor:rex-harness", Status: "skip", Note: "root is not an AIOS runtime checkout or release install"}
	if rex.Runtime {
		check.Status = "ok"
		check.Note = fmt.Sprintf("ready=%t; version=%s", rex.Ready, rex.Version)
		check.Fix = rex.FixHint
		result.EffectiveWarns += rex.Errors + rex.Warnings
		if !rex.Ready {
			check.Status = "error"
			log("[error] rex-harness is required for AIOS intelligent planning: %s", rex.FixHint)
		}
		if rex.Ready {
			reconciliation, e := s.Workflow.Reconcile(ctx, o.DryRun || !o.Fix)
			surface := Check{ID: "doctor:rex-workflow-surface", Status: "ok"}
			if e != nil {
				surface.Status = "error"
				surface.Note = e.Error()
				result.EffectiveWarns++
			} else {
				surface.Note = fmt.Sprintf("status=%s; removed=%d; conflicts=%d", reconciliation.Status, reconciliation.Removed, reconciliation.Conflicts)
				if reconciliation.Status == "inspection-failed" {
					surface.Status = "error"
					result.EffectiveWarns++
				} else if reconciliation.Conflicts > 0 {
					surface.Status = "warn"
					result.EffectiveWarns++
				}
			}
			result.Checks = append(result.Checks, check, surface)
		} else {
			result.Checks = append(result.Checks, check)
		}
	} else {
		result.Checks = append(result.Checks, check)
	}
	for _, gate := range gates {
		id := "doctor:" + gate.id
		disabled := o.Profile == "minimal" && !gate.minimal || o.NativeOnly && gate.id != "native"
		for _, value := range o.Disabled {
			if strings.TrimSpace(value) == id {
				disabled = true
			}
		}
		if disabled {
			result.Checks = append(result.Checks, Check{ID: id, Status: "skip", Note: "disabled for profile=" + o.Profile})
			continue
		}
		if err = ctx.Err(); err != nil {
			return result, err
		}
		current := Check{ID: id, Status: "error", Note: "native diagnostic owner unavailable", Fix: "Install an accepted native implementation of this gate."}
		warnings := 1
		if s.Gates != nil {
			current, warnings, err = s.Gates.Inspect(ctx, id, o)
			if err != nil {
				return result, err
			}
			current.ID = id
		}
		result.Checks = append(result.Checks, current)
		result.EffectiveWarns += warnings
	}
	if check := o.CodexDelivery; check != nil && (o.Client == "all" || o.Client == "codex") {
		enabled := true
		for _, id := range o.Disabled {
			if strings.TrimSpace(id) == check.ID {
				enabled = false
			}
		}
		if enabled {
			result.Checks = append(result.Checks, *check)
			if check.Status != "ok" {
				result.EffectiveWarns++
			}
			log("[codex] %s", check.Fix)
		}
	}
	for _, item := range result.Checks {
		log("[check] %s\n  status: %s\n  note: %s", item.ID, item.Status, item.Note)
	}
	log("[summary] effective_warn=%d", result.EffectiveWarns)
	if o.Strict && result.EffectiveWarns > 0 {
		result.ExitCode = 1
		log("[fail] strict mode: warnings found")
	} else {
		log("[ok] verify-aios complete")
	}
	return result, nil
}
