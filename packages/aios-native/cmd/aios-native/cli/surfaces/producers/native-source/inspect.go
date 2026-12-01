package nativesource

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	catalog "github.com/rexleimo/aios/packages/aios-native/cmd/aios-native/cli/surfaces/producers/native-source/catalog"
	v "github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/application/configuration/values"
	p "github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/application/projections"
	l "github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/application/projections/lifecycle"
	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
)

func (s *Source) Inspect(ctx context.Context, o l.Options) error { return s.inspect(ctx, o) }

func (s *Source) inspect(ctx context.Context, o l.Options) error {
	plans, err := s.Plan(ctx, o, "install")
	if err != nil {
		return err
	}
	issues := []string{}
	manifest, err := catalog.Load(s.config.SourceRoot)
	if err != nil {
		return err
	}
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
			return metadataErr
		}
		for _, operation := range plan.Request.Operations {
			if cleanUninstalled && !strings.HasPrefix(operation.Kind, "canonical-") {
				continue
			}
			file := filepath.Join(plan.Request.RootDir, operation.TargetPath)
			raw, err := os.ReadFile(file)
			exists := err == nil
			if err != nil && !errors.Is(err, os.ErrNotExist) {
				return err
			}
			rendered, err := p.Render(text16.DecodeUTF8(raw), exists, operation, false, plan.Request.Repair)
			if err != nil {
				return err
			}
			if rendered.Status != "reused" {
				issues = append(issues, file)
			}
		}
		if cleanUninstalled {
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
		return fmt.Errorf("native projection drift: %s", strings.Join(issues, ", "))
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
		text := text16.DecodeUTF8(raw)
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
