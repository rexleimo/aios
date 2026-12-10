package nativesource

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"

	catalog "github.com/rexleimo/aios/packages/aios-native/cmd/aios-native/cli/surfaces/producers/native-source/catalog"
	"github.com/rexleimo/aios/packages/aios-native/cmd/aios-native/cli/surfaces/producers/native-source/routes"
	v "github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/application/configuration/values"
	p "github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/application/projections"
	l "github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/application/projections/lifecycle"
)

func (s *Source) Inspect(ctx context.Context, o l.Options) error { return s.inspect(ctx, o) }

type DriftError struct{ paths []string }

func (e *DriftError) Error() string { return "native projection drift: " + strings.Join(e.paths, ", ") }

func (s *Source) inspect(ctx context.Context, o l.Options) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	manifest, err := catalog.Load(s.config.SourceRoot)
	if err != nil {
		return err
	}
	plans, err := s.plan(ctx, manifest, o, "install", false)
	if err != nil {
		return err
	}
	// Installations in the field may still use the release installer's launchers.
	// Verify both canonical forms so a recognized compatibility launcher is not drift.
	legacy, err := s.plan(ctx, manifest, o, "install", true)
	if err != nil {
		return err
	}
	type operationKey struct{ client, kind, path string }
	legacyOperations := make(map[operationKey]p.Operation)
	for _, plan := range legacy {
		for _, op := range plan.Request.Operations {
			if strings.HasPrefix(op.Kind, "json-") || op.Kind == routes.FileKind {
				legacyOperations[operationKey{plan.Client, op.Kind, op.TargetPath}] = op
			}
		}
	}
	issues := []string{}
	for _, plan := range p.PlanClientProjections(plans) {
		metadata, metadataErr := catalog.JSON(plan.Request.MetadataPath)
		if metadataErr != nil && !errors.Is(metadataErr, os.ErrNotExist) {
			return metadataErr
		}
		footprint, err := nativeFootprint(plan, manifest.Entries[plan.Client].Outputs)
		if err != nil {
			return err
		}
		cleanUninstalled := errors.Is(metadataErr, os.ErrNotExist) && !footprint
		if metadataErr != nil && !cleanUninstalled {
			issues = append(issues, plan.Request.MetadataPath)
		}
		for _, operation := range plan.Request.Operations {
			if cleanUninstalled && !strings.HasPrefix(operation.Kind, "canonical-") {
				continue
			}
			file := operation.TargetPath
			if !filepath.IsAbs(file) {
				file = filepath.Join(plan.Request.RootDir, file)
			}
			raw, err := os.ReadFile(file)
			exists := err == nil
			if err != nil && !errors.Is(err, os.ErrNotExist) {
				return err
			}
			rendered, err := p.Render(string(raw), exists, operation, false, plan.Request.Repair)
			if err != nil {
				return err
			}
			if rendered.Status != "reused" {
				if alternate, ok := legacyOperations[operationKey{plan.Client, operation.Kind, operation.TargetPath}]; ok {
					previous, err := p.Render(string(raw), exists, alternate, false, plan.Request.Repair)
					if err != nil {
						return err
					}
					if previous.Status == "reused" {
						continue
					}
				}
				issues = append(issues, file)
			}
		}
		if metadataErr != nil {
			continue
		}
		if !catalog.VersionOne(metadata) || catalog.String(metadata, "managedBy") != "aios" || catalog.String(metadata, "kind") != "native-sync" || catalog.String(metadata, "client") != plan.Client || catalog.String(metadata, "tier") != plan.Request.Tier {
			issues = append(issues, plan.Request.MetadataPath)
		}
		targets, err := catalog.Strings(metadata.Get("managedTargets"))
		if err != nil || strings.Join(targets, "\x00") != strings.Join(plan.Request.ManagedTargets, "\x00") {
			issues = append(issues, plan.Request.MetadataPath)
		}
	}
	if len(issues) > 0 {
		slices.Sort(issues)
		return &DriftError{paths: slices.Compact(issues)}
	}
	return nil
}

// Native doctor ignores a clean uninstalled workspace. Route checks still run;
// user instructions alone do not establish an AIOS-managed footprint.
func nativeFootprint(plan p.ClientProjection, outputs []string) (bool, error) {
	for _, operation := range plan.Request.Operations {
		if strings.HasPrefix(operation.Kind, "canonical-") {
			continue
		}
		raw, err := os.ReadFile(filepath.Join(plan.Request.RootDir, operation.TargetPath))
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return false, err
		}
		if len(raw) == 0 {
			continue
		}
		text := string(raw)
		if operation.Kind == "json-merge" {
			parsed, err := v.Parse(raw)
			if err != nil || parsed.Kind != v.Object {
				return true, nil
			}
			if parsed.Get("aiosNative") != nil {
				return true, nil
			}
			continue
		}
		managed, err := p.HasManaged(text)
		if err != nil || managed {
			return true, nil
		}
	}
	for _, relative := range outputs {
		if relative == "AGENTS.md" || relative == "CLAUDE.md" || strings.HasSuffix(relative, "settings.local.json") || strings.HasSuffix(relative, "AIOS.md") {
			continue
		}
		if _, err := os.Stat(filepath.Join(plan.Request.RootDir, relative)); err == nil {
			return true, nil
		} else if !errors.Is(err, os.ErrNotExist) {
			return false, err
		}
	}
	return false, nil
}
