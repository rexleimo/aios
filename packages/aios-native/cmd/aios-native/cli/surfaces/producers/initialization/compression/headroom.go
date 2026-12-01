package compression

import (
	"context"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
)

const HeadroomPackageSpec = "headroom-ai[all]>=0.31.0,<0.32.0"

var versionPattern = regexp.MustCompile(`(?:^|\s)(\d+)\.(\d+)\.(\d+)(?:\s|$)`)

func version(text string) []int {
	match := versionPattern.FindStringSubmatch(text)
	if match == nil {
		return nil
	}
	result := []int{}
	for _, raw := range match[1:] {
		n, err := strconv.Atoi(raw)
		if err != nil {
			return nil
		}
		result = append(result, n)
	}
	return result
}
func supportedHeadroom(text string) bool {
	v := version(text)
	return len(v) == 3 && v[0] == 0 && v[1] == 31
}

type HeadroomResult struct {
	Status, Executable, Version, Reason string
	Planned                             bool
}

func (s *Service) headroomInstalled(ctx context.Context) (HeadroomResult, error) {
	var result HeadroomResult
	first := ""
	for index, args := range [][]string{{"--version"}, {"--help"}, {"wrap", "--help"}, {"mcp", "serve", "--help"}} {
		capture, err := s.config.Executor.Capture(ctx, "headroom", args, 15*time.Second)
		if err != nil {
			return result, err
		}
		if index == 0 {
			first = capture.Stdout + "\n" + capture.Stderr
		}
		if capture.Status != 0 {
			return HeadroomResult{Status: "failed"}, nil
		}
	}
	if !supportedHeadroom(first) {
		return HeadroomResult{Status: "unsupported-version"}, nil
	}
	command := "which"
	if s.config.Platform == "win32" {
		command = "where.exe"
	}
	capture, err := s.config.Executor.Capture(ctx, command, []string{"headroom"}, 5*time.Second)
	if err != nil {
		return result, err
	}
	for _, line := range strings.Split(capture.Stdout, "\n") {
		line = strings.TrimSpace(line)
		if filepath.IsAbs(line) {
			result.Executable = line
			break
		}
	}
	if result.Executable == "" {
		return HeadroomResult{Status: "failed", Reason: "headroom-executable-not-found"}, nil
	}
	v := version(first)
	result.Status = "installed"
	result.Version = strconv.Itoa(v[0]) + "." + strconv.Itoa(v[1]) + "." + strconv.Itoa(v[2])
	return result, nil
}
func (s *Service) ensureHeadroom(ctx context.Context, dry bool) (HeadroomResult, error) {
	existing, err := s.probe(ctx, "headroom")
	if err != nil {
		return HeadroomResult{}, err
	}
	installedVersion := ""
	if existing.Status == 0 {
		if v := version(existing.Stdout + "\n" + existing.Stderr); v != nil {
			installedVersion = strconv.Itoa(v[0]) + "." + strconv.Itoa(v[1]) + "." + strconv.Itoa(v[2])
		}
	}
	python, err := s.probe(ctx, "python3")
	if err != nil {
		return HeadroomResult{}, err
	}
	uv, err := s.probe(ctx, "uv")
	if err != nil {
		return HeadroomResult{}, err
	}
	pipx, err := s.probe(ctx, "pipx")
	if err != nil {
		return HeadroomResult{}, err
	}
	if installedVersion != "" {
		if !supportedHeadroom(installedVersion) {
			return HeadroomResult{Status: "unsupported-version", Version: installedVersion}, nil
		}
		return s.headroomInstalled(ctx)
	}
	py := version(python.Stdout + "\n" + python.Stderr)
	if py == nil || py[0] < 3 || py[0] == 3 && py[1] < 10 {
		return HeadroomResult{Status: "unsupported-platform", Reason: "python>=3.10-required"}, nil
	}
	command := ""
	args := []string{}
	if uv.Status == 0 {
		command = "uv"
		args = []string{"tool", "install", HeadroomPackageSpec}
	} else if pipx.Status == 0 {
		command = "pipx"
		args = []string{"install", HeadroomPackageSpec}
	} else {
		return HeadroomResult{Status: "unsupported-platform", Reason: "uv-or-pipx-required"}, nil
	}
	if dry {
		return HeadroomResult{Status: "missing", Planned: true}, nil
	}
	// The source invokes the installer even in the already-installed RTK/Caveman
	// path. Consent for compression and for MCP registration remain independent.
	words := []string{command}
	quote := shellQuote
	if s.config.Platform == "win32" {
		quote = psQuote
	}
	for _, arg := range args {
		words = append(words, quote(arg))
	}
	ok, err := s.config.Executor.Script(ctx, strings.Join(words, " "), 120*time.Second)
	if err != nil {
		return HeadroomResult{}, err
	}
	if !ok {
		return HeadroomResult{Status: "failed", Reason: "headroom installer failed"}, nil
	}
	return s.headroomInstalled(ctx)
}
