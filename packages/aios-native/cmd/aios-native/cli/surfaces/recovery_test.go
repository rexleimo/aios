package surfaces_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	cli "github.com/rexleimo/aios/packages/aios-native/cmd/aios-native/cli/surfaces"
	initialization "github.com/rexleimo/aios/packages/aios-native/cmd/aios-native/cli/surfaces/producers/initialization"
	update "github.com/rexleimo/aios/packages/aios-native/cmd/aios-native/cli/surfaces/producers/update"
	adapter "github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/adapters/distribution"
	d "github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/application/distribution"
	l "github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/application/projections/lifecycle"
)

type recoveryReleases struct{}

func (recoveryReleases) List(context.Context, string) ([]d.Release, error) {
	return []d.Release{{Tag: "v2.0.0", Version: "2.0.0"}}, nil
}

func isolatedInitConfig(t *testing.T, output, stderr io.Writer, input io.ReadCloser) cli.Config {
	t.Helper()
	root := t.TempDir()
	workspace := filepath.Join(root, "workspace")
	home := filepath.Join(root, "home")
	install := filepath.Join(root, "install")
	for _, directory := range []string{workspace, home, install} {
		if err := os.MkdirAll(directory, 0700); err != nil {
			t.Fatal(err)
		}
	}
	return cli.Config{ProjectRoot: workspace, InstallRoot: install, Output: output, Error: stderr, Input: input, Initialization: &initialization.Config{Home: home, Homes: map[string]string{"codex": filepath.Join(home, ".codex")}, Environment: map[string]string{"PATH": "", "HOME": home, "USERPROFILE": home, "AIOS_HOME": filepath.Join(home, ".aios"), "AIOS_PROJECT_STATE_DIR": filepath.Join(workspace, ".aios")}}}
}

func TestActualDefaultInitUsesCanonicalMemoryAndPreservesMissingOwners(t *testing.T) {
	for _, args := range [][]string{{"--agent", "codex", "--json"}, {"--all", "--json"}} {
		t.Run(strings.Join(args, " "), func(t *testing.T) {
			var output, stderr bytes.Buffer
			config := isolatedInitConfig(t, &output, &stderr, io.NopCloser(strings.NewReader("n\n")))
			err := cli.Run(context.Background(), "init", args, config)
			if err == nil {
				t.Fatal("incomplete actual default Init claimed success")
			}
			var result struct {
				Initialization initialization.Report
				Error          string
			}
			if decodeErr := json.Unmarshal(output.Bytes(), &result); decodeErr != nil {
				t.Fatalf("Init JSON polluted by consent/logs: %v %s", decodeErr, output.String())
			}
			if result.Initialization.Complete || !result.Initialization.WorkspaceCreated || result.Error == "" {
				t.Fatalf("missing real initialization facts: %+v error=%v", result, err)
			}
			if args[0] == "--agent" {
				if len(result.Initialization.Agents) != 1 || result.Initialization.Agents[0] != "codex" {
					t.Fatal("explicit agent lost", result.Initialization.Agents)
				}
				if _, readErr := os.ReadFile(filepath.Join(config.ProjectRoot, "AGENTS.md")); readErr != nil {
					t.Fatal("actual marker not applied", readErr)
				}
			} else if strings.Join(result.Initialization.Agents, ",") != "claude,codex,gemini,opencode,hermes,grok,pi,zcode,qoder" {
				t.Fatal("explicit --all became detection", result.Initialization.Agents)
			}
			if !strings.Contains(stderr.String(), "是否自动安装") {
				t.Fatal("real owned terminal consent was not used", stderr.String())
			}
			if _, statErr := os.Stat(filepath.Join(config.ProjectRoot, ".aios")); statErr != nil {
				t.Fatal("canonical workspace persistence absent", statErr)
			}
			t.Logf("actual-default-init agents=%v workspaceCreated=%t markers=%d missing=%v complete=%t cause=%v", result.Initialization.Agents, result.Initialization.WorkspaceCreated, len(result.Initialization.Markers), result.Initialization.Missing, result.Initialization.Complete, err)
		})
	}
}

type initConsentBarrier struct {
	bytes.Buffer
	once  sync.Once
	ready chan struct{}
}

