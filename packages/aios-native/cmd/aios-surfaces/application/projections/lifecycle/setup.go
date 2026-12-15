package lifecycle

import (
	"context"
	"fmt"
	"strings"
)

func (s Service) Plan(ctx context.Context, raw Options) (Plan, error) {
	completed := []string{}
	if s.Reader != nil {
		var err error
		completed, err = s.Reader.ReadState(ctx, s.ProjectRoot)
		if err != nil {
			return Plan{}, err
		}
	}
	return PlanSetup(raw, completed)
}

func (s Service) Setup(ctx context.Context, raw Options) (Plan, error) {
	if strings.TrimSpace(raw.RexProjectionMode) == "" {
		raw.RexProjectionMode = "entry-only"
	}
	plan, err := s.Plan(ctx, raw)
	if err != nil {
		return plan, err
	}
	o := plan.Options
	s.log("Setup components: %s", strings.Join(o.Components, ","))
	if o.DryRun {
		s.log("[preview] %s", plan.Preview)
		return plan, nil
	}
	completed := []string{}
	if s.Reader != nil {
		completed, err = s.Reader.ReadState(ctx, s.ProjectRoot)
		if err != nil {
			return plan, err
		}
	}
	skipped := []string{}
	for _, c := range o.Components {
		if !selected(plan.Pending, c) {
			skipped = append(skipped, c)
		}
	}
	if len(skipped) > 0 {
		s.log("[skip] already installed: %s (use --force to reinstall)", strings.Join(skipped, ", "))
	}
	if o.Retry && len(plan.Pending) == 0 {
		s.log("Nothing to retry: all components are already installed.")
		return plan, nil
	}
	if s.Workflow == nil {
		return plan, fmt.Errorf("native workflow preparation port unavailable")
	}
	if s.Components == nil || s.Writer == nil {
		return plan, fmt.Errorf("native component installer/state writer unavailable")
	}
	if err = s.Workflow.Prepare(ctx, o.AdoptLegacySuperpowers); err != nil {
		return plan, err
	}
	for index, component := range plan.Pending {
		if err = ctx.Err(); err != nil {
			return plan, err
		}
		s.log("[%d/%d] %s", index+1, len(plan.Pending), component)
		err = s.install(ctx, component, o)
		if err == nil {
			if !contains(completed, component) {
				completed = append(completed, component)
			}
			err = s.Writer.WriteState(ctx, s.ProjectRoot, completed)
		}
		if err != nil {
			s.log("[error] %s failed: %s", component, err)
			s.log("[retry] re-run with --retry to continue from here, or --force to reinstall everything")
			return plan, err
		}
	}
	if err = s.Writer.WriteState(ctx, s.ProjectRoot, completed); err != nil {
		return plan, err
	}
	s.log("Done.")
	return plan, nil
}
func (s Service) install(ctx context.Context, component string, o Options) error {
	err := s.Components.Install(ctx, component, o)
	browserReady := true
	if err != nil && component == "browser" && missingBrowser(err) {
		s.log("[warn] browser component skipped: %s", strings.Split(err.Error(), "\n")[0])
		browserReady = false
		err = nil
	}
	if err != nil {
		return err
	}
	if component == "shell" {
		if err = s.Components.Install(ctx, "privacy", o); err != nil {
			return err
		}
	}
	if component == "skills" {
		if err = s.Components.Install(ctx, "rex-skills", o); err != nil {
			return err
		}
	}
	if !o.SkipDoctor && (component == "browser" || component == "shell" || component == "skills") {
		doctorOptions := o
		if component == "browser" {
			doctorOptions.Force = browserReady
		}
		return s.Components.Doctor(ctx, component, doctorOptions)
	}
	return nil
}
func missingBrowser(err error) bool {
	for _, text := range []string{"repository-local browser MCP is unavailable", "repository-local browser MCP launcher not found", "repository-local browser MCP package not found"} {
		if strings.Contains(err.Error(), text) {
			return true
		}
	}
	return false
}
func (s Service) log(format string, args ...any) {
	if s.Output != nil {
		fmt.Fprintf(s.Output, format+"\n", args...)
	}
}
