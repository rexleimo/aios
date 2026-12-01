package compression

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"time"
)

type VerificationPath struct {
	Label string `json:"label"`
	Path  string `json:"path"`
}

func CavemanVerificationPaths(home, cwd string, env map[string]string) []VerificationPath {
	absolute := func(key, fallback string) string {
		value := strings.TrimSpace(env[key])
		if value != "" && filepath.IsAbs(value) {
			return value
		}
		return fallback
	}
	xdg := absolute("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	claude := absolute("CLAUDE_HOME", filepath.Join(home, ".claude"))
	codex := absolute("CODEX_HOME", filepath.Join(home, ".codex"))
	gemini := absolute("GEMINI_HOME", filepath.Join(home, ".gemini"))
	opencode := absolute("OPENCODE_HOME", filepath.Join(xdg, "opencode"))
	return []VerificationPath{{"Claude plugin cache", filepath.Join(claude, "plugins/cache/caveman")}, {"Claude skill", filepath.Join(claude, "skills/caveman")}, {"Codex skill", filepath.Join(codex, "skills/caveman")}, {"Gemini skill", filepath.Join(gemini, "skills/caveman")}, {"Opencode skill", filepath.Join(opencode, "skills/caveman")}, {"repo shared skill", filepath.Join(cwd, ".agents/skills/caveman")}, {"repo Codex skill", filepath.Join(cwd, ".codex/skills/caveman")}, {"repo Claude skill", filepath.Join(cwd, ".claude/skills/caveman")}}
}

const cavemanWindows = `$ErrorActionPreference = 'Stop'
    $installer = Join-Path ([System.IO.Path]::GetTempPath()) ('caveman-install-' + [guid]::NewGuid().ToString('N') + '.ps1')
    try {
      Invoke-WebRequest -Uri 'https://raw.githubusercontent.com/JuliusBrussee/caveman/main/install.ps1' -OutFile $installer -UseBasicParsing
      & powershell.exe -NoProfile -ExecutionPolicy Bypass -File $installer
      if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }
    } finally {
      Remove-Item -LiteralPath $installer -Force -ErrorAction SilentlyContinue
    }`

func CavemanWindowsInstallCommand() string { return cavemanWindows }
func (s *Service) cavemanInstalled() bool {
	for _, check := range CavemanVerificationPaths(s.config.Home, s.config.Workspace, s.config.Environment) {
		if _, err := os.Stat(check.Path); err == nil {
			return true
		}
	}
	return false
}
func (s *Service) installCaveman(ctx context.Context) (bool, error) {
	script := "curl -fsSL https://raw.githubusercontent.com/JuliusBrussee/caveman/main/install.sh | bash"
	if s.config.Platform == "win32" {
		script = cavemanWindows
	}
	ok, err := s.config.Executor.Script(ctx, script, 180*time.Second)
	if err != nil {
		return false, err
	}
	return ok && s.cavemanInstalled(), nil
}