func (w *initConsentBarrier) Write(raw []byte) (int, error) {
	n, err := w.Buffer.Write(raw)
	if strings.Contains(string(raw), "是否自动安装") {
		w.once.Do(func() { close(w.ready) })
	}
	return n, err
}
func TestActualInitCancellationClosesOwnedConsentInput(t *testing.T) {
	input, writer := io.Pipe()
	defer input.Close()
	defer writer.Close()
	var output bytes.Buffer
	stderr := &initConsentBarrier{ready: make(chan struct{})}
	config := isolatedInitConfig(t, &output, stderr, input)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan error, 1)
	go func() { done <- cli.Run(ctx, "init", []string{"--agent", "codex", "--json"}, config) }()
	select {
	case <-stderr.ready:
	case err := <-done:
		t.Fatalf("consent did not begin: %v %s", err, stderr.String())
	case <-time.After(10 * time.Second):
		t.Fatal("actual consent barrier timeout")
	}
	cancel()
	select {
	case err := <-done:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("cancellation lost: %v", err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("owned terminal reader did not join")
	}
}

func TestInitConsentFlagsPreviewStaysReadOnly(t *testing.T) {
	var output, stderr bytes.Buffer
	config := isolatedInitConfig(t, &output, &stderr, io.NopCloser(strings.NewReader("")))
	err := cli.Run(context.Background(), "init", []string{"--all", "--agent", "codex", "--yes", "--yes-compression-tools", "--yes-headroom-mcp", "--pi-compat-self-heal", "--dry-run", "--json"}, config)
	if err != nil {
		t.Fatal(err)
	}
	entries, err := os.ReadDir(config.ProjectRoot)
	if err != nil || len(entries) != 0 {
		t.Fatal("preview wrote native Init state", entries, err)
	}
}

type recoveryTransport struct{ native string }

func copyRecoveryRuntime(source, target string) error {
	return filepath.WalkDir(source, func(file string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.Type()&os.ModeSymlink != 0 {
			return fmt.Errorf("unexpected artifact symlink")
		}
		relative, err := filepath.Rel(source, file)
		if err != nil {
			return err
		}
		out := filepath.Join(target, relative)
		if entry.IsDir() {
			return os.MkdirAll(out, 0700)
		}
		raw, err := os.ReadFile(file)
		if err != nil {
			return err
		}
		return os.WriteFile(out, raw, 0700)
	})
}
func (r recoveryTransport) Stage(ctx context.Context, release d.Release, target string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := copyRecoveryRuntime(r.native, filepath.Join(target, "dist", "native")); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(target, "VERSION"), []byte(release.Version+"\n"), 0600)
}

type recoveryFiles struct {
	adapter.Store
	install, fault string
	faults         int
}

func (f *recoveryFiles) Inventory(ctx context.Context, name string) ([]d.File, error) {
	source := strings.Contains(name, "-retired-") && filepath.Base(name) == ".aios"
	readback := name == filepath.Join(f.install, ".aios")
	if f.fault == "inventory" && source || f.fault == "readback" && readback {
		f.faults++
		return nil, syscall.EACCES
	}
	return f.Store.Inventory(ctx, name)
}
func (f *recoveryFiles) Copy(ctx context.Context, source, target string) error {
	if f.fault == "copy" && strings.Contains(source, "-retired-") && filepath.Base(source) == ".aios" {
		f.faults++
		return syscall.EACCES
	}
	return f.Store.Copy(ctx, source, target)
}

