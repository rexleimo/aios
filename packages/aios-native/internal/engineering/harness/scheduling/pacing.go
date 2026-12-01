package scheduling

import (
	"errors"
	"math"
	"time"
)

type CadenceConfig struct {
	Enabled    bool    `json:"enabled"`
	Base       float64 `json:"baseDelayMs"`
	Max        float64 `json:"maxDelayMs"`
	Multiplier float64 `json:"multiplier"`
}
type CadenceState struct {
	Class   string   `json:"cadenceClass"`
	Delay   float64  `json:"delayMs"`
	Until   *float64 `json:"untilMs"`
	Failure string   `json:"lastFailureClass,omitempty"`
}
type Backoff struct {
	Infra    int     `json:"consecutiveInfraFailures"`
	Failures int     `json:"consecutiveFailures"`
	Delay    float64 `json:"nextDelayMs"`
	Until    *string `json:"until"`
}
type Decision struct {
	Action string  `json:"action"`
	Reason string  `json:"reasonCode"`
	Wake   float64 `json:"nextWakeMs"`
	Class  *string `json:"cadenceClass"`
}
type GateInput struct {
	LastOutcome    string        `json:"lastOutcome"`
	LastStatus     string        `json:"lastStatus"`
	LastFailure    string        `json:"lastFailureClass"`
	Quota          *QuotaState   `json:"quotaState"`
	Cadence        *CadenceState `json:"cadenceState"`
	Noops          int           `json:"consecutiveNoop"`
	QuietThreshold *float64      `json:"quietThreshold"`
	Acknowledged   bool          `json:"operatorGateAcknowledged"`
	Now            float64       `json:"nowMs"`
}

func DefaultCadence() CadenceConfig { return CadenceConfig{false, 180000, 1800000, 1.5} }
func (c CadenceConfig) Validate() error {
	if !finite(c.Base) || c.Base < 0 {
		return errors.New("cadence baseDelayMs must be a non-negative number")
	}
	if !finite(c.Max) || c.Max < c.Base {
		return errors.New("cadence maxDelayMs must be >= baseDelayMs")
	}
	if !finite(c.Multiplier) || c.Multiplier < 1 {
		return errors.New("cadence multiplier must be >= 1")
	}
	return nil
}
func Cadence(previous *CadenceState, i Iteration, now float64, c CadenceConfig) CadenceState {
	row := Consequences[i.Outcome]
	class := row.Cadence
	if class == "" {
		class = "monitor_wait"
	}
	if class == "active_work" && !i.Material {
		class = "monitor_wait"
	}
	if class == "human_gate" {
		return CadenceState{class, c.Max, nil, ""}
	}
	delay := c.Base
	if class == "monitor_wait" {
		if previous != nil && finite(previous.Delay) && previous.Delay > 0 {
			delay = previous.Delay
		}
		delay = math.Min(math.Floor(delay*c.Multiplier), c.Max)
	}
	until := now + delay
	failure := ""
	if class == "monitor_wait" {
		failure = i.FailureClass
	}
	return CadenceState{class, delay, &until, failure}
}
func NextBackoff(p Backoff, i Iteration, now time.Time) Backoff {
	row := Consequences[i.Outcome]
	if row.ResetsBackoff && (!row.Material || i.Material) {
		return Backoff{}
	}
	failures := max(0, p.Failures) + 1
	if i.Outcome == "infra-retry" && Retryable(i.FailureClass) {
		delay := 30000.0
		if p.Delay > 0 {
			delay = math.Min(math.Floor(p.Delay)*2, 300000)
		}
		until := now.Add(time.Duration(delay) * time.Millisecond).UTC().Format("2006-01-02T15:04:05.000Z")
		return Backoff{max(0, p.Infra) + 1, failures, delay, &until}
	}
	return Backoff{Failures: failures}
}
func ShouldRun(in GateInput) Decision {
	var class *string
	if in.Cadence != nil && in.Cadence.Class != "" {
		v := in.Cadence.Class
		class = &v
	}
	d := Decision{"run", "eligible", 0, class}
	ask := func(reason string) Decision { return Decision{"ask", reason, 0, class} }
	if !in.Acknowledged && (Consequences[in.LastOutcome].Operator || in.LastStatus == "human-gate") {
		return ask("operator_gate")
	}
	if !in.Acknowledged && in.LastFailure == "budget-exhausted" {
		return ask("budget_exhausted")
	}
	wait := func(reason string, target float64) Decision {
		return Decision{"wait", reason, math.Max(1000, math.Floor(target-in.Now)), class}
	}
	if in.Quota != nil && in.Quota.Exhausted {
		target := in.Now + 1000
		if in.Quota.FreedAt != nil && finite(*in.Quota.FreedAt) {
			target = *in.Quota.FreedAt
		}
		return wait("quota_exhausted", target)
	}
	if in.Cadence != nil {
		if in.Cadence.Until == nil {
			return ask("cadence_human_gate")
		}
		if finite(*in.Cadence.Until) && *in.Cadence.Until > in.Now {
			return wait("cadence_wait", *in.Cadence.Until)
		}
	}
	if in.QuietThreshold != nil && finite(*in.QuietThreshold) && *in.QuietThreshold > 0 && float64(in.Noops) >= *in.QuietThreshold {
		return Decision{"quiet", "unchanged_poll", 0, class}
	}
	return d
}
