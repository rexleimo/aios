package compression

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"
	"time"
)

func RTKInitCommand(agent string) string {
	switch agent {
	case "claude":
		return "rtk init -g"
	case "codex", "gemini", "opencode":
		return "rtk init -g --" + agent
	case "hermes", "grok":
		return "rtk init -g --agent " + agent
	}
	return ""
}
func (s *Service) probe(ctx context.Context, command string) (Capture, error) {
	result, err := s.config.Executor.Capture(ctx, command, []string{"--version"}, 15*time.Second)
	if err == nil && result.TimedOut {
		return result, &ProbeTimeout{Command: command}
	}
	return result, err
}
func (s *Service) installed(ctx context.Context, command string) (bool, error) {
	result, err := s.probe(ctx, command)
	return err == nil && result.Status == 0, err
}
func (s *Service) available(ctx context.Context, command string) (bool, error) {
	result, err := s.probe(ctx, command)
	return err == nil && (result.Status == 0 || result.Started), err
}
func (s *Service) initRTK(ctx context.Context, agents []string) error {
	installed, err := s.installed(ctx, "rtk")
	if err != nil {
		return err
	}
	if !installed {
		return nil
	}
	for _, agent := range agents {
		if script := RTKInitCommand(agent); script != "" {
			_, err := s.config.Executor.Script(ctx, script, 30*time.Second)
			if err != nil {
				return err
			}
		}
	}
	return nil
}
func (s *Service) addCurrentPath(dir string) {
	separator := ":"
	if s.config.Platform == "win32" {
		separator = ";"
	}
	env := s.config.Environment
	for _, current := range strings.Split(env["PATH"], separator) {
		if filepath.Clean(current) == filepath.Clean(dir) {
			return
		}
	}
	env["PATH"] = dir + separator + env["PATH"]
}
func (s *Service) installRTK(ctx context.Context) (bool, error) {
	platform := s.config.Platform
	if platform == "darwin" {
		brew, err := s.available(ctx, "brew")
		if err != nil {
			return false, err
		}
		if brew {
			ok, err := s.config.Executor.Script(ctx, "brew install rtk", 180*time.Second)
			if err != nil {
				return false, err
			}
			if ok {
				return s.installed(ctx, "rtk")
			}
		}
	}
	if platform == "linux" || platform == "darwin" {
		ok, err := s.config.Executor.Script(ctx, "curl -fsSL https://raw.githubusercontent.com/rtk-ai/rtk/refs/heads/master/install.sh | sh", 180*time.Second)
		if err != nil {
			return false, err
		}
		if ok {
			s.addCurrentPath(filepath.Join(s.config.Environment["HOME"], ".local/bin"))
			return s.installed(ctx, "rtk")
		}
	}
	if platform == "win32" {
		if s.config.Arch == "arm64" {
			return false, nil
		}
		destination := filepath.Join(s.config.Home, ".local/bin")
		script := fmt.Sprintf(`$ErrorActionPreference = 'Stop'
$url = 'https://github.com/rtk-ai/rtk/releases/latest/download/rtk-x86_64-pc-windows-msvc.zip'
$tmp = [System.IO.Path]::GetTempFileName() + '.zip'
$dest = %s
Invoke-WebRequest -Uri $url -OutFile $tmp -UseBasicParsing
New-Item -ItemType Directory -Force -Path $dest | Out-Null
Expand-Archive -Path $tmp -DestinationPath $dest -Force
Remove-Item $tmp -Force`, psQuote(destination))
		ok, err := s.config.Executor.Script(ctx, script, 180*time.Second)
		if err != nil {
			return false, err
		}
		if ok {
			inPath := false
			for _, dir := range strings.Split(s.config.Environment["PATH"], ";") {
				if filepath.Clean(dir) == filepath.Clean(destination) {
					inPath = true
					break
				}
			}
			if !inPath {
				_, err = s.config.Executor.Script(ctx, "[Environment]::SetEnvironmentVariable('PATH', [Environment]::GetEnvironmentVariable('PATH', 'User') + "+psQuote(";"+destination)+", 'User')", 15*time.Second)
				if err != nil {
					return false, err
				}
				s.addCurrentPath(destination)
			}
			return s.installed(ctx, "rtk")
		}
	}
	cargo, err := s.available(ctx, "cargo")
	if err != nil {
		return false, err
	}
	if cargo {
		ok, err := s.config.Executor.Script(ctx, "cargo install --git https://github.com/rtk-ai/rtk", 600*time.Second)
		if err != nil {
			return false, err
		}
		if ok {
			return s.installed(ctx, "rtk")
		}
	}
	return false, nil
}
