package harness_test

import (
	"encoding/json"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/harness/scheduling"
	"os"
	"reflect"
	"testing"
	"time"
)

func equivalent(t *testing.T, label string, got, want any) {
	t.Helper()
	raw, _ := json.Marshal(got)
	var actual any
	_ = json.Unmarshal(raw, &actual)
	raw, _ = json.Marshal(want)
	var expected any
	_ = json.Unmarshal(raw, &expected)
	if !reflect.DeepEqual(actual, expected) {
		t.Fatalf("%s\nactual %s\nexpected %s", label, mustJSON(got), mustJSON(want))
	}
}
func mustJSON(v any) string { b, _ := json.Marshal(v); return string(b) }
func TestSchedulingSourceOracle(t *testing.T) {
	raw, err := os.ReadFile("data/scheduling.json")
	if err != nil {
		t.Fatal(err)
	}
	var vectors struct {
		Now      int64 `json:"now"`
		Outcomes []struct {
			Input     map[string]any `json:"input"`
			Expected  any            `json:"expected"`
			RunStatus string         `json:"runStatus"`
			Backoff   any            `json:"backoff"`
			Cadence   any            `json:"cadence"`
		} `json:"outcomes"`
		Quotas []struct {
			Input struct {
				Spend    []scheduling.Spend     `json:"spend"`
				Material bool                   `json:"material"`
				Now      float64                `json:"nowMs"`
				Config   scheduling.QuotaConfig `json:"config"`
			} `json:"input"`
			State   any `json:"state"`
			Charged any `json:"charged"`
		} `json:"quotas"`
		Gates []struct {
			Input struct {
				Outcome string                   `json:"lastOutcome"`
				Status  string                   `json:"lastStatus"`
				Failure string                   `json:"lastFailureClass"`
				Quota   *scheduling.QuotaState   `json:"quotaState"`
				Cadence *scheduling.CadenceState `json:"cadenceState"`
				Noops   int                      `json:"consecutiveNoop"`
				Quiet   *float64                 `json:"quietThreshold"`
				Ack     bool                     `json:"operatorGateAcknowledged"`
				Now     float64                  `json:"nowMs"`
			} `json:"input"`
			Expected any `json:"expected"`
		} `json:"gates"`
	}
	if err = json.Unmarshal(raw, &vectors); err != nil {
		t.Fatal(err)
	}
	now := time.UnixMilli(vectors.Now)
	t.Run("HARNESS-SCHED-01", func(t *testing.T) {
		for _, v := range vectors.Outcomes {
			i, err := scheduling.Normalize(v.Input, now)
			if err != nil {
				t.Fatal(err)
			}
			equivalent(t, mustJSON(v.Input), i, v.Expected)
			if scheduling.RunStatus(i) != v.RunStatus {
				t.Fatal("run status", v.Input)
			}
		}
	})
	t.Run("HARNESS-CADENCE-01", func(t *testing.T) {
		for _, v := range vectors.Outcomes {
			i, _ := scheduling.Normalize(v.Input, now)
			equivalent(t, mustJSON(v.Input), scheduling.NextBackoff(scheduling.Backoff{Failures: 2, Infra: 1, Delay: 30000}, i, now), v.Backoff)
			equivalent(t, mustJSON(v.Input), scheduling.Cadence(&scheduling.CadenceState{Delay: 200000}, i, float64(vectors.Now), scheduling.DefaultCadence()), v.Cadence)
		}
	})
	t.Run("HARNESS-QUOTA-01", func(t *testing.T) {
		for _, v := range vectors.Quotas {
			in := v.Input
			equivalent(t, "quota", scheduling.Quota(in.Spend, in.Now, in.Config), v.State)
			equivalent(t, "charge", scheduling.Charge(in.Spend, in.Material, in.Now, in.Config), v.Charged)
		}
		c := scheduling.DefaultQuota()
		c.ComputeQuota = 0
		if c.Validate() == nil {
			t.Fatal("zero quota accepted")
		}
	})
	t.Run("HARNESS-GATE-SOURCE", func(t *testing.T) {
		for _, v := range vectors.Gates {
			in := v.Input
			equivalent(t, "gate", scheduling.ShouldRun(scheduling.GateInput{LastOutcome: in.Outcome, LastStatus: in.Status, LastFailure: in.Failure, Quota: in.Quota, Cadence: in.Cadence, Noops: in.Noops, QuietThreshold: in.Quiet, Acknowledged: in.Ack, Now: in.Now}), v.Expected)
		}
	})
}
