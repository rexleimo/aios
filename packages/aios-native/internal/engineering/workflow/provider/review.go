package provider

import (
	"context"
	"fmt"
	"strings"

	p "github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow/plan"
)

// PrepareReview 只消费已声明的范围，替换旧 diff 事实并保留其他观察。
func PrepareReview(ctx context.Context, declared, existing p.Value, dryRun bool, call func(context.Context, string, p.Value) (p.Value, error)) (p.Value, error) {
	snapshot, err := call(ctx, "review.snapshot.prepare", p.Object("declaration", declared, "dryRun", dryRun))
	if err != nil {
		return p.Null(), fmt.Errorf("prepare review snapshot: %w", err)
	}
	if p.S(snapshot.Get("status")) == "empty" {
		return p.Null(), fmt.Errorf("selected review scope has no changes")
	}
	ref := p.S(snapshot.Get("ref"))
	if !strings.HasPrefix(ref, "review-snapshot:") {
		return p.Null(), fmt.Errorf("Rex returned no review snapshot reference")
	}
	observations := p.Arr()
	for _, observation := range p.List(existing) {
		if p.S(observation.Get("kind")) != "change.diff-ready" {
			observations.Items = append(observations.Items, observation)
		}
	}
	observations.Items = append(observations.Items, p.Object("kind", "change.diff-ready", "evidenceRefs", p.Arr(p.Str(ref))))
	return observations, nil
}
