package standards

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	native "github.com/rexleimo/aios/packages/aios-native/internal/process"
)

func TestMain(m *testing.M) {
	if native.Worker() {
		return
	}
	os.Exit(m.Run())
}

func touchFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0600); err != nil {
		t.Fatal(err)
	}
}

func TestResolveInstallationRootLayouts(t *testing.T) {
	t.Run("dist-native-plat-arch-with-rex-harness-marker", func(t *testing.T) {
		root := t.TempDir()
		touchFile(t, filepath.Join(root, "rex-harness", "src", "index.mjs"), "")
		exe := filepath.Join(root, "dist", "native", "win32-x64", "aios-native.exe")
		touchFile(t, exe, "")

		if got := resolveInstallationRoot(exe); got != root {
			t.Fatalf("want %s, got %s", root, got)
		}
	})

	t.Run("dist-native-flat-with-rex-harness-marker", func(t *testing.T) {
		root := t.TempDir()
		touchFile(t, filepath.Join(root, "rex-harness", "src", "index.mjs"), "")
		exe := filepath.Join(root, "dist", "native", "aios-native")
		touchFile(t, exe, "")

		if got := resolveInstallationRoot(exe); got != root {
			t.Fatalf("want %s, got %s", root, got)
		}
	})

	t.Run("dist-native-plat-arch-with-scripts-marker", func(t *testing.T) {
		root := t.TempDir()
		touchFile(t, filepath.Join(root, "scripts", "aios-standards.mjs"), "")
		exe := filepath.Join(root, "dist", "native", "linux-arm64", "aios-native")
		touchFile(t, exe, "")

		if got := resolveInstallationRoot(exe); got != root {
			t.Fatalf("want %s, got %s", root, got)
		}
	})

	t.Run("layout-inference-without-markers", func(t *testing.T) {
		root := t.TempDir()
		platExe := filepath.Join(root, "dist", "native", "darwin-arm64", "aios-native")
		if got := resolveInstallationRoot(platExe); got != root {
			t.Fatalf("plat-arch layout: want %s, got %s", root, got)
		}
		flatExe := filepath.Join(root, "dist", "native", "aios-native")
		if got := resolveInstallationRoot(flatExe); got != root {
			t.Fatalf("flat layout: want %s, got %s", root, got)
		}
	})
}

func TestRunResolvesRootWithoutAIOSRootDirEnv(t *testing.T) {
	root := t.TempDir()
	touchFile(
		t,
		filepath.Join(root, "rex-harness", "src", "index.mjs"),
		"export async function runStandardsArgs(args){ process.stdout.write('resolved:' + args.join(',')); return 0; }\n",
	)
	fakeExe := filepath.Join(root, "dist", "native", "win32-x64", "aios-native.exe")
	touchFile(t, fakeExe, "")

	t.Setenv("AIOS_ROOT_DIR", "")
	origExec := executablePath
	executablePath = func() (string, error) { return fakeExe, nil }
	t.Cleanup(func() { executablePath = origExec })

	var stdout, stderr bytes.Buffer
	err := Run(context.Background(), []string{"--rule", "fileLines"}, Config{
		WorkspaceRoot: root,
		Output:        &stdout,
		Error:         &stderr,
	})
	if err != nil {
		t.Fatalf("Run failed: %v (stderr=%q)", err, stderr.String())
	}
	if !strings.Contains(stdout.String(), "resolved:check,--rule,fileLines") {
		t.Fatalf("unexpected stdout: %q", stdout.String())
	}
}
