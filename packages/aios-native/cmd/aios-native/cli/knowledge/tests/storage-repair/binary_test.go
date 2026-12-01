package repair_test

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"github.com/rexleimo/aios/packages/aios-native/internal/process"
)

func TestMain(m *testing.M) {
	if process.Worker() {
		return
	}
	os.Exit(runWithProductionBinary(m))
}

// The repository's build --check runs Go tests before producing the root
// executable. Build an owned actual main when no caller supplied one.
func runWithProductionBinary(m *testing.M) (code int) {
	if os.Getenv("MEMO_STORAGE_REPAIR_BINARY") != "" {
		return m.Run()
	}
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		fmt.Fprintln(os.Stderr, "INFRA: repair fixture source unavailable")
		return 2
	}
	module := filepath.Dir(file)
	for {
		if _, err := os.Stat(filepath.Join(module, "go.mod")); err == nil {
			break
		}
		parent := filepath.Dir(module)
		if parent == module {
			fmt.Fprintln(os.Stderr, "INFRA: repair fixture module unavailable")
			return 2
		}
		module = parent
	}
	directory, err := os.MkdirTemp(os.TempDir(), "aios-memo-repair-main-")
	if err != nil {
		fmt.Fprintln(os.Stderr, "INFRA: repair binary directory:", err)
		return 2
	}
	defer func() {
		if err := os.RemoveAll(directory); err != nil {
			fmt.Fprintln(os.Stderr, "INFRA: repair binary cleanup:", err)
			code = 2
		}
	}()
	suffix := ""
	if runtime.GOOS == "windows" {
		suffix = ".exe"
	}
	binary := filepath.Join(directory, "actual-main"+suffix)
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	var output bytes.Buffer
	env := append(os.Environ(), "GOTOOLCHAIN=local", "GOWORK=off", "GOFLAGS=-mod=readonly", "CGO_ENABLED=0", "GOPROXY=off", "GOSUMDB=off")
	child, cleanup, err := process.Start(ctx, process.Spec{
		Path: filepath.Join(runtime.GOROOT(), "bin", "go"+suffix),
		Args: []string{"build", "-mod=readonly", "-o", binary, "./cmd/aios-native"}, Cwd: module, Env: env,
	}, &output, &output)
	if err == nil {
		err = child.Wait()
		cleanup()
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "INFRA: actual repair main build: %v\n%s", err, output.String())
		return 2
	}
	if err := os.Setenv("MEMO_STORAGE_REPAIR_BINARY", binary); err != nil {
		fmt.Fprintln(os.Stderr, "INFRA: repair binary environment:", err)
		return 2
	}
	defer os.Unsetenv("MEMO_STORAGE_REPAIR_BINARY")
	return m.Run()
}
