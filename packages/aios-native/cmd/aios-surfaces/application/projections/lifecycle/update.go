package lifecycle

import (
	"context"
	"fmt"
	"strings"
)

// Update reapplies selected components without consulting or rewriting setup's
// progress ledger. Native package installation is owned by the desktop
// distribution workflow, while this service only updates project components.
func (s Service) Update(ctx context.Context, raw Options) (Plan, error) {
	if strings.TrimSpace(raw.RexProjectionMode) == "" {
		raw.RexProjectionMode = "auto"
	}
	plan, err := PlanSetup(raw, nil)
	if err != nil {
		return plan, err
	}
	plan.Command = "update"
	plan.Preview = buildPreview("update", plan.Options)
	o := plan.Options
	if o.DryRun {
		s.log("[plan] %s", plan.Preview)
		return plan, nil
	}
	if s.Workflow == nil || s.Components == nil {
		return plan, fmt.Errorf("native component update owners unavailable")
	}
	if err = s.Workflow.Prepare(ctx, o.AdoptLegacySuperpowers); err != nil {
		return plan, err
	}
	s.log("Update components: %s", strings.Join(o.Components, ","))
	for _, component := range plan.Pending {
		if err = ctx.Err(); err != nil {
			return plan, err
		}
		if err = s.install(ctx, component, o); err != nil {
			return plan, err
		}
	}
	s.log("Done.")
	return plan, nil
}
