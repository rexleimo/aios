package compression_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	c "github.com/rexleimo/aios/packages/aios-native/cmd/aios-native/cli/surfaces/producers/initialization/compression"
)

type observationExecutor struct {
	versions    map[string]string
	calls       []string
	failInstall bool
}

func (e *observationExecutor) Capture(ctx context.Context, command string, args []string, timeout time.Duration) (c.Capture, error) {
	if err := ctx.Err(); err != nil {
		return c.Capture{}, err
	}
	e.calls = append(e.calls, command+" "+strings.Join(args, " "))
	text, ok := e.versions[command]
	if !ok {
		return c.Capture{Status: 1, Started: true}, nil
	}
	if command == "where.exe" || command == "which" {
		return c.Capture{Status: 0, Started: true, Stdout: text}, nil
	}
	return c.Capture{Status: 0, Started: true, Stdout: text}, nil
}
func (e *observationExecutor) Script(ctx context.Context, script string, timeout time.Duration) (bool, error) {
	if err := ctx.Err(); err != nil {
		return false, err
	}
	e.calls = append(e.calls, script)
	return !e.failInstall, nil
}

type answer struct {
	value string
	calls int
}

func (a *answer) Confirm(ctx context.Context, q string) (string, error) {
	a.calls++
	return a.value, ctx.Err()
}
func setup(t *testing.T, installed bool) (c.Config, *observationExecutor) {
	t.Helper()
	root := t.TempDir()
	e := &observationExecutor{versions: map[string]string{}}
	config := c.Config{Home: filepath.Join(root, "home"), Workspace: filepath.Join(root, "project"), Environment: map[string]string{}, Platform: "win32", Arch: "amd64", Executor: e}
	if installed {
		e.versions["rtk"] = "rtk 0.99.0"
		file := filepath.Join(config.Home, ".codex/skills/caveman")
		if err := os.MkdirAll(file, 0700); err != nil {
			t.Fatal(err)
		}
	}
	return config, e
}
func TestDecliningConsentCannotEnterInstallOrHeadroom(t *testing.T) {
	config, e := setup(t, false)
	consent := &answer{value: " no "}
	config.Consent = consent
	s, err := c.New(config)
	if err != nil {
		t.Fatal(err)
	}
	result, err := s.Ensure(context.Background(), c.Options{Agents: []string{"codex", "gemini"}, YesHeadroomMCP: true})
	if err != nil {
		t.Fatal(err)
	}
	if consent.calls != 1 || len(e.calls) != 1 || e.calls[0] != "rtk --version" || result.RTK != "missing" || result.HeadroomMCP["gemini-cli"] != "pending-smoke" {
		t.Fatal("decline lost source consent boundary", result, e.calls, consent.calls)
	}
}
func TestAlreadyInstalledRTKAndCavemanStillCheckHeadroomAndInitAgents(t *testing.T) {
	config, e := setup(t, true)
	e.versions["headroom"] = "headroom 0.32.0"
	s, err := c.New(config)
	if err != nil {
		t.Fatal(err)
	}
	result, err := s.Ensure(context.Background(), c.Options{Agents: []string{"codex", "pi", "hermes"}})
	if err != nil {
		t.Fatal(err)
	}
	if result.RTK != "installed" || result.Caveman != "installed" || result.Headroom != "unsupported-version" {
		t.Fatal(result)
	}
	if e.calls[len(e.calls)-2] != "rtk init -g --codex" || e.calls[len(e.calls)-1] != "rtk init -g --agent hermes" {
		t.Fatal(e.calls)
	}
	for _, call := range e.calls {
		if strings.Contains(call, "Invoke-WebRequest") || strings.Contains(call, "tool install") {
			t.Fatal("existing tools entered installer", e.calls)
		}
	}
}
func TestInstalledHeadroomRequiresActualMCPRegistrationOwner(t *testing.T) {
	config, e := setup(t, true)
	e.versions["headroom"] = "headroom 0.31.0"
	e.versions["where.exe"] = filepath.Join(config.Home, "headroom.exe") + "\n"
	s, err := c.New(config)
	if err != nil {
		t.Fatal(err)
	}
	result, err := s.Ensure(context.Background(), c.Options{Agents: []string{"gemini"}})
	var missing *c.MissingOwner
	if !errors.As(err, &missing) || missing.Operation != "Headroom MCP registrations" || result.Headroom != "installed" {
		t.Fatal(result, err)
	}
}
func TestExplicitConsentInstallFailureAndDryRunStayObservable(t *testing.T) {
	for _, dry := range []bool{false, true} {
		t.Run(map[bool]string{true: "dry", false: "failure"}[dry], func(t *testing.T) {
			config, e := setup(t, false)
			e.failInstall = true
			s, err := c.New(config)
			if err != nil {
				t.Fatal(err)
			}
			result, err := s.Ensure(context.Background(), c.Options{DryRun: dry, YesCompressionTools: true})
			if err != nil {
				t.Fatal(err)
			}
			if dry {
				if result.RTK != "missing" || result.Caveman != "missing" {
					t.Fatal(result)
				}
				for _, call := range e.calls {
					if strings.Contains(call, "Invoke-WebRequest") || strings.Contains(call, "cargo install") {
						t.Fatal("preview installed", e.calls)
					}
				}
			} else if result.RTK != "failed" || result.Caveman != "failed" {
				t.Fatal(result)
			}
		})
	}
}
func TestPrecancelledToolsDoNotEnterExecutor(t *testing.T) {
	config, e := setup(t, false)
	s, err := c.New(config)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err = s.Ensure(ctx, c.Options{YesCompressionTools: true}); !errors.Is(err, context.Canceled) || len(e.calls) != 0 {
		t.Fatal(err, e.calls)
	}
}

type timeoutExecutor struct {
	calls []string
}

func (te *timeoutExecutor) Capture(_ context.Context, command string, args []string, _ time.Duration) (c.Capture, error) {
	te.calls = append(te.calls, command+" "+strings.Join(args, " "))
	return c.Capture{Status: -1, Started: true, TimedOut: true}, nil
}

func (te *timeoutExecutor) Script(_ context.Context, script string, _ time.Duration) (bool, error) {
	te.calls = append(te.calls, script)
	return false, nil
}

func TestTimedOutRTKProbeIsInconclusiveAndNeverEntersConsentOrInstall(t *testing.T) {
	te := &timeoutExecutor{}
	config, _ := setup(t, false)
	config.Executor = te
	consent := &answer{value: "y"}
	config.Consent = consent

	s, err := c.New(config)
	if err != nil {
		t.Fatal(err)
	}

	result, err := s.Ensure(context.Background(), c.Options{Agents: []string{"codex"}})

	var pt *c.ProbeTimeout
	if !errors.As(err, &pt) || pt.Command != "rtk" {
		t.Fatalf("expected ProbeTimeout for rtk, got %v", err)
	}
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("expected DeadlineExceeded, got %v", err)
	}

	var mo *c.MissingOwner
	if errors.As(err, &mo) {
		t.Fatal("unexpected MissingOwner error")
	}

	if result.RTK != "inconclusive" {
		t.Fatalf("expected RTK inconclusive, got %q", result.RTK)
	}
	if consent.calls != 0 {
		t.Fatalf("expected no consent calls, got %d", consent.calls)
	}
	if len(te.calls) != 1 || te.calls[0] != "rtk --version" {
		t.Fatalf("unexpected executor calls: %v", te.calls)
	}
}
