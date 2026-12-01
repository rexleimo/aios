package initialization_test

import (
	"context"
	"encoding/json"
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

func TestCompressionCommandsAndVerificationPathsAgainstOriginal(t *testing.T) {
	root := t.TempDir()
	home := filepath.Join(root, "home")
	agents := []string{"claude", "codex", "gemini", "opencode", "hermes", "grok", "pi", "zcode", "qoder", "unknown"}
	for _, env := range []map[string]string{{}, {"XDG_CONFIG_HOME": filepath.Join(root, "xdg"), "CLAUDE_HOME": filepath.Join(root, "customClaude"), "CODEX_HOME": "relative-ignored"}} {
		want := oracle(t, map[string]any{"operation": "compression-pure", "workspace": root, "home": home, "env": env, "agents": agents})
		if want.Error != nil {
			t.Fatal(want.Error)
		}
		var result struct {
			CavemanCommand string
			Paths          []c.VerificationPath
			RTK            []*string
		}
		if err := json.Unmarshal(want.Result, &result); err != nil {
			t.Fatal(err)
		}
		if c.CavemanWindowsInstallCommand() != result.CavemanCommand {
			t.Fatalf("source Caveman script changed:\nwant=%q\ngot=%q", result.CavemanCommand, c.CavemanWindowsInstallCommand())
		}
		if !reflect.DeepEqual(c.CavemanVerificationPaths(home, root, env), result.Paths) {
			t.Fatal("source discovery roots changed", result.Paths)
		}
		for index, agent := range agents {
			got := c.RTKInitCommand(agent)
			if result.RTK[index] == nil {
				if got != "" {
					t.Fatal("unsupported agent init fabricated", agent)
				}
			} else if got != *result.RTK[index] {
				t.Fatal("RTK argument mapping changed", agent, got, *result.RTK[index])
			}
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
