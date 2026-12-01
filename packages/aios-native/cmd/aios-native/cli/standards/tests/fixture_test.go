package standards_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/rexleimo/aios/packages/aios-native/cmd/aios-native/cli"
	"github.com/rexleimo/aios/packages/aios-native/internal/process"
)

func TestMain(m *testing.M) {
	if process.Worker() {
		return
	}
	os.Exit(m.Run())
}

func repository(t *testing.T) string {
	t.Helper()
	dir, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return filepath.Clean(filepath.Join(dir, "..", ".."))
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			t.Fatal("native module not found")
		}
		dir = parent
	}
}

func write(t *testing.T, file, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(file), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, []byte(content), 0600); err != nil {
		t.Fatal(err)
	}
}

func git(t *testing.T, root string, args ...string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "git", append([]string{"-C", root}, args...)...)
	if output, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("fixture git %v: %v: %s", args, err, output)
	}
}

func fixture(t *testing.T, configured, wide, tracked bool) string {
	t.Helper()
	root := filepath.Join(t.TempDir(), "项目 with spaces")
	write(t, filepath.Join(root, "src", "a.mjs"), "export const value = 1;\n")
	if configured {
		write(t, filepath.Join(root, "config", "standards.json"), `{"budgets":{}}`)
	}
	if wide {
		for i := 0; i < 9; i++ {
			write(t, filepath.Join(root, "wide", fmt.Sprintf("entry-%d.mjs", i)), "export const value = 1;\n")
		}
	}
	if tracked {
		git(t, root, "init", "--quiet")
		git(t, root, "add", "-A")
	}
	t.Setenv("AIOS_ROOT_DIR", repository(t))
	t.Setenv("AIOS_PROJECT_ROOT", root)
	return root
}

type result struct {
	Out, Err string
	Code     int
}

func oracle(t *testing.T, root string, args []string) result {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "node", append([]string{filepath.Join(repository(t), "scripts", "aios-standards.mjs")}, args...)...)
	cmd.Dir = root
	var out, diagnostic bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &diagnostic
	err := cmd.Run()
	code := 0
	if err != nil {
		var exit *exec.ExitError
		if !errors.As(err, &exit) {
			t.Fatalf("source oracle unavailable: %v", err)
		}
		code = exit.ExitCode()
	}
	return result{out.String(), diagnostic.String(), code}
}

func native(ctx context.Context, args []string, input io.Reader) result {
	var out, diagnostic bytes.Buffer
	err := cli.Run(ctx, append([]string{"standards"}, args...), input, &out, &diagnostic)
	code := 0
	if err != nil {
		code = 1
		var status interface{ ExitCode() int }
		if errors.As(err, &status) {
			code = status.ExitCode()
		}
		if err.Error() != "" {
			fmt.Fprintln(&diagnostic, err.Error())
		}
	}
	return result{out.String(), diagnostic.String(), code}
}

func compare(t *testing.T, root string, args []string) {
	t.Helper()
	want := oracle(t, root, args)
	got := native(context.Background(), args, nil)
	if got != want {
		t.Fatalf("standards %q\nwant %#v\ngot  %#v", args, want, got)
	}
}
