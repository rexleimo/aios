// Package mutation owns content-free workspace observations and changed-file ledgers.
package mutation

import (
	"bytes"
	"context"
	"errors"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strings"

	"github.com/rexleimo/aios/packages/aios-native/internal/memory/icu"
	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
)

type GitObservation struct {
	ExitCode int      `json:"exitCode"`
	Paths    []string `json:"paths"`
	Error    string   `json:"error"`
	Stderr   string   `json:"stderr"`
}
type GitChanges struct {
	Available    bool
	Paths        []string
	Observations []GitObservation
}
type IgnoredRoots struct {
	Available   bool
	Roots       []string
	Observation GitObservation
}

func normalize(v string) string {
	return strings.TrimLeft(strings.TrimPrefix(strings.ReplaceAll(text16.TrimSpace(v), `\`, "/"), "./"), "/")
}
func key(v string) string {
	v = filepath.Clean(v)
	if runtime.GOOS == "windows" {
		v = text16.RootLower(v)
	}
	return v
}
func contained(root, target string) bool {
	relative, err := filepath.Rel(root, target)
	return err == nil && relative != ".." && !strings.HasPrefix(relative, ".."+string(filepath.Separator)) && !filepath.IsAbs(relative)
}
func Sort(values []string, library string) ([]string, error) {
	out := append([]string{}, values...)
	if len(out) < 2 {
		return out, nil
	}
	engine, err := icu.NewWithDirectory(library)
	if err != nil {
		return nil, err
	}
	defer engine.Close()
	sort.SliceStable(out, func(i, j int) bool { return engine.Compare(out[i], out[j]) < 0 })
	return out, engine.Err()
}
func Unique(values []string, library string) ([]string, error) {
	out := []string{}
	seen := map[string]bool{}
	for _, v := range values {
		v = normalize(v)
		if v != "" && !seen[v] {
			seen[v] = true
			out = append(out, v)
		}
	}
	return Sort(out, library)
}
func git(ctx context.Context, root string, args ...string) GitObservation {
	// Original Git observations inherit the host environment, independently of
	// state-root overrides supplied to the delivery service.
	command := exec.CommandContext(ctx, "git", args...)
	command.Dir = root
	var out, stderr bytes.Buffer
	command.Stdout = &out
	command.Stderr = &stderr
	err := command.Run()
	result := GitObservation{Paths: []string{}, Error: "", Stderr: text16.TrimSpace(text16.DecodeUTF8(stderr.Bytes()))}
	if err != nil {
		result.ExitCode = 1
		var status *exec.ExitError
		if errors.As(err, &status) {
			result.ExitCode = status.ExitCode()
		} else {
			result.Error = err.Error()
		}
	}
	for _, p := range strings.Split(text16.DecodeUTF8(out.Bytes()), "\x00") {
		if p = normalize(p); p != "" {
			result.Paths = append(result.Paths, p)
		}
	}
	return result
}
func Changed(ctx context.Context, root, library string) (GitChanges, error) {
	out := GitChanges{Available: true, Paths: []string{}, Observations: []GitObservation{}}
	for _, args := range [][]string{{"diff", "--name-only", "-z", "--"}, {"diff", "--cached", "--name-only", "-z", "--"}, {"ls-files", "--others", "--exclude-standard", "-z"}} {
		observation := git(ctx, root, args...)
		if err := ctx.Err(); err != nil {
			return out, err
		}
		out.Observations = append(out.Observations, observation)
		out.Available = out.Available && observation.ExitCode == 0 && observation.Error == ""
		out.Paths = append(out.Paths, observation.Paths...)
	}
	var err error
	out.Paths, err = Unique(out.Paths, library)
	return out, err
}
func Ignored(ctx context.Context, root, library string) (IgnoredRoots, error) {
	observation := git(ctx, root, "ls-files", "--others", "--ignored", "--exclude-standard", "--directory", "-z")
	out := IgnoredRoots{Roots: []string{}, Observation: observation}
	if err := ctx.Err(); err != nil {
		return out, err
	}
	if observation.ExitCode != 0 || observation.Error != "" {
		return out, nil
	}
	root, _ = filepath.Abs(root)
	candidates := []string{}
	seen := map[string]bool{}
	for _, raw := range observation.Paths {
		p := filepath.Join(root, strings.TrimRight(normalize(raw), "/"))
		if !contained(root, p) {
			out.Observation.Error = "git ignored root escapes workspace: " + raw
			return out, nil
		}
		if !seen[key(p)] {
			seen[key(p)] = true
			candidates = append(candidates, p)
		}
	}
	ordered, err := Sort(candidates, library)
	if err != nil {
		return out, err
	}
	sort.SliceStable(ordered, func(i, j int) bool { return len(text16.Units(ordered[i])) < len(text16.Units(ordered[j])) })
	for _, candidate := range ordered {
		nested := false
		for _, ancestor := range ordered {
			if key(ancestor) != key(candidate) && contained(ancestor, candidate) {
				nested = true
				break
			}
		}
		if !nested {
			relative, _ := filepath.Rel(root, candidate)
			if relative == "" {
				relative = "."
			}
			out.Roots = append(out.Roots, normalize(relative))
		}
	}
	out.Available = true
	return out, nil
}
