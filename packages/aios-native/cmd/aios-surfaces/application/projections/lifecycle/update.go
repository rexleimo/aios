package lifecycle

import (
	"context"
	"fmt"
	"strings"
)

// Update reapplies selected components without consulting or rewriting setup's
// progress ledger. Runtime replacement/reexec belongs to distribution.
func (s Service) Update(ctx context.Context, raw Options) (Plan, error) {
	plan, err := PlanSetup(raw, nil)
	if err != nil {
		return plan, err
	}
	plan.Command = "update"
	plan.Preview = strings.Replace(plan.Preview, "aios setup ", "aios update ", 1)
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