func TestPublicUpdateRecoveryPreservesActualOutcome(t *testing.T) {
	native := os.Getenv("AIOS_RECOVERY_NATIVE_DIRECTORY")
	if native == "" {
		t.Fatal("actual source-bound native artifact input required")
	}
	for _, fault := range []string{"inventory", "copy", "readback"} {
		for _, jsonOutput := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/json=%t", fault, jsonOutput), func(t *testing.T) {
				root := t.TempDir()
				install := filepath.Join(root, "install")
				workspace := filepath.Join(root, "workspace")
				staging := filepath.Join(root, "staging")
				for _, p := range []string{filepath.Join(install, ".aios"), workspace, staging} {
					if err := os.MkdirAll(p, 0700); err != nil {
						t.Fatal(err)
					}
				}
				original := []byte("original recovery material\n")
				if err := os.WriteFile(filepath.Join(install, ".aios", "state.json"), original, 0600); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(filepath.Join(install, "VERSION"), []byte("1.0.0\n"), 0600); err != nil {
					t.Fatal(err)
				}
				files := &recoveryFiles{install: install, fault: fault}
				var output, stderr bytes.Buffer
				producer := update.New(update.Config{Releases: recoveryReleases{}, Transport: recoveryTransport{native}, Artifacts: adapter.NativeRuntime{}, Files: files, TempRoot: staging, ProjectRoot: workspace, Output: &output, Error: &stderr, Environment: os.Environ()})
				args := []string{"--self-update", "--components", "skills"}
				if jsonOutput {
					args = append(args, "--json")
				}
				err := cli.Run(context.Background(), "update", args, cli.Config{ProjectRoot: workspace, InstallRoot: install, Output: &output, Error: &stderr, Update: producer})
				var recovery *d.ReplacementError
				if !errors.As(err, &recovery) || !errors.Is(err, syscall.EACCES) {
					t.Fatalf("lost real recovery cause: %v stdout=%s stderr=%s", err, output.String(), stderr.String())
				}
				out := recovery.Outcome
				if out.Phase != "restore" || out.Retired == "" || out.RestoreComplete || out.CleanupEligible || !out.PartialNewTree || files.faults != 1 {
					t.Fatalf("outcome %+v faults=%d", out, files.faults)
				}
				saved, readErr := os.ReadFile(filepath.Join(out.Retired, ".aios", "state.json"))
				if readErr != nil || !bytes.Equal(saved, original) {
					t.Fatalf("recovery material lost: %s %v", saved, readErr)
				}
				if !strings.Contains(err.Error(), out.Retired) || !strings.Contains(err.Error(), "phase=restore") {
					t.Fatalf("text caller lost phase/location: %v", err)
				}
				if jsonOutput {
					var response struct {
						Command  string
						OK       bool
						Recovery d.Outcome
						Error    string
					}
					if e := json.Unmarshal(output.Bytes(), &response); e != nil {
						t.Fatalf("JSON caller: %v %s", e, output.String())
					}
					if response.Command != "update" || response.OK || response.Recovery.Phase != out.Phase || response.Recovery.Retired != out.Retired || response.Error == "" {
						t.Fatalf("public JSON lost recovery: %+v", response)
					}
				} else if output.Len() != 0 {
					t.Fatalf("unexpected success output: %s", output.String())
				}
				t.Logf("actual-native-update-recovery fault=%s json=%t phase=%s recovery=%s retainedSHAInput=original causeEACCES=true retries=0", fault, jsonOutput, out.Phase, out.Retired)
			})
		}
	}
}

func TestRexProjectionModeFlagAndDefaults(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	runJSON := func(command string, args ...string) l.Plan {
		t.Helper()
		var out, stderr bytes.Buffer
		service := l.Service{ProjectRoot: root}
		if err := cli.Run(ctx, command, args, cli.Config{ProjectRoot: root, InstallRoot: root, Output: &out, Error: &stderr, Lifecycle: &service}); err != nil {
			t.Fatalf("%s %v failed: %v stderr=%s", command, args, err, stderr.String())
		}
		var plan l.Plan
		if err := json.Unmarshal(out.Bytes(), &plan); err != nil {
			t.Fatalf("decode plan JSON failed: %v raw=%s", err, out.String())
		}
		return plan
	}

	setupDefault := runJSON("setup", "--dry-run", "--json")
	if setupDefault.Options.RexProjectionMode != "full" || strings.Contains(setupDefault.Preview, "--rex-projection-mode") {
		t.Fatalf("unexpected default setup plan: %+v", setupDefault)
	}
	setupEntry := runJSON("setup", "--dry-run", "--json", "--rex-projection-mode", "entry-only")
	if setupEntry.Options.RexProjectionMode != "entry-only" || !strings.Contains(setupEntry.Preview, "--rex-projection-mode entry-only") {
		t.Fatalf("unexpected entry-only setup plan: %+v", setupEntry)
	}
	updateDefault := runJSON("update", "--dry-run", "--json")
	if updateDefault.Options.RexProjectionMode != "auto" || strings.Contains(updateDefault.Preview, "--rex-projection-mode") {
		t.Fatalf("unexpected default update plan: %+v", updateDefault)
	}
	updateEntry := runJSON("update", "--dry-run", "--json", "--rex-projection-mode", "entry-only")
	if updateEntry.Options.RexProjectionMode != "entry-only" || !strings.Contains(updateEntry.Preview, "--rex-projection-mode entry-only") {
		t.Fatalf("unexpected entry-only update plan: %+v", updateEntry)
	}
	var uninstallOut, uninstallErr bytes.Buffer
	uninstallSvc := l.Service{ProjectRoot: root}
	if err := cli.Run(ctx, "uninstall", []string{"--rex-projection-mode", "full"}, cli.Config{ProjectRoot: root, InstallRoot: root, Output: &uninstallOut, Error: &uninstallErr, Lifecycle: &uninstallSvc}); err == nil {
		t.Fatal("expected uninstall to reject --rex-projection-mode")
	}
}
