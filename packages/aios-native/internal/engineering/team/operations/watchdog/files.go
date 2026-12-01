package watchdog

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"

	j "github.com/rexleimo/aios/packages/aios-native/internal/interception/jsonvalue"
	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
)

func entries(directory string) []os.DirEntry {
	values, err := os.ReadDir(directory)
	if err != nil {
		return nil
	}
	sort.SliceStable(values, func(a, b int) bool {
		return slices.Compare(text16.Units(values[a].Name()), text16.Units(values[b].Name())) < 0
	})
	return values
}

// Source traversal counts directories and skipped-directory roots toward its
// shared scan budget; it follows stat for mtimes but dirents for PID files.
func latestMtime(ctx context.Context, root string) float64 {
	latest, visited := float64(0), 0
	skip := map[string]bool{".git": true, "node_modules": true, ".worktrees": true, "dist": true, "coverage": true}
	var visit func(string)
	visit = func(file string) {
		if visited >= 2000 || ctx.Err() != nil {
			return
		}
		info, err := os.Stat(file)
		if err != nil {
			return
		}
		visited++
		at := float64(info.ModTime().Unix())*1000 + float64(info.ModTime().Nanosecond())/1e6
		if at > latest {
			latest = at
		}
		if !info.IsDir() || skip[filepath.Base(file)] {
			return
		}
		for _, entry := range entries(file) {
			visit(filepath.Join(file, entry.Name()))
			if visited >= 2000 {
				return
			}
		}
	}
	visit(root)
	return latest
}

func latestDispatch(directory string) j.Value {
	files := entries(directory)
	for n := len(files) - 1; n >= 0; n-- {
		entry := files[n]
		name := strings.ToLower(entry.Name())
		if !entry.Type().IsRegular() || !strings.HasPrefix(name, "dispatch-run-") || !strings.HasSuffix(name, ".json") || strings.ContainsAny(name, "\r\n\u2028\u2029") {
			continue
		}
		raw, err := os.ReadFile(filepath.Join(directory, entry.Name()))
		if err != nil {
			continue
		}
		value, err := j.Parse(raw)
		if err == nil {
			return value
		}
	}
	return j.Value{Kind: j.Null}
}

func sessionPIDs(ctx context.Context, directory string) []float64 {
	pids := []float64{}
	var visit func(string, int)
	visit = func(current string, depth int) {
		if depth > 2 || ctx.Err() != nil {
			return
		}
		for _, entry := range entries(current) {
			file := filepath.Join(current, entry.Name())
			if entry.IsDir() {
				if entry.Name() == "artifacts" || entry.Name() == "workers" || entry.Name() == "runtime" {
					visit(file, depth+1)
				}
				continue
			}
			if !entry.Type().IsRegular() || (entry.Name() != ".pid" && entry.Name() != "pid" && !strings.HasSuffix(entry.Name(), ".pid")) {
				continue
			}
			raw, err := os.ReadFile(file)
			if err != nil {
				continue
			}
			for _, value := range strings.FieldsFunc(text16.DecodeUTF8(raw), func(r rune) bool { return text16.TrimSpace(string(r)) == "" }) {
				pids = appendPID(pids, j.Str(value))
			}
		}
	}
	visit(directory, 0)
	return pids
}

func rollbackCount(ctx context.Context, directory string) int {
	count := 0
	var visit func(string)
	visit = func(current string) {
		if ctx.Err() != nil {
			return
		}
		for _, entry := range entries(current) {
			file := filepath.Join(current, entry.Name())
			if entry.IsDir() {
				visit(file)
			} else if entry.Type().IsRegular() && entry.Name() == "manifest.json" && strings.Contains(strings.ToLower(file), "pre-mutation") {
				count++
			}
		}
	}
	visit(directory)
	return count
}
