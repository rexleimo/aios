package initialization_test

import (
	"context"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	p "github.com/rexleimo/aios/packages/aios-native/cmd/aios-native/cli/surfaces/producers"
	i "github.com/rexleimo/aios/packages/aios-native/cmd/aios-native/cli/surfaces/producers/initialization"
	c "github.com/rexleimo/aios/packages/aios-native/cmd/aios-native/cli/surfaces/producers/initialization/compression"
	l "github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/application/projections/lifecycle"
)

func TestCompressionCommandsAndVerificationPathsContracts(t *testing.T) {
	root := t.TempDir()
	home := filepath.Join(root, "home")

	cmd := c.CavemanWindowsInstallCommand()
	for _, needle := range []string{"$ErrorActionPreference = 'Stop'", "JuliusBrussee/caveman/main/install.ps1", "powershell.exe -NoProfile -ExecutionPolicy Bypass -File $installer", "Remove-Item -LiteralPath $installer"} {
		if !strings.Contains(cmd, needle) {
			t.Fatalf("Caveman Windows install script missing %q:\n%s", needle, cmd)
		}
	}

	defaultPaths := c.CavemanVerificationPaths(home, root, map[string]string{})
	wantDefault := []c.VerificationPath{
		{Label: "Claude plugin cache", Path: filepath.Join(home, ".claude", "plugins/cache/caveman")},
		{Label: "Claude skill", Path: filepath.Join(home, ".claude", "skills/caveman")},
		{Label: "Codex skill", Path: filepath.Join(home, ".codex", "skills/caveman")},
		{Label: "Gemini skill", Path: filepath.Join(home, ".gemini", "skills/caveman")},
		{Label: "Opencode skill", Path: filepath.Join(home, ".config", "opencode", "skills/caveman")},
		{Label: "repo shared skill", Path: filepath.Join(root, ".agents/skills/caveman")},
		{Label: "repo Codex skill", Path: filepath.Join(root, ".codex/skills/caveman")},
		{Label: "repo Claude skill", Path: filepath.Join(root, ".claude/skills/caveman")},
	}
	if !reflect.DeepEqual(defaultPaths, wantDefault) {
		t.Fatalf("default verification paths changed:\nwant=%+v\ngot=%+v", wantDefault, defaultPaths)
	}

	customEnv := map[string]string{
		"XDG_CONFIG_HOME": filepath.Join(root, "xdg"),
		"CLAUDE_HOME":     filepath.Join(root, "customClaude"),
		"CODEX_HOME":      "relative-ignored",
	}
	customPaths := c.CavemanVerificationPaths(home, root, customEnv)
	wantCustom := []c.VerificationPath{
		{Label: "Claude plugin cache", Path: filepath.Join(root, "customClaude", "plugins/cache/caveman")},
		{Label: "Claude skill", Path: filepath.Join(root, "customClaude", "skills/caveman")},
		{Label: "Codex skill", Path: filepath.Join(home, ".codex", "skills/caveman")},
		{Label: "Gemini skill", Path: filepath.Join(home, ".gemini", "skills/caveman")},
		{Label: "Opencode skill", Path: filepath.Join(root, "xdg", "opencode", "skills/caveman")},
		{Label: "repo shared skill", Path: filepath.Join(root, ".agents/skills/caveman")},
		{Label: "repo Codex skill", Path: filepath.Join(root, ".codex/skills/caveman")},
		{Label: "repo Claude skill", Path: filepath.Join(root, ".claude/skills/caveman")},
	}
	if !reflect.DeepEqual(customPaths, wantCustom) {
		t.Fatalf("custom verification paths changed:\nwant=%+v\ngot=%+v", wantCustom, customPaths)
	}

	wantRTK := map[string]string{
		"claude":   "rtk init -g",
		"codex":    "rtk init -g --codex",
		"gemini":   "rtk init -g --gemini",
		"opencode": "rtk init -g --opencode",
		"hermes":   "rtk init -g --agent hermes",
		"grok":     "rtk init -g --agent grok",
		"pi":       "",
		"zcode":    "",
		"qoder":    "",
		"unknown":  "",
	}
	for agent, want := range wantRTK {
		if got := c.RTKInitCommand(agent); got != want {
			t.Fatalf("RTK init mapping for %s: got=%q want=%q", agent, got, want)
		}
	}
}

// These controls verify the consumer boundary, not a substitute Browser owner
// or proof that its public runtime has composed with this different source epoch.
func TestBrowserContractOptionsAndDiagnosticControls(t *testing.T) {
	calls := [][]string{}
	payload := `{"migrationResult":{"errors":0},"mode":"none"}`
	browser := p.Browser{Run: func(ctx context.Context, args []string, out io.Writer) error {
		calls = append(calls, append([]string{}, args...))
		_, err := io.WriteString(out, "canonical log\n"+payload+"\n")
		return err
	}}
	o := l.Options{Client: "codex", Scope: "project", WrapMode: "off", InstallMode: "link", DryRun: true, SkipPlaywrightInstall: true, Force: true}
	if err := browser.Install(context.Background(), o); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(calls[0], []string{"install", "--json", "--dry-run", "--skip-playwright-install"}) {
		t.Fatal("unsupported lifecycle options forwarded to Browser", calls)
	}
	payload = `{"errors":2,"warnings":1}`
	err := browser.Doctor(context.Background(), o)
	var diagnostic *p.BrowserDiagnostic
	if !errors.As(err, &diagnostic) || string(diagnostic.Report) != payload {
		t.Fatal("nil Browser run error hid actual doctor errors", err)
	}
	if !reflect.DeepEqual(calls[1], []string{"doctor", "--json", "--dry-run", "--fix"}) {
		t.Fatal(calls)
	}
	payload = `{"migrationResult":{"errors":0},"piBridge":{"status":"error","reason":"owner unavailable"}}`
	if err = browser.Install(context.Background(), l.Options{}); !errors.As(err, &diagnostic) {
		t.Fatal("Pi error became ready", err)
	}
	payload = `{"errors":0}`
	if err = browser.Apply(context.Background(), i.Request{Options: l.Options{DryRun: true}}); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(calls[len(calls)-1], []string{"mcp-migrate", "--json", "--dry-run"}) {
		t.Fatal(calls)
	}
	prior := len(calls)
	if err = browser.Uninstall(context.Background(), o); err == nil || len(calls) != prior {
		t.Fatal("unimplemented destructive Browser uninstall invoked")
	}
	for _, raw := range []string{"null", "{}", "{broken"} {
		payload = raw
		if err = browser.Doctor(context.Background(), o); err == nil {
			t.Fatal("invalid public Browser report accepted", raw)
		}
	}
	cause := &os.PathError{Op: "read", Path: "user-config", Err: fs.ErrNotExist}
	browser.Run = func(context.Context, []string, io.Writer) error { return cause }
	if err = browser.Install(context.Background(), o); err != cause || strings.Contains(err.Error(), "repository-local browser MCP is unavailable") {
		t.Fatal("unrelated missing file was relabeled runtime absence", err)
	}
}
