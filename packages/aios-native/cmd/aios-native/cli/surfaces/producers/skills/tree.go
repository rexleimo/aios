package skills

import (
	"context"
	"os"
	"path/filepath"
	"sort"

	files "github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/adapters/filesystem/skills"
	app "github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/application/skills"
)

func copyTree(ctx context.Context, target string, tree app.Tree) error {
	if err := os.MkdirAll(target, 0755); err != nil {
		return err
	}
	names := make([]string, 0, len(tree))
	for name := range tree {
		names = append(names, name)
	}
	sort.Strings(names)
	store := files.Store{}
	for _, name := range names {
		if err := ctx.Err(); err != nil {
			return err
		}
		item := tree[name]
		file := filepath.Join(target, filepath.FromSlash(name))
		if item.Directory {
			mode := os.FileMode(item.Mode)
			if mode == 0 {
				mode = 0755
			}
			if err := os.MkdirAll(file, mode); err != nil {
				return err
			}
			continue
		}
		if item.Link != "" {
			if err := os.MkdirAll(filepath.Dir(file), 0755); err != nil {
				return err
			}
			if err := os.Symlink(item.Link, file); err != nil {
				return err
			}
			continue
		}
		if err := store.Write(ctx, file, item.Raw); err != nil {
			return err
		}
		if item.Mode != 0 {
			if err := os.Chmod(file, os.FileMode(item.Mode)); err != nil {
				return err
			}
		}
	}
	return nil
}
