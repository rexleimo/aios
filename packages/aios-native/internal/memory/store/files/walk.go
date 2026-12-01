package files

import (
	"context"
	"os"
	"path/filepath"
	"sort"

	"github.com/rexleimo/aios/packages/aios-native/internal/memory/icu"
)

type Predicate func(context.Context, string, os.DirEntry) (bool, error)

func Entries(dir, icuDirectory string) ([]os.DirEntry, error) {
	entries, err := DirectoryEntries(dir)
	if err != nil || len(entries) < 2 {
		return entries, err
	}
	u, err := icu.NewWithDirectory(icuDirectory)
	if err != nil {
		return nil, err
	}
	defer u.Close()
	sort.SliceStable(entries, func(i, j int) bool { return u.Compare(entries[i].Name(), entries[j].Name()) < 0 })
	return entries, u.Err()
}

func DirectoryEntries(dir string) ([]os.DirEntry, error) {
	entries, err := os.ReadDir(dir)
	if os.IsNotExist(err) {
		if info, statErr := os.Stat(dir); statErr != nil || info.IsDir() {
			return []os.DirEntry{}, nil
		}
	}
	return entries, err
}
func Walk(ctx context.Context, root, icuDirectory string, predicate Predicate) ([]string, error) {
	output := []string{}
	var visit func(string) error
	visit = func(dir string) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		entries, err := Entries(dir, icuDirectory)
		if err != nil {
			return err
		}
		for _, entry := range entries {
			file := filepath.Join(dir, entry.Name())
			if entry.IsDir() {
				if err = visit(file); err != nil {
					return err
				}
			} else if entry.Type().IsRegular() {
				keep := true
				if predicate != nil {
					keep, err = predicate(ctx, file, entry)
					if err != nil {
						return err
					}
				}
				if keep {
					output = append(output, file)
				}
			}
		}
		return nil
	}
	err := visit(root)
	return output, err
}
