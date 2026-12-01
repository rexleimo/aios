package history

import (
	"math"
	"strings"

	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/team/operations"
	j "github.com/rexleimo/aios/packages/aios-native/internal/interception/jsonvalue"
	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
)

type Options struct {
	Limit                                                              float64
	Fast, JSON, QualityFailedOnly                                      bool
	Category, CategoryFilter, Prefix, PrefixMode, Draft, Since, Status string
	Prefixes                                                           []string
}

func strictTrue(v j.Value) bool { return v.Kind == j.Boolean && v.Bool }
func Normalize(raw j.Value) Options {
	limit := raw.Get("limit")
	n := 0.0
	if limit.Kind == j.Number && !math.IsNaN(limit.Num) && !math.IsInf(limit.Num, 0) {
		n = math.Max(1, math.Floor(limit.Num))
	} else {
		n = operations.DecimalPrefix(text(limit))
	}
	if math.IsNaN(n) || math.IsInf(n, 0) || n <= 0 {
		n = 10
	}
	out := Options{Limit: n, Fast: strictTrue(raw.Get("fast")), JSON: strictTrue(raw.Get("json")), QualityFailedOnly: strictTrue(raw.Get("qualityFailedOnly")), Category: text(raw.Get("qualityCategory")), Prefix: text(raw.Get("qualityCategoryPrefix")), Draft: text(raw.Get("draftId")), Since: text(raw.Get("since")), Status: text(raw.Get("status")), PrefixMode: "any"}
	out.CategoryFilter = text16.RootLower(out.Category)
	if text16.RootLower(text(raw.Get("qualityCategoryPrefixMode"))) == "all" {
		out.PrefixMode = "all"
	}
	values := raw.Get("qualityCategoryPrefixes")
	if values.Kind != j.Array {
		parts := strings.Split(out.Prefix, ",")
		values = j.Arr()
		for _, part := range parts {
			values.Items = append(values.Items, j.Str(part))
		}
	}
	seen := map[string]bool{}
	for _, value := range values.Items {
		prefix := text16.RootLower(text(value))
		if prefix != "" && !seen[prefix] {
			out.Prefixes = append(out.Prefixes, prefix)
			seen[prefix] = true
		}
	}
	return out
}
func (o Options) QualityFilter() bool {
	return o.QualityFailedOnly || o.CategoryFilter != "" || len(o.Prefixes) > 0
}
func (o Options) Matches(record j.Value) bool {
	failed := quality(record.Get("qualityGate").Get("outcome")) == "failed"
	if o.QualityFilter() && !failed {
		return false
	}
	category := text(record.Get("qualityGate").Get("failureCategory"))
	if category == "" {
		category = text(record.Get("qualityGate").Get("categoryRef"))
	}
	category = text16.RootLower(category)
	if o.CategoryFilter != "" && category != o.CategoryFilter {
		return false
	}
	if len(o.Prefixes) > 0 {
		matches := 0
		for _, prefix := range o.Prefixes {
			if strings.HasPrefix(category, prefix) {
				matches++
			}
		}
		if matches == 0 || o.PrefixMode == "all" && matches != len(o.Prefixes) {
			return false
		}
	}
	return o.Draft == "" || text(record.Get("skillCandidate").Get("sourceDraftTargetId")) == o.Draft
}
