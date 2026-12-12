package usage

import "math"

// Rates are USD per million tokens. Unspecified cache tiers use the input rate.
type Rates struct {
	Input      *float64 `json:"input"`
	Output     *float64 `json:"output"`
	Cached     *float64 `json:"cached,omitempty"`
	CacheWrite *float64 `json:"cacheWrite,omitempty"`
}

type Estimate struct {
	CostUSD           *float64 `json:"costUsd,omitempty"`
	ClassifierCostUSD *float64 `json:"classifierCostUsd,omitempty"`
	BaselineCostUSD   *float64 `json:"baselineCostUsd,omitempty"`
	BaselineModelID   string   `json:"baselineModelId,omitempty"`
}

// A reused decision has no classifier call. An unpriced call makes the net cost unknown.
type Classification struct {
	Called bool
	Cost   *float64
}

func (r *Rates) Price(t *Tokens) *float64 {
	if r == nil || r.Input == nil || r.Output == nil || t == nil || t.Prompt == nil || t.Output == nil {
		return nil
	}
	for _, v := range []*float64{r.Input, r.Output, r.Cached, r.CacheWrite} {
		if v != nil && (*v < 0 || math.IsInf(*v, 0) || math.IsNaN(*v)) {
			return nil
		}
	}
	input := *t.Prompt
	if input < 0 || *t.Output < 0 {
		return nil
	}
	total := float64(*t.Output) * *r.Output
	for _, tier := range []struct {
		count *int64
		rate  *float64
	}{{t.Cached, r.Cached}, {t.Written, r.CacheWrite}} {
		if tier.count == nil {
			continue
		}
		if *tier.count < 0 || *tier.count > input {
			return nil
		}
		if tier.rate == nil {
			tier.rate = r.Input
		}
		total += float64(*tier.count) * *tier.rate
		input -= *tier.count
	}
	cost := (total + float64(input)**r.Input) / 1e6
	if math.IsInf(cost, 0) {
		return nil
	}
	return &cost
}

func (r *Rates) Estimate(t *Tokens, classifier Classification, baselineID string, baseline *Rates) Estimate {
	e := Estimate{ClassifierCostUSD: classifier.Cost}
	cost := r.Price(t)
	if cost == nil || (classifier.Called && classifier.Cost == nil) {
		return e
	}
	if classifier.Cost != nil {
		*cost += *classifier.Cost
	}
	e.CostUSD = cost
	if baselineID != "" {
		e.BaselineModelID = baselineID
		e.BaselineCostUSD = baseline.Price(t)
	}
	return e
}
