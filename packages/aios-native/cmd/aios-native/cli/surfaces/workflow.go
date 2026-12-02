package surfaces

import (
	"context"
	"fmt"

	d "github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/application/ops/doctor"
	surface "github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow/provider/surface"
)

type workflowAdapter struct {
	root   string
	config surface.Config
}

func (w workflowAdapter) Readiness(ctx context.Context, fix bool) (d.Readiness, error) {
	if !surface.IsRuntime(w.root) {
		return d.Readiness{}, nil
	}
	result, err := surface.Ensure(ctx, surface.Preparation{Root: w.root, Fix: fix})
	if err != nil {
		return d.Readiness{}, err
	}
	ready := result.Get("ready").Bool
	errors := 0
	if !ready {
		errors = 1
	}
	return d.Readiness{Runtime: true, Ready: ready, Version: result.Get("version").Text, FixHint: result.Get("fixHint").Text, Errors: errors}, nil
}
func (w workflowAdapter) Reconcile(ctx context.Context, dry bool) (d.Reconciliation, error) {
	config := w.config
	config.DryRun = dry
	result, err := surface.Reconcile(ctx, config)
	if err != nil {
		return d.Reconciliation{}, err
	}
	return d.Reconciliation{Status: result.Get("status").Text, Removed: len(result.Get("removed").Items), Conflicts: len(result.Get("conflicts").Items)}, nil
}
func (w workflowAdapter) Prepare(ctx context.Context, adopt bool) error {
	config := w.config
	config.AdoptLegacySuperpowers = adopt
	result, err := surface.Prepare(ctx, surface.Preparation{Root: w.root, Fix: true, Surface: config})
	if err != nil {
		return err
	}
	if result.Get("runtime").Bool && !result.Get("rex").Get("ready").Bool {
		return fmt.Errorf("rex-harness is required for AIOS intelligent planning: %s", result.Get("rex").Get("fixHint").Text)
	}
	return nil
}
