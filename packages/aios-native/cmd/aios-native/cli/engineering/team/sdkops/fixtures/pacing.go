package fixtures

import (
	"encoding/json"
	"errors"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/harness/scheduling"
	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
	"time"
)

type PacingInput struct {
	NowMS        *int64   `json:"nowMs"`
	Material     bool     `json:"material"`
	ComputeQuota *float64 `json:"computeQuota"`
	WindowHours  *float64 `json:"windowHours"`
	ExactExpiry  bool     `json:"exactWindowExpiry"`
	Exhausted    bool     `json:"exhausted"`
	Acknowledged bool     `json:"operatorGateAcknowledged"`
	Outcome      string   `json:"outcome"`
	Failure      string   `json:"failureClass"`
	FailureCount int      `json:"failureCount"`
}
type QuotaResult struct {
	Config   scheduling.QuotaConfig `json:"config"`
	Seed     []scheduling.Spend     `json:"seedSpend"`
	Charged  []scheduling.Spend     `json:"chargedSpend"`
	Quota    scheduling.QuotaState  `json:"quota"`
	Decision scheduling.Decision    `json:"decision"`
}
type CadenceResult struct {
	Iteration scheduling.Iteration    `json:"iteration"`
	Cadence   scheduling.CadenceState `json:"cadence"`
	Backoff   scheduling.Backoff      `json:"backoff"`
	History   []scheduling.Backoff    `json:"backoffHistory"`
}

func pacingInput(raw json.RawMessage) (PacingInput, time.Time, error) {
	var input PacingInput
	if err := text16.Unmarshal(raw, &input); err != nil {
		return input, time.Time{}, err
	}
	now := time.UnixMilli(1700000000000)
	if input.NowMS != nil {
		now = time.UnixMilli(*input.NowMS)
	}
	return input, now, nil
}
func Quota(raw json.RawMessage) (QuotaResult, error) {
	in, now, err := pacingInput(raw)
	if err != nil {
		return QuotaResult{}, err
	}
	config := scheduling.DefaultQuota()
	config.Enabled = true
	if in.ComputeQuota != nil {
		config.ComputeQuota = *in.ComputeQuota
	}
	if in.WindowHours != nil {
		config.WindowHours = *in.WindowHours
	}
	if err = config.Validate(); err != nil {
		return QuotaResult{}, err
	}
	at := float64(now.UnixMilli())
	seed := []scheduling.Spend{}
	empty := scheduling.Quota(nil, at, config)
	if in.ExactExpiry {
		seed = append(seed, scheduling.Spend{TS: at - empty.Window, Slots: config.SlotsPerMaterialTurn})
	}
	if in.Exhausted {
		seed = append(seed, scheduling.Spend{TS: at, Slots: empty.Capacity})
	}
	charged := scheduling.Charge(seed, in.Material, at, config)
	quota := scheduling.Quota(charged, at, config)
	decision := scheduling.ShouldRun(scheduling.GateInput{Quota: &quota, Acknowledged: in.Acknowledged, Now: at})
	return QuotaResult{Config: config, Seed: seed, Charged: charged, Quota: quota, Decision: decision}, nil
}
func Cadence(raw json.RawMessage) (CadenceResult, error) {
	in, now, err := pacingInput(raw)
	if err != nil {
		return CadenceResult{}, err
	}
	if in.FailureCount < 0 || in.FailureCount > 100 {
		return CadenceResult{}, errors.New("finite failure history outside original fixture budget")
	}
	record := map[string]any{"sessionId": "synthetic", "outcome": in.Outcome, "failureClass": in.Failure, "selfReport": map[string]any{"progressMade": in.Material}}
	iteration, err := scheduling.Normalize(record, now)
	if err != nil {
		return CadenceResult{}, err
	}
	previous := scheduling.Backoff{}
	history := []scheduling.Backoff{}
	for index := 0; index < max(1, in.FailureCount); index++ {
		previous = scheduling.NextBackoff(previous, iteration, now)
		history = append(history, previous)
	}
	cadence := scheduling.Cadence(nil, iteration, float64(now.UnixMilli()), scheduling.DefaultCadence())
	return CadenceResult{Iteration: iteration, Cadence: cadence, Backoff: previous, History: history}, nil
}
