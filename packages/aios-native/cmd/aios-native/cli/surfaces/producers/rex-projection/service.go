package rexprojection

import (
	"context"
	"fmt"
	"io"
	"path/filepath"
	"strings"
	"time"

	initialization "github.com/rexleimo/aios/packages/aios-native/cmd/aios-native/cli/surfaces/producers/initialization"
	l "github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/application/projections/lifecycle"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/rex"
)

type Service struct {
	Runtime                Runtime
	InstallRoot, Workspace string
	Homes                  map[string]string
	Timeout                time.Duration
	Output                 io.Writer
}

func (s Service) Install(ctx context.Context, o l.Options) error {
	_, err := s.InstallSelected(ctx, o, []string{o.Client})
	return err
}

// Apply binds the actual Init-selected agents while preserving the source's
// global Rex projection scope. Setup's Install retains its explicit scope.
func (s Service) Apply(ctx context.Context, r initialization.Request) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if len(r.Agents) == 0 {
		return nil
	}
	o := r.Options
	o.Scope = "global"
	_, err := s.InstallSelected(ctx, o, r.Agents)
	return err
}
func (s Service) InstallSelected(ctx context.Context, o l.Options, clients []string) (report Report, err error) {
	report = emptyReport()
	if err = ctx.Err(); err != nil {
		return report, err
	}
	selected, err := requested(clients)
	if err != nil {
		return report, err
	}
	scope := strings.ToLower(strings.TrimSpace(o.Scope))
	if scope == "" {
		scope = "project"
	}
	if scope != "global" && scope != "project" {
		return report, fmt.Errorf("Unsupported skills scope: %s", scope)
	}
	if o.DryRun {
		report.Clients = selected
		report.Status = "would-install"
		return report, nil
	}
	if !filepath.IsAbs(s.Workspace) {
		return report, fmt.Errorf("Rex projection workspace must be absolute")
	}
	timeout := s.Timeout
	if timeout == 0 {
		timeout = 30 * time.Second
	}
	if timeout < 0 {
		return report, fmt.Errorf("Rex timeout cannot be negative")
	}
	supported, err := s.Runtime.supported(ctx, s.Workspace, timeout)
	if err != nil {
		return report, err
	}
	supportedSet := map[string]bool{}
	for _, id := range supported {
		supportedSet[id] = true
	}
	skipped := []string{}
	for _, id := range selected {
		if supportedSet[id] {
			report.Clients = append(report.Clients, id)
		} else {
			skipped = append(skipped, id)
		}
	}
	if len(skipped) > 0 {
		if len(supported) == 0 {
			return report, fmt.Errorf("bundled rex-harness does not support any AIOS client projection(s): %s", strings.Join(skipped, ", "))
		}
		if s.Output != nil {
			fmt.Fprintf(s.Output, "[warn] skipping unsupported client projection(s): %s\n", strings.Join(skipped, ", "))
		}
	}
	// Authentication immediately precedes canonical client construction. Keep the
	// frozen Go client/process dependencies; no replacement from the peer closure.
	if err = s.Runtime.authenticate(ctx); err != nil {
		return report, err
	}
	client, err := rex.NewClient(rex.Config{Executable: s.Runtime.Executable, Args: []string{filepath.Join(s.Runtime.PackageRoot, "bin/rex-harness.mjs")}, Root: s.Workspace, Timeout: timeout})
	if err != nil {
		return report, err
	}
	for _, id := range report.Clients {
		if err = ctx.Err(); err != nil {
			return report, err
		}
		if err = s.Runtime.authenticate(ctx); err != nil {
			return report, err
		}
		target, e := s.target(ctx, id, scope)
		if e != nil {
			return report, e
		}
		raw, e := client.Call(ctx, "projection.install", map[string]any{"client": id, "targetRoot": target})
		if e != nil {
			return report, e
		}
		result, e := report.add(raw, id)
		if e != nil {
			return report, e
		}
		if s.Output != nil {
			fmt.Fprintf(s.Output, "[rex] %s workflow skills: %s\n", id, result.Status)
		}
	}
	if report.Status == "conflicts" {
		return report, &Incomplete{Report: report}
	}
	return report, nil
}
