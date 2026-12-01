package skills

import (
	"context"
	"os"
	"path/filepath"
	"sort"
	"strings"

	app "github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/application/skills"
)

type Store struct {
	CWD string
	IO  interface{ Write([]byte) (int, error) }
}

func (Store) Exists(file string) bool { _, err := os.Stat(file); return err == nil }
func (Store) Read(ctx context.Context, file string) ([]byte, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return os.ReadFile(file)
}
func (Store) List(ctx context.Context, folder string) ([]app.DirectoryEntry, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	entries, err := os.ReadDir(folder)
	if err != nil {
		return nil, err
	}
	result := []app.DirectoryEntry{}
	for _, entry := range entries {
		result = append(result, app.DirectoryEntry{Name: entry.Name(), Directory: entry.IsDir()})
	}
	return result, nil
}
func (Store) ReadTree(ctx context.Context, folder string) (app.Tree, error) {
	tree := app.Tree{}
	err := filepath.WalkDir(folder, func(file string, entry os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		if file == folder {
			return nil
		}
		relative, err := filepath.Rel(folder, file)
		if err != nil {
			return err
		}
		info, err := entry.Info()
		if err != nil {
			return err
		}
		item := app.TreeEntry{Directory: entry.IsDir(), Mode: uint32(info.Mode().Perm())}
		if !item.Directory {
			item.Raw, err = os.ReadFile(file)
			if err != nil {
				return err
			}
			if entry.Type()&os.ModeSymlink != 0 {
				item.Link, err = os.Readlink(file)
				if err != nil {
					return err
				}
			}
		}
		tree[filepath.ToSlash(relative)] = item
		return nil
	})
	return tree, err
}
func (Store) Write(ctx context.Context, file string, raw []byte) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(file), 0755); err != nil {
		return err
	}
	return os.WriteFile(file, raw, 0644)
}
func (Store) RemoveTree(ctx context.Context, folder string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	return os.RemoveAll(folder)
}
func (store Store) ReplaceTree(ctx context.Context, folder string, tree app.Tree) error {
	if err := store.RemoveTree(ctx, folder); err != nil {
		return err
	}
	if err := os.MkdirAll(folder, 0755); err != nil {
		return err
	}
	paths := []string{}
	for key := range tree {
		paths = append(paths, key)
	}
	sort.Slice(paths, func(i, j int) bool {
		left, right := strings.Count(paths[i], "/"), strings.Count(paths[j], "/")
		if left != right {
			return left < right
		}
		return paths[i] < paths[j]
	})
	for _, key := range paths {
		if err := ctx.Err(); err != nil {
			return err
		}
		item := tree[key]
		file := filepath.Join(folder, filepath.FromSlash(key))
		mode := os.FileMode(item.Mode)
		if mode == 0 {
			mode = 0644
		}
		if item.Directory {
			if err := os.MkdirAll(file, mode); err != nil {
				return err
			}
			continue
		}
		if err := os.MkdirAll(filepath.Dir(file), 0755); err != nil {
			return err
		}
		if item.Link != "" {
			if err := os.Symlink(item.Link, file); err != nil {
				return err
			}
		} else if err := os.WriteFile(file, item.Raw, mode); err != nil {
			return err
		}
	}
	return nil
}
