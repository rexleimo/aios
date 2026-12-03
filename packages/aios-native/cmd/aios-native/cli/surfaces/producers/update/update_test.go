package update_test

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	u "github.com/rexleimo/aios/packages/aios-native/cmd/aios-native/cli/surfaces/producers/update"
	a "github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/adapters/distribution"
	p "github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/adapters/runtime/process"
	d "github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/application/distribution"
	l "github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/application/projections/lifecycle"
	native "github.com/rexleimo/aios/packages/aios-native/internal/process"
)

func TestMain(m *testing.M) {
	if native.Worker() {
		return
	}
	if len(os.Args) > 1 && os.Args[1] == "--lifecycle-cwd-child" {
		root := os.Getenv("CWD_FIXTURE_ROOT")
		source := u.GitHub{APIBase: os.Getenv("CWD_FIXTURE_API"), Repo: "fixture/repo"}
		service := u.New(u.Config{Releases: source, Transport: source, Repo: "fixture/repo", TempRoot: filepath.Join(root, "staging"), ProjectRoot: root, Environment: os.Environ(), RelocateCWD: true})
		if err := service.Apply(context.Background(), filepath.Join(root, "install space"), l.Options{}); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(35)
		}
		os.Exit(0)
	}
	if len(os.Args) > 1 && os.Args[1] == "cli" {
		if len(os.Args) < 4 || os.Args[2] != "update" || os.Args[3] != "--skip-self-update" {
			os.Exit(31)
		}
		exe, err := os.Executable()
		if err != nil {
			os.Exit(33)
		}
		root := filepath.Dir(filepath.Dir(filepath.Dir(filepath.Dir(exe))))
		for _, key := range []string{"AIOS_ROOT", "AIOS_ROOT_DIR", "AIOS_INSTALL_DIR"} {
			want := ""
			if key == "AIOS_ROOT_DIR" && os.Getenv("EXPECT_BOUND_ROOT") == "1" {
				want = root
			}
			if os.Getenv(key) != want {
				os.Exit(32)
			}
		}
		if err = os.WriteFile(filepath.Join(root, "post-installed"), []byte(strings.Join(os.Args[1:], "\n")), 0600); err != nil {
			os.Exit(34)
		}
		if os.Getenv("POST_FAILURE") == "1" {
			os.Exit(7)
		}
		os.Exit(0)
	}
	os.Exit(m.Run())
}
func hash(raw []byte) string { h := sha256.Sum256(raw); return hex.EncodeToString(h[:]) }
func write(t *testing.T, name string, raw []byte) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(name), 0700); err != nil {
		t.Fatal(err)
	}
	mode := os.FileMode(0600)
	if filepath.Base(name) == "aios-native" {
		mode = 0700
	}
	if err := os.WriteFile(name, raw, mode); err != nil {
		t.Fatal(err)
	}
}
func artifact(t *testing.T, version string) map[string][]byte {
	t.Helper()
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	binary, err := os.ReadFile(exe)
	if err != nil {
		t.Fatal(err)
	}
	platform, arch, binaryName := runtime.GOOS, runtime.GOARCH, "aios-native"
	if platform == "windows" {
		platform, binaryName = "win32", "aios-native.exe"
	}
	if arch == "amd64" {
		arch = "x64"
	}
	manifest, _ := json.Marshal(map[string]any{"schemaVersion": 1, "runtime": "aios-native", "platform": platform, "arch": arch, "binarySha256": hash(binary), "commands": []string{"cli"}, "services": []string{"shell"}})
	target := "dist/native/" + platform + "-" + arch + "/"
	return map[string][]byte{"VERSION": []byte(version + "\n"), target + binaryName: binary, target + "capabilities.json": manifest}
}
func archive(t *testing.T, files map[string][]byte) (string, []byte) {
	t.Helper()
	var out bytes.Buffer
	if runtime.GOOS != "windows" {
		compressed := gzip.NewWriter(&out)
		w := tar.NewWriter(compressed)
		for name, raw := range files {
			mode := int64(0600)
			if filepath.Base(name) == "aios-native" {
				mode = 0700
			}
			if err := w.WriteHeader(&tar.Header{Name: "aios/" + name, Mode: mode, Size: int64(len(raw))}); err != nil {
				t.Fatal(err)
			}
			if _, err := w.Write(raw); err != nil {
				t.Fatal(err)
			}
		}
		if err := w.Close(); err != nil {
			t.Fatal(err)
		}
		if err := compressed.Close(); err != nil {
			t.Fatal(err)
		}
		return "aios.tar.gz", out.Bytes()
	}
	w := zip.NewWriter(&out)
	for name, raw := range files {
		f, err := w.Create("aios/" + name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err = f.Write(raw); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return "aios.zip", out.Bytes()
}

type fixture struct {
	root, install, temp string
	source              u.GitHub
	runner              *p.Reexec
	server              *httptest.Server
}

func setup(t *testing.T, version string, files map[string][]byte, badDigest bool) fixture {
	t.Helper()
	root := t.TempDir()
	install := filepath.Join(root, "install space")
	temp := filepath.Join(root, "staging")
	if err := os.MkdirAll(temp, 0700); err != nil {
		t.Fatal(err)
	}
	for name, raw := range artifact(t, "1.0.0") {
		write(t, filepath.Join(install, name), raw)
	}
	write(t, filepath.Join(install, ".aios/memo/file/events.jsonl"), []byte("user-owned memo\n"))
	write(t, filepath.Join(install, "config/browser-profiles.json"), []byte("{\"profile\":\"retained\"}\n"))
	assetName, asset := archive(t, files)
	digest := hash(asset)
	if badDigest {
		digest = strings.Repeat("0", 64)
	}
	var server *httptest.Server
	server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.Contains(r.URL.Path, "/tags/"):
			json.NewEncoder(w).Encode(map[string]any{"tag_name": "v" + version, "assets": []any{map[string]any{"name": assetName, "browser_download_url": server.URL + "/asset", "digest": "sha256:" + digest, "size": len(asset)}}})
		case r.URL.Path == "/asset":
			w.Write(asset)
		default:
			json.NewEncoder(w).Encode([]any{map[string]any{"tag_name": "v0.9.0"}, map[string]any{"tag_name": "v" + version}, map[string]any{"tag_name": "v99.0.0", "draft": true}})
		}
	}))
	t.Cleanup(server.Close)
	auth := a.NativeRuntime{}
	return fixture{root: root, install: install, temp: temp, source: u.GitHub{APIBase: server.URL, Client: server.Client(), Repo: "fixture/repo"}, runner: &p.Reexec{Artifacts: auth}, server: server}
}
func (f fixture) service(extra []string, files d.Files) *u.Service {
	env := append(os.Environ(), "AIOS_ROOT=stale", "AIOS_ROOT_DIR=stale", "AIOS_INSTALL_DIR=stale")
	env = append(env, extra...)
	return u.New(u.Config{Releases: f.source, Transport: f.source, Artifacts: a.NativeRuntime{}, Files: files, Runner: f.runner, Repo: "fixture/repo", TempRoot: f.temp, ProjectRoot: f.root, Environment: env})
}
func assertPreserved(t *testing.T, install string) {
	t.Helper()
	for name, want := range map[string]string{".aios/memo/file/events.jsonl": "user-owned memo\n", "config/browser-profiles.json": "{\"profile\":\"retained\"}\n"} {
		raw, err := os.ReadFile(filepath.Join(install, name))
		if err != nil || string(raw) != want {
			t.Fatalf("preserved %s: %q %v", name, raw, err)
		}
	}
}
func assertStageClean(t *testing.T, f fixture) {
	t.Helper()
	rows, err := os.ReadDir(f.temp)
	if err != nil || len(rows) != 0 {
		t.Fatalf("owned stage leaked: %v %v", rows, err)
	}
}
func TestAuthenticatedUpgradeActuallyReexecutesAndPreservesState(t *testing.T) {
	f := setup(t, "2.0.0", artifact(t, "2.0.0"), false)
	err := f.service(nil, nil).Apply(context.Background(), f.install, l.Options{Components: []string{"skills"}, Client: "codex", Scope: "project", SkipDoctor: true})
	if err != nil {
		t.Fatal(err)
	}
	assertPreserved(t, f.install)
	assertStageClean(t, f)
	raw, err := os.ReadFile(filepath.Join(f.install, "VERSION"))
	if err != nil || string(raw) != "2.0.0\n" {
		t.Fatalf("replacement absent: %q %v", raw, err)
	}
	raw, err = os.ReadFile(filepath.Join(f.install, "post-installed"))
	if err != nil || !strings.Contains(string(raw), "--components\nskills") || !strings.Contains(string(raw), "--skip-doctor") {
		t.Fatalf("fresh component update absent: %q %v", raw, err)
	}
	r := f.runner.Settlement
	if !r.ReadersJoined || !r.InputJoined || !r.OwnedTreeGone || r.ChildExit != 0 {
		t.Fatalf("settlement unproven: %+v", r)
	}
	if runtime.GOOS == "windows" && (r.JobProof == nil || !r.JobProof.ResourceClean || !r.JobProof.JobClosed) {
		t.Fatalf("settlement unproven: %+v", r)
	}
	t.Logf("actual fresh runtime settlement: %+v job=%+v", r, r.JobProof)
}
func TestDefaultRunnerBindsAuthenticatedNewRoot(t *testing.T) {
	f := setup(t, "2.0.0", artifact(t, "2.0.0"), false)
	env := append(os.Environ(), "EXPECT_BOUND_ROOT=1", "AIOS_ROOT=stale", "AIOS_ROOT_DIR=stale", "AIOS_INSTALL_DIR=stale")
	service := u.New(u.Config{Releases: f.source, Transport: f.source, Repo: "fixture/repo", TempRoot: f.temp, ProjectRoot: f.root, Environment: env})
	if err := service.Apply(context.Background(), f.install, l.Options{Components: []string{"skills"}}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(f.install, "post-installed")); err != nil {
		t.Fatal(err)
	}
	assertPreserved(t, f.install)
	assertStageClean(t, f)
}
func TestDedicatedCLIProcessRelocatesItsOwnCWD(t *testing.T) {
	f := setup(t, "2.0.0", artifact(t, "2.0.0"), false)
	executable, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	env := append(os.Environ(), "CWD_FIXTURE_ROOT="+f.root, "CWD_FIXTURE_API="+f.server.URL, "EXPECT_BOUND_ROOT=1")
	var out, stderr bytes.Buffer
	child, err := native.StartOwned(context.Background(), native.Spec{Path: executable, Args: []string{"--lifecycle-cwd-child"}, Cwd: f.install, Env: env}, nil, &out, &stderr)
	if err != nil {
		t.Fatal(err)
	}
	r, waitErr := child.Wait()
	closeErr := child.Close()
	if waitErr != nil || closeErr != nil || r.ChildExit != 0 || !r.ReadersJoined || !r.InputJoined || !r.OwnedTreeGone {
		t.Fatalf("cwd update failed: %+v %v %v %s %s", r, waitErr, closeErr, out.String(), stderr.String())
	}
	if _, err = os.Stat(filepath.Join(f.install, "post-installed")); err != nil {
		t.Fatal(err)
	}
	assertPreserved(t, f.install)
	assertStageClean(t, f)
}
func TestPostFailureRetainsNewTreeAndRestoredUserData(t *testing.T) {
	f := setup(t, "2.0.0", artifact(t, "2.0.0"), false)
	err := f.service([]string{"POST_FAILURE=1"}, nil).Apply(context.Background(), f.install, l.Options{Components: []string{"native"}})
	if err == nil {
		t.Fatal("post failure reported success")
	}
	assertPreserved(t, f.install)
	assertStageClean(t, f)
	if _, err = os.Stat(filepath.Join(f.install, "post-installed")); err != nil {
		t.Fatal(err)
	}
	if f.runner.Settlement.ChildExit != 7 {
		t.Fatalf("source exit lost: %+v", f.runner.Settlement)
	}
}
func TestUnauthenticatedAssetCannotRetireExistingInstall(t *testing.T) {
	f := setup(t, "2.0.0", artifact(t, "2.0.0"), true)
	err := f.service(nil, nil).Apply(context.Background(), f.install, l.Options{})
	if err == nil || !strings.Contains(err.Error(), "SHA256") {
		t.Fatal(err)
	}
	assertPreserved(t, f.install)
	assertStageClean(t, f)
	raw, _ := os.ReadFile(filepath.Join(f.install, "VERSION"))
	if string(raw) != "1.0.0\n" {
		t.Fatal("old install changed")
	}
}
func TestArchiveTraversalCannotWriteOutsideOwnedStage(t *testing.T) {
	files := artifact(t, "2.0.0")
	files["../../escape"] = []byte("bad")
	f := setup(t, "2.0.0", files, false)
	err := f.service(nil, nil).Apply(context.Background(), f.install, l.Options{})
	if err == nil || !strings.Contains(err.Error(), "invalid release member") {
		t.Fatal(err)
	}
	if _, err = os.Stat(filepath.Join(f.root, "escape")); !os.IsNotExist(err) {
		t.Fatal("archive escaped")
	}
	assertPreserved(t, f.install)
	assertStageClean(t, f)
}

