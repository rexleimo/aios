package lifecycle_test

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"
	"time"

	disk "github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/adapters/distribution"
	commands "github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/adapters/runtime/process"
	d "github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/application/distribution"
	native "github.com/rexleimo/aios/packages/aios-native/internal/process"
)

func TestMain(m *testing.M) {
	if native.Worker() {
		return
	}
	os.Exit(m.Run())
}

func TestActualFreshAuthenticatedGoReexec(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	base := t.TempDir()
	install := filepath.Join(base, "install space")
	workspace := filepath.Join(base, "workspace")
	home := filepath.Join(base, "home")
	for _, dir := range []string{workspace, home} {
		if err := os.MkdirAll(dir, 0700); err != nil {
			t.Fatal(err)
		}
	}
	platform, arch := runtime.GOOS, runtime.GOARCH
	if platform == "windows" {
		platform = "win32"
	}
	if arch == "amd64" {
		arch = "x64"
	}
	binaryName := "aios-native"
	if runtime.GOOS == "windows" {
		binaryName += ".exe"
	}
	target := filepath.Join(install, "dist/native", platform+"-"+arch)
	if err := os.MkdirAll(target, 0700); err != nil {
		t.Fatal(err)
	}
	binary := filepath.Join(target, binaryName)
	moduleRoot, err := filepath.Abs("../../../..")
	if err != nil {
		t.Fatal(err)
	}
	build := exec.CommandContext(ctx, "go", "build", "-o", binary, "./cmd/aios-native")
	build.Dir = moduleRoot
	if output, err := build.CombinedOutput(); err != nil {
		t.Fatalf("actual Go CLI build: %v\n%s", err, output)
	}
	raw, err := os.ReadFile(binary)
	if err != nil {
		t.Fatal(err)
	}
	hash := sha256.Sum256(raw)
	manifest, _ := json.Marshal(map[string]any{"schemaVersion": 1, "runtime": "aios-native", "platform": platform, "arch": arch, "services": []string{"shell"}, "commands": []string{"cli"}, "binarySha256": hex.EncodeToString(hash[:])})
	put(t, target, "capabilities.json", string(manifest))
	environment := []string{}
	for _, entry := range os.Environ() {
		key, _, _ := strings.Cut(entry, "=")
		switch strings.ToUpper(key) {
		case "HOME", "USERPROFILE", "AIOS_PROJECT_ROOT", "AIOS_PROJECT_STATE_DIR", "AIOS_HOME", "AIOS_ROOT", "AIOS_ROOT_DIR", "AIOS_INSTALL_DIR":
			continue
		}
		environment = append(environment, entry)
	}
	environment = append(environment, "HOME="+home, "USERPROFILE="+home, "AIOS_PROJECT_ROOT="+workspace, "AIOS_HOME="+home, "AIOS_ROOT=/fixture/old", "AIOS_ROOT_DIR=/fixture/old")
	before := identity(t, base)
	var stdout, stderr bytes.Buffer
	artifact := disk.NativeRuntime{}
	runner := &commands.Reexec{Artifacts: artifact, Output: &stdout, Error: &stderr}
	err = d.Reexec(ctx, artifact, runner, install, workspace, []string{"--client", "codex", "--dry-run"}, environment)
	t.Logf("fresh binary=%s sha256=%s stdout=%q stderr=%q settlement=%+v", binary, hex.EncodeToString(hash[:]), stdout.String(), stderr.String(), runner.Settlement)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(stdout.String(), "[preview] update components:") || strings.Contains(stdout.String(), "/fixture/old") || !reflect.DeepEqual(before, identity(t, base)) {
		t.Fatal("fresh entry/retained bytes mismatch")
	}
}
