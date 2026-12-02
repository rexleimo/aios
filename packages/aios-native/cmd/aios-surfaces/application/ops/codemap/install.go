package codemap

import (
	"context"
	"fmt"
	"math"
	"path/filepath"
	"strings"
	"time"

	v "github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/application/configuration/values"
	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
)

func (s *Service) Install(ctx context.Context, r InstallRequest) ([]CommandResult, error) {
	processes := []CommandResult{}
	root := s.project(r.ProjectRoot)
	if r.Client == "" {
		r.Client = "all"
	}
	selected, err := s.clients(r.Client)
	if err != nil {
		return processes, err
	}
	s.log("[1/8] Checking uv in PATH")
	if !s.Commands.Exists(ctx, "uv") {
		return processes, fmt.Errorf("Missing required command: uv. Install uv first:\n  curl -LsSf https://astral.sh/uv/install.sh | sh\n  or: brew install uv")
	}
	s.log("OK   uv found")
	s.log("[2/8] Verifying code-review-graph via uvx")
	if !s.Commands.Exists(ctx, "uvx") {
		return processes, fmt.Errorf("code-review-graph is not available via uvx. Verify your uv/uvx installation and network access.")
	}
	version, err := s.Commands.Capture(ctx, "uvx", []string{"code-review-graph", "--version"}, root)
	processes = append(processes, version)
	if err != nil || version.Status != 0 {
		return processes, fmt.Errorf("code-review-graph is not available via uvx. Verify your uv/uvx installation and network access.")
	}
	crgVersion := text16.TrimSpace(version.Stdout)
	display := crgVersion
	if display == "" {
		display = "available"
	}
	s.log("OK   code-review-graph version: %s", display)
	s.log("[3/8] Building graph")
	graph := filepath.Join(root, ".code-review-graph")
	graphExists := s.Files.Exists(graph)
	stale, age, behind := false, 0.0, 0.0
	if mtime, ok := s.Files.ModifiedMillis(filepath.Join(graph, "graph.db")); ok && s.Commands.Exists(ctx, "git") {
		head, headErr := s.Commands.Capture(ctx, "git", []string{"log", "-1", "--format=%ct"}, root)
		processes = append(processes, head)
		if headErr == nil && head.Status == 0 {
			seconds := text16.ParseNumber(text16.TrimSpace(head.Stdout))
			if !math.IsNaN(seconds) && !math.IsInf(seconds, 0) && seconds > 0 {
				now := time.Now()
				if s.Clock != nil {
					now = s.Clock.Now()
				}
				stale = mtime < seconds*1000
				age = math.Max(0, math.Floor((float64(now.UnixMilli())-mtime)/86400000))
				behind = math.Max(0, math.Floor((seconds*1000-mtime)/86400000))
			}
		}
	}
	if !graphExists || stale {
		if stale {
			s.log("WARN graph is stale: built %.0f day(s) ago, %.0f day(s) behind HEAD; rebuilding", age, behind)
		} else {
			s.log("+ uvx code-review-graph build")
		}
		if r.DryRun {
			s.log("[dry-run] skipped: uvx code-review-graph build")
		} else {
			if !s.Commands.Exists(ctx, "uvx") {
				return processes, fmt.Errorf("Missing required command: uvx. Install uv first: https://docs.astral.sh/uv/getting-started/installation/")
			}
			s.log("+ uvx code-review-graph build")
			built, buildErr := s.Commands.Capture(ctx, "uvx", []string{"code-review-graph", "build"}, root)
			processes = append(processes, built)
			if s.IO != nil {
				_, _ = fmt.Fprint(s.IO, built.Stdout)
				_, _ = fmt.Fprint(s.IO, built.Stderr)
			}
			if buildErr != nil {
				return processes, buildErr
			}
			if built.Status != 0 {
				return processes, fmt.Errorf("Command failed (%d): uvx code-review-graph build", built.Status)
			}
		}
	} else {
		s.log("OK   graph data directory exists, skipping build")
	}
	s.log("[4/8] Injecting MCP config into clients")
	injected := []string{}
	for _, target := range s.Declarations.Targets {
		if !selected[target.ClientKey] {
			continue
		}
		file := s.targetPath(root, target)
		if file == "" || !target.CreateIfMissing && !s.Files.Exists(file) {
			continue
		}
		status, reason, writeErr := s.inject(ctx, root, file, target, r.DryRun)
		if writeErr != nil {
			return processes, writeErr
		}
		if status == "error" {
			s.log("ERR  codemap MCP inject failed for %s: %s", file, reason)
		} else {
			s.log("OK   codemap MCP %s: %s (%s)", status, file, target.ClientKey)
		}
		injected = append(injected, target.ClientKey)
	}
	s.log("[5/8] Installing opencode plugin")
	opencode := false
	for _, client := range injected {
		opencode = opencode || client == "opencode"
	}
	home := s.Homes["opencode"]
	if opencode && (r.DryRun || s.Commands.Exists(ctx, "opencode") || s.Files.Exists(home)) {
		if err := s.plugin(ctx, home, r.DryRun); err != nil {
			return processes, err
		}
	} else {
		s.log("SKIP opencode not detected, skipping plugin install")
	}
	s.log("[6/8] Writing state file")
	now := time.Now()
	if s.Clock != nil {
		now = s.Clock.Now()
	}
	clients := v.NewArray()
	for _, client := range injected {
		clients.Items = append(clients.Items, v.NewString(client))
	}
	if crgVersion == "" {
		crgVersion = "unknown"
	}
	state := v.NewObject(v.Field("version", v.NewNumber(1)), v.Field("installedAt", v.NewString(now.UTC().Format("2006-01-02T15:04:05.000Z"))), v.Field("runtime", v.NewString("uvx")), v.Field("crgVersion", v.NewString(crgVersion)), v.Field("graphBuilt", v.NewBool(!graphExists || s.Files.Exists(graph))), v.Field("clients", clients))
	statePath := filepath.Join(root, ".aios", "codemap.json")
	if r.DryRun {
		s.log("PLAN codemap would write state to %s", statePath)
	} else {
		raw, err := state.Encode("  ", false)
		if err != nil {
			return processes, err
		}
		if err = s.Files.Write(ctx, statePath, append(raw, '\n')); err != nil {
			return processes, err
		}
		s.log("OK   codemap state written to %s", statePath)
	}
	s.log("[7/8] Updating client instruction files")
	if err := s.instructions(ctx, root, selected, r.DryRun); err != nil {
		return processes, err
	}
	s.log("[8/8] Syncing skills from skill-sources to client dirs")
	if !s.Files.Exists(filepath.Join(s.RootDir, "skill-sources")) {
		s.log("SKIP skill-sources/ not found, skipping skill sync")
	} else if r.DryRun {
		s.log("[dry-run] skipped: syncGeneratedSkills({ rootDir })")
	} else if s.Skills == nil {
		s.log("[warn] skill sync failed: canonical skill sync owner unavailable")
	} else {
		stats, err := s.Skills.Sync(ctx, s.RootDir)
		if err != nil {
			s.log("[warn] skill sync failed: %s", err.Error())
		} else {
			totals := map[string]float64{}
			for _, row := range stats.Get("results").Items {
				for _, key := range []string{"installed", "updated", "reused", "removed"} {
					totals[key] += row.Get(key).Numeric
				}
			}
			s.log("OK   skills synced: installed=%.0f updated=%.0f reused=%.0f removed=%.0f", totals["installed"], totals["updated"], totals["reused"], totals["removed"])
		}
	}
	s.log("Codemap install complete.")
	return processes, nil
}
func (s *Service) clients(raw string) (map[string]bool, error) {
	known := map[string]bool{}
	for _, row := range s.Declarations.Targets {
		known[row.ClientKey] = true
	}
	if raw == "all" {
		return known, nil
	}
	selected := map[string]bool{}
	for _, client := range strings.Split(raw, ",") {
		client = text16.RootLower(text16.TrimSpace(client))
		if !known[client] {
			return nil, fmt.Errorf("Unsupported codemap client: %s", raw)
		}
		selected[client] = true
	}
	return selected, nil
}
