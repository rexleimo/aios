package scheduling

import (
	"fmt"
	"math"
)

type QuotaConfig struct {
	Enabled              bool    `json:"enabled"`
	ComputeQuota         float64 `json:"computeQuota"`
	WindowHours          float64 `json:"windowHours"`
	SlotMinutes          float64 `json:"slotMinutes"`
	SlotsPerMaterialTurn float64 `json:"slotsPerMaterialTurn"`
}
type Spend struct {
	TS    float64 `json:"ts"`
	Slots float64 `json:"slots"`
}
type QuotaState struct {
	Enabled   bool     `json:"enabled"`
	Used      float64  `json:"usedSlots"`
	Capacity  float64  `json:"capacitySlots"`
	Remaining float64  `json:"remainingSlots"`
	Exhausted bool     `json:"exhausted"`
	FreedAt   *float64 `json:"freedAtMs"`
	Window    float64  `json:"windowMs"`
	Live      []Spend  `json:"liveSpend"`
}

func finite(v float64) bool     { return !math.IsNaN(v) && !math.IsInf(v, 0) }
func DefaultQuota() QuotaConfig { return QuotaConfig{false, 1, 24, 1, 1} }
func (c QuotaConfig) Validate() error {
	for _, v := range []struct {
		name string
		n    float64
	}{{"computeQuota", c.ComputeQuota}, {"windowHours", c.WindowHours}, {"slotMinutes", c.SlotMinutes}, {"slotsPerMaterialTurn", c.SlotsPerMaterialTurn}} {
		if !finite(v.n) || v.n <= 0 {
			return fmt.Errorf("quota %s must be a positive number", v.name)
		}
	}
	return nil
}
func liveSpend(spend []Spend, now, window float64) []Spend {
	out := []Spend{}
	for _, s := range spend {
		if finite(s.TS) && finite(s.Slots) && s.Slots > 0 && s.TS > now-window {
			out = append(out, s)
		}
	}
	return out
}
func Charge(spend []Spend, material bool, now float64, c QuotaConfig) []Spend {
	if !material {
		return append([]Spend{}, spend...)
	}
	return append(liveSpend(spend, now, c.WindowHours*3600000), Spend{math.Floor(now), c.SlotsPerMaterialTurn})
}
func Quota(spend []Spend, now float64, c QuotaConfig) QuotaState {
	live := liveSpend(spend, now, c.WindowHours*3600000)
	used := 0.0
	for _, s := range live {
		used += s.Slots
	}
	capacity := c.ComputeQuota * c.WindowHours * 60 / c.SlotMinutes
	remaining := math.Max(0, capacity-used)
	exhausted := c.Enabled && remaining <= 0
	var freed *float64
	if exhausted && len(live) > 0 {
		v := live[0].TS
		for _, s := range live {
			v = math.Min(v, s.TS)
		}
		v += c.WindowHours * 3600000
		freed = &v
	}
	return QuotaState{c.Enabled, used, capacity, remaining, exhausted, freed, c.WindowHours * 3600000, live}
}
