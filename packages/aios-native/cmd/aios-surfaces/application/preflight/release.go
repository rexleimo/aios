package preflight

import (
	"context"
	"fmt"
	"math"
	"math/big"
	"os"
	"path/filepath"
	"strings"

	j "github.com/rexleimo/aios/packages/aios-native/internal/interception/jsonvalue"
)

type ReleaseOptions struct {
	StatePath                       string
	Recent, MinSamples              int
	MaxFailureRate, MaxFallbackRate *float64
	Strict                          bool
}
type ReleaseHealth struct {
	Status                    string
	Passed                    bool
	Reasons                   []string
	Samples                   int
	FailureRate, FallbackRate *float64
}
type ReleaseResult struct {
	OK, Missing      bool
	ExitCode         int
	Error, StatePath string
	Health           ReleaseHealth
}
type ReleaseService struct{}

// Run is the local release-health producer used by preflight. It reads the
// canonical state and its legacy fallback, never writes or advances RL state.
// Its intentionally narrow result omits unrelated CLI history/export surfaces.
func (ReleaseService) Run(ctx context.Context, root string, o ReleaseOptions) (ReleaseResult, error) {
	out := ReleaseResult{}
	if err := ctx.Err(); err != nil {
		return out, err
	}
	if o.Recent == 0 {
		o.Recent = 10
	}
	if o.MinSamples == 0 {
		o.MinSamples = 8
	}
	if o.Recent < 1 || o.MinSamples < 1 {
		return out, fmt.Errorf("recent and min-samples must be positive integers")
	}
	failureLimit, fallbackLimit := 0.2, 0.1
	if o.MaxFailureRate != nil {
		failureLimit = *o.MaxFailureRate
	}
	if o.MaxFallbackRate != nil {
		fallbackLimit = *o.MaxFallbackRate
	}
	if math.IsNaN(failureLimit) || math.IsNaN(fallbackLimit) || failureLimit < 0 || failureLimit > 1 || fallbackLimit < 0 || fallbackLimit > 1 {
		return out, fmt.Errorf("release rate thresholds must be numbers between 0 and 1")
	}
	state := o.StatePath
	if state == "" {
		state = filepath.Join(root, ".aios", "experiments", "rl-mixed-v1", "release", "orchestrator-policy-release.state.json")
		if _, err := os.Stat(state); os.IsNotExist(err) {
			legacy := filepath.Join(root, "experiments", "rl-mixed-v1", "release", "orchestrator-policy-release.state.json")
			if _, err = os.Stat(legacy); err == nil {
				state = legacy
			} else if !os.IsNotExist(err) {
				return out, err
			}
		} else if err != nil {
			return out, err
		}
	} else if !filepath.IsAbs(state) {
		state = filepath.Join(root, state)
	}
	if absolute, err := filepath.Abs(state); err == nil {
		state = absolute
	} else {
		return out, err
	}
	relative, err := filepath.Rel(root, state)
	if err != nil {
		return out, err
	}
	out.StatePath = filepath.ToSlash(relative)
	if _, err := os.Stat(state); err != nil {
		if os.IsNotExist(err) {
			out.Missing = true
			out.ExitCode = 1
			out.Error = "state file not found: " + out.StatePath
			return out, nil
		}
		return out, err
	}
	// The source readJsonObject catches read/parse errors after access; corrupt
	// existing state becomes its default empty recent window, not missing state.
	data, readErr := os.ReadFile(state)
	value, parseErr := j.Parse(data)
	if readErr != nil || parseErr != nil || value.Kind != j.Object {
		value = j.Obj()
	}
	entries := []j.Value{}
	for _, entry := range value.Get("recent").Items {
		if entry.Kind == j.Object {
			entries = append(entries, entry)
		}
	}
	if len(entries) > 24 {
		entries = entries[len(entries)-24:]
	}
	if len(entries) > o.Recent {
		entries = entries[len(entries)-o.Recent:]
	}
	success, failed, fallback := 0, 0, 0
	for _, entry := range entries {
		if entry.Get("success").Kind == j.Boolean && entry.Get("success").Bool {
			success++
		}
		if entry.Get("failed").Kind == j.Boolean && entry.Get("failed").Bool {
			failed++
		}
		if entry.Get("policy_fallback").Kind == j.Boolean && entry.Get("policy_fallback").Bool {
			fallback++
		}
	}
	health := ReleaseHealth{Status: "healthy", Reasons: []string{}, Samples: len(entries)}
	if outcomes := success + failed; outcomes > 0 {
		rate := float64(failed) / float64(outcomes)
		health.FailureRate = &rate
	}
	if len(entries) > 0 {
		rate := float64(fallback) / float64(len(entries))
		health.FallbackRate = &rate
	}
	if health.Samples < o.MinSamples {
		health.Reasons = append(health.Reasons, fmt.Sprintf("insufficient_samples(%d/%d)", health.Samples, o.MinSamples))
	}
	if health.FailureRate == nil {
		health.Reasons = append(health.Reasons, "failure_rate_unavailable")
	} else if *health.FailureRate > failureLimit {
		health.Reasons = append(health.Reasons, "failure_rate_exceeded("+fixed4(*health.FailureRate)+">"+fixed4(failureLimit)+")")
	}
	if health.FallbackRate == nil {
		health.Reasons = append(health.Reasons, "fallback_rate_unavailable")
	} else if *health.FallbackRate > fallbackLimit {
		health.Reasons = append(health.Reasons, "fallback_rate_exceeded("+fixed4(*health.FallbackRate)+">"+fixed4(fallbackLimit)+")")
	}
	health.Passed = len(health.Reasons) == 0
	if !health.Passed {
		health.Status = "warning"
		if health.FailureRate != nil && *health.FailureRate > failureLimit*1.5 || health.FallbackRate != nil && *health.FallbackRate > fallbackLimit*1.5 {
			health.Status = "critical"
		}
	}
	out.OK, out.Health = true, health
	if o.Strict && !health.Passed {
		out.ExitCode = 1
	}
	return out, ctx.Err()
}

// Number.toFixed chooses the larger integer on an exact halfway case; Go's
// default decimal formatting instead rounds ties to even.
func fixed4(value float64) string {
	ratio := new(big.Rat).SetFloat64(value)
	ratio.Mul(ratio, big.NewRat(10000, 1))
	quotient, remainder := new(big.Int), new(big.Int)
	quotient.QuoRem(ratio.Num(), ratio.Denom(), remainder)
	if new(big.Int).Lsh(remainder, 1).Cmp(ratio.Denom()) >= 0 {
		quotient.Add(quotient, big.NewInt(1))
	}
	digits := quotient.String()
	if len(digits) < 5 {
		digits = strings.Repeat("0", 5-len(digits)) + digits
	}
	return digits[:len(digits)-4] + "." + digits[len(digits)-4:]
}
