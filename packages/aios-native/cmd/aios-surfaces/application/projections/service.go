package projections

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"time"

	c "github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/application/configuration"
	v "github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/application/configuration/values"
	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
)

type Files interface {
	Snapshot(context.Context, string) (c.Snapshot, error)
	Write(context.Context, string, []byte) error
	Remove(context.Context, string) error
}
type Service struct {
	Files Files
	Clock c.Clock
}
type Request struct {
	RootDir, Client, Tier, Mode, MetadataPath string
	Operations                                []Operation
	ManagedTargets                            []string
	Repair                                    Repair
	DryRun                                    bool
}

func (s *Service) Apply(ctx context.Context, request Request) (*v.Value, error) {
	result := v.NewObject(v.Field("client", v.NewString(request.Client)), v.Field("tier", v.NewString(request.Tier)))
	for _, key := range []string{"installed", "updated", "reused", "skipped", "removed"} {
		result.Set(key, v.NewNumber(0))
	}
	if s.Files == nil {
		return result, fmt.Errorf("native projection filesystem unavailable")
	}
	backups := []c.Snapshot{}
	seen := map[string]bool{}
	committed := map[string]c.Snapshot{}
	capture := func(snapshot c.Snapshot) {
		file := snapshot.Path
		if seen[file] {
			return
		}
		seen[file] = true
		backups = append(backups, snapshot)
	}
	rollback := func() error {
		cleanupContext := context.WithoutCancel(ctx)
		for i := len(backups) - 1; i >= 0; i-- {
			snapshot := backups[i]
			current, err := s.Files.Snapshot(cleanupContext, snapshot.Path)
			if err != nil {
				return err
			}
			if sameSnapshot(current, snapshot) {
				continue
			}
			if !sameSnapshot(current, committed[snapshot.Path]) {
				return fmt.Errorf("native projection compensation conflict; retained caller changes at %s", snapshot.Path)
			}
			err = writeProjection(cleanupContext, s.Files, current, snapshot.Raw, !snapshot.Exists)
			if err != nil {
				return err
			}
		}
		return nil
	}
	failed := func(err error) (*v.Value, error) {
		if rollbackErr := rollback(); rollbackErr != nil {
			return result, errors.Join(err, rollbackErr)
		}
		return result, err
	}
	for _, operation := range request.Operations {
		file := operation.TargetPath
		if !filepath.IsAbs(file) {
			file = filepath.Join(request.RootDir, file)
		}
		snapshot, err := s.Files.Snapshot(ctx, file)
		if err != nil {
			return failed(err)
		}
		rendered, err := Render(text16.DecodeUTF8(snapshot.Raw), snapshot.Exists, operation, request.Mode == "uninstall", request.Repair)
		if err != nil {
			return failed(err)
		}
		if rendered.Status != "reused" && rendered.Status != "skipped" && !request.DryRun {
			capture(snapshot)
			next := []byte(text16.UTF8(rendered.Text))
			committed[file] = c.Snapshot{Path: file, Exists: !rendered.Remove, Raw: next}
			if rendered.Remove {
				committed[file] = c.Snapshot{Path: file}
			}
			err = writeProjection(ctx, s.Files, snapshot, next, rendered.Remove)
			if err != nil {
				return failed(err)
			}
		}
		result.Set(rendered.Status, v.NewNumber(result.Get(rendered.Status).Numeric+1))
	}
	if request.DryRun {
		return result, nil
	}
	if request.MetadataPath == "" {
		return failed(fmt.Errorf("native projection metadataPath is required"))
	}
	metadataOriginal, err := s.Files.Snapshot(ctx, request.MetadataPath)
	if err != nil {
		return failed(err)
	}
	capture(metadataOriginal)
	if request.Mode == "uninstall" {
		committed[request.MetadataPath] = c.Snapshot{Path: request.MetadataPath}
		err = writeProjection(ctx, s.Files, metadataOriginal, nil, true)
	} else {
		now := time.Now()
		if s.Clock != nil {
			now = s.Clock.Now()
		}
		targets := v.NewArray()
		for _, target := range request.ManagedTargets {
			if target = text16.TrimSpace(target); target != "" {
				targets.Items = append(targets.Items, v.NewString(target))
			}
		}
		metadata := v.NewObject(v.Field("schemaVersion", v.NewNumber(1)), v.Field("managedBy", v.NewString("aios")), v.Field("kind", v.NewString("native-sync")), v.Field("client", v.NewString(text16.TrimSpace(request.Client))), v.Field("tier", v.NewString(text16.TrimSpace(request.Tier))), v.Field("managedTargets", targets), v.Field("generatedAt", v.NewString(now.UTC().Format("2006-01-02T15:04:05.000Z"))), v.Field("aiosVersion", v.NewString("")))
		var raw []byte
		raw, err = metadata.Encode("  ", false)
		if err == nil {
			raw = append(raw, '\n')
			committed[request.MetadataPath] = c.Snapshot{Path: request.MetadataPath, Exists: true, Raw: raw}
			err = writeProjection(ctx, s.Files, metadataOriginal, raw, false)
		}
	}
	if err != nil {
		return failed(err)
	}
	return result, nil
}