type placementFailure struct{ a.Store }

func (f placementFailure) Rename(ctx context.Context, from, to string) error {
	if strings.HasPrefix(filepath.Base(from), "aios-native-update-") {
		return fmt.Errorf("fixture placement denied")
	}
	return f.Store.Rename(ctx, from, to)
}
func TestFailedPlacementRetainsExactRecoverableTree(t *testing.T) {
	f := setup(t, "2.0.0", artifact(t, "2.0.0"), false)
	err := f.service(nil, placementFailure{}).Apply(context.Background(), f.install, l.Options{})
	if err == nil || !strings.Contains(err.Error(), "fixture placement denied") {
		t.Fatal(err)
	}
	retired, err := filepath.Glob(filepath.Join(f.root, ".install space-retired-*"))
	if err != nil || len(retired) != 1 {
		t.Fatalf("recovery lost: %v %v", retired, err)
	}
	assertPreserved(t, retired[0])
	raw, _ := os.ReadFile(filepath.Join(retired[0], "VERSION"))
	if string(raw) != "1.0.0\n" {
		t.Fatal("retired source corrupted")
	}
	assertStageClean(t, f)
}
func TestCheckIsReadOnlyAndRefusesDowngrade(t *testing.T) {
	f := setup(t, "0.9.0", artifact(t, "0.9.0"), false)
	before, err := a.Store{}.Inventory(context.Background(), f.root)
	if err != nil {
		t.Fatal(err)
	}
	plan, err := f.service(nil, nil).Check(context.Background(), f.install)
	if err != nil || plan.Available || plan.Release.Version != "0.9.0" {
		t.Fatalf("bad read plan: %+v %v", plan, err)
	}
	after, err := a.Store{}.Inventory(context.Background(), f.root)
	if err != nil {
		t.Fatal(err)
	}
	a, _ := json.Marshal(before)
	b, _ := json.Marshal(after)
	if !bytes.Equal(a, b) {
		t.Fatal("check mutated fixture")
	}
}
