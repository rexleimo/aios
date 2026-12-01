package lifecycle

import (
	"context"
	"fmt"
	"strings"
)

func (s Service) Uninstall(ctx context.Context, raw Options) (Plan, error) {
	o, err := Normalize(raw, true)
	if err != nil {
		return Plan{}, err
	}
	preview := fmt.Sprintf("aios uninstall --components %s --client %s --scope %s", strings.Join(o.Components, ","), o.Client, o.Scope)
	if len(o.Skills) > 0 {
		preview += " --skills " + strings.Join(o.Skills, ",")
	}
	if o.Yes {
		preview += " --yes"
	}
	plan := Plan{Command: "uninstall", Options: o, Preview: preview, Pending: []string{}}
	for _, c := range ComponentOrder {
		if selected(o.Components, c) {
			plan.Pending = append(plan.Pending, c)
		}
	}
	if !o.Yes || o.DryRun {
		s.log("[preview] uninstall did not run: this removes integrations and needs an explicit --yes")
		s.log("  would remove components: %s", strings.Join(o.Components, ","))
		s.log("  scope=%s client=%s", o.Scope, o.Client)
		if !o.Yes {
			preview += " --yes"
		}
		s.log("  command: %s", preview)
		return plan, nil
	}
	if s.Components == nil {
		return plan, fmt.Errorf("native component uninstaller unavailable")
	}
	s.log("Uninstall components: %s", strings.Join(o.Components, ","))
	for _, c := range []string{"shell", "skills", "native", "agents"} {
		if selected(o.Components, c) {
			if err = ctx.Err(); err != nil {
				return plan, err
			}
			if err = s.Components.Uninstall(ctx, c, o); err != nil {
				return plan, err
			}
		}
	}
	if selected(o.Components, "browser") {
		s.log("[info] Browser MCP has no destructive auto-uninstall script.")
		s.log("[info] It is safe to keep mcp-server build/runtime artifacts.")
	}
	s.log("Done.")
	return plan, nil
}

func (s Service) Initialize(ctx context.Context, raw Options) (Plan, error) {
	o, err := Normalize(raw, false)
	if err != nil {
		return Plan{}, err
	}
	plan := Plan{Command: "init", Options: o, Pending: []string{"markers", "hooks", "skills-index", "personas", "workspace", "rex-projection"}, Preview: "aios init --client " + o.Client}
	if o.DryRun {
		s.log("[preview] init: %s", strings.Join(plan.Pending, ", "))
		return plan, nil
	}
	if s.Init == nil {
		return plan, fmt.Errorf("native init marker/hook/index/workspace owner unavailable")
	}
	if err = s.Init.Initialize(ctx, o); err != nil {
		return plan, err
	}
	return plan, nil
}
