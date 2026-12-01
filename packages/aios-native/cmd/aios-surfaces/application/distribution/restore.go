package distribution

import (
	"context"
	"fmt"
	"path/filepath"
	"reflect"
	"sort"
)

// This list is a source contract, not an instruction to scan external profiles.
var PreservedPaths = []string{".aios", ".browser-profiles", "mcp-server/.browser-profiles", "config/browser-profiles.json"}

func sorted(files []File) []File {
	out := append([]File{}, files...)
	sort.Slice(out, func(i, j int) bool { return out[i].Path < out[j].Path })
	return out
}

func (s Service) VerifyRestore(ctx context.Context, retired, install string) error {
	for _, relative := range PreservedPaths {
		before, err := s.Files.Inventory(ctx, filepath.Join(retired, relative))
		if err != nil {
			return fmt.Errorf("restore source %s: %w", relative, err)
		}
		if len(before) == 0 {
			continue
		}
		after, err := s.Files.Inventory(ctx, filepath.Join(install, relative))
		if err != nil {
			return fmt.Errorf("restore readback %s: %w", relative, err)
		}
		if !reflect.DeepEqual(sorted(before), sorted(after)) {
			return fmt.Errorf("restore readback mismatch: %s", relative)
		}
	}
	return nil
}

func (s Service) RestorePreserved(ctx context.Context, retired, install string) error {
	for _, relative := range PreservedPaths {
		if err := ctx.Err(); err != nil {
			return err
		}
		source := filepath.Join(retired, relative)
		inventory, err := s.Files.Inventory(ctx, source)
		if err != nil {
			return fmt.Errorf("restore source %s: %w", relative, err)
		}
		if len(inventory) == 0 {
			continue
		}
		if err = s.Files.Copy(ctx, source, filepath.Join(install, relative)); err != nil {
			return fmt.Errorf("restore-copy %s (recovery retained at %s): %w", relative, retired, err)
		}
	}
	// Originals remain in the retired tree until every item has passed readback.
	return s.VerifyRestore(ctx, retired, install)
}
