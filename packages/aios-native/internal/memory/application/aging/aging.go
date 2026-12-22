// Package aging implements access-weighted decay and zero-LLM cold-memory
// compaction. The default mode is shadow diagnostics; TTL cliffs are removed
// only after the shadow gate proves no frequent or protected memories demote.
package aging

import (
	"math"
	"time"
)

type Config struct {
	HalfLifeDays       float64
	AccessHalfLifeDays float64
	Sigma              float64
	Salience           float64
	Immortal           bool
}

func DefaultConfig() Config {
	return Config{
		HalfLifeDays:       180,
		AccessHalfLifeDays: 90,
		Sigma:              0.5,
		Salience:           1.0,
	}
}

// ConfigFor returns the configured half-lives for a scope and tier. Pinned and
// handoff tiers are immortal so tiering never demotes them.
func ConfigFor(scope, tier string) Config {
	cfg := DefaultConfig()
	switch tier {
	case "pinned", "handoff":
		cfg.Immortal = true
		return cfg
	}
	switch scope {
	case "project_shared":
		cfg.HalfLifeDays = 180
	case "agent_private":
		cfg.HalfLifeDays = 120
	case "agent_ephemeral":
		cfg.HalfLifeDays = 60
	}
	return cfg
}

type Input struct {
	Salience     float64
	LastUpdated  time.Time
	AccessCount  int64
	LastAccessed time.Time
	Now          time.Time
	Config       Config
}

// Score computes salience·exp(-λΔt) + σ·log(1+access_count)·exp(-μ·days_since_access)
// where λ = ln(2)/half_life_days and μ = ln(2)/access_half_life_days.
func Score(in Input) float64 {
	cfg := in.Config
	if cfg.HalfLifeDays <= 0 {
		cfg.HalfLifeDays = DefaultConfig().HalfLifeDays
	}
	if cfg.AccessHalfLifeDays <= 0 {
		cfg.AccessHalfLifeDays = DefaultConfig().AccessHalfLifeDays
	}
	salience := in.Salience
	if salience <= 0 {
		salience = 1.0
	}
	if cfg.Salience > 0 {
		salience *= cfg.Salience
	}
	if in.Now.IsZero() {
		in.Now = time.Now().UTC()
	}
	ageDays := in.Now.Sub(in.LastUpdated).Hours() / 24
	if ageDays < 0 {
		ageDays = 0
	}
	lambda := math.Ln2 / cfg.HalfLifeDays
	first := salience * math.Exp(-lambda*ageDays)
	accessCount := in.AccessCount
	if accessCount < 0 {
		accessCount = 0
	}
	accessAt := in.LastAccessed
	if accessAt.IsZero() {
		accessAt = in.LastUpdated
	}
	sinceAccess := in.Now.Sub(accessAt).Hours() / 24
	if sinceAccess < 0 {
		sinceAccess = 0
	}
	mu := math.Ln2 / cfg.AccessHalfLifeDays
	second := cfg.Sigma * math.Log1p(float64(accessCount)) * math.Exp(-mu*sinceAccess)
	return first + second
}

const ColdThreshold = 0.05

func IsCold(score float64) bool { return score < ColdThreshold }

type ShadowEvent struct {
	EventID      string
	Scope        string
	Tier         string
	LastUpdated  time.Time
	AccessCount  int64
	LastAccessed time.Time
}

type ShadowReport struct {
	Total                 int      `json:"total"`
	Warm                  int      `json:"warm"`
	Cold                  int      `json:"cold"`
	AccessAtLeast2Demoted int      `json:"accessCountAtLeast2Demoted"`
	PinnedDemoted         int      `json:"pinnedDemoted"`
	HandoffDemoted        int      `json:"handoffDemoted"`
	DemotedIDs            []string `json:"demotedIds"`
	GatePassed            bool     `json:"gatePassed"`
}

// EvaluateShadow evaluates decay without mutating or hiding anything. Gate
// passes only when no access_count>=2 memory and no pinned/handoff memory
// becomes cold.
func EvaluateShadowReport(events []ShadowEvent, now time.Time) ShadowReport {
	r := ShadowReport{DemotedIDs: []string{}}
	for _, event := range events {
		r.Total++
		cfg := ConfigFor(event.Scope, event.Tier)
		score := Score(Input{
			Salience:     1.0,
			LastUpdated:  event.LastUpdated,
			AccessCount:  event.AccessCount,
			LastAccessed: event.LastAccessed,
			Now:          now,
			Config:       cfg,
		})
		cold := !cfg.Immortal && IsCold(score)
		if !cold {
			r.Warm++
			continue
		}
		r.Cold++
		r.DemotedIDs = append(r.DemotedIDs, event.EventID)
		if event.AccessCount >= 2 {
			r.AccessAtLeast2Demoted++
		}
		if event.Tier == "pinned" {
			r.PinnedDemoted++
		}
		if event.Tier == "handoff" {
			r.HandoffDemoted++
		}
	}
	r.GatePassed = r.AccessAtLeast2Demoted == 0 && r.PinnedDemoted == 0 && r.HandoffDemoted == 0
	return r
}
