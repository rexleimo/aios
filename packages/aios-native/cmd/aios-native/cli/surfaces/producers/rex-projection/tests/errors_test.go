package rexprojection_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"testing"
	"time"

	r "github.com/rexleimo/aios/packages/aios-native/cmd/aios-native/cli/surfaces/producers/rex-projection"
	l "github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/application/projections/lifecycle"
)

const fixtureEnv = "AIOS_REX_PROJECTION_TEST_FIXTURE"

// runRexProjectionFixture lets the test binary stand in for the public Rex
// process. It returns transport success with canonical projection errors, so the
// service boundary can be verified without depending on host ACL enforcement.
func runRexProjectionFixture() {
	for _, arg := range os.Args[1:] {
		if arg == "--input-type=module" {
			_, _ = io.WriteString(os.Stdout, `["codex"]`)
			return
		}
	}
	raw, _ := io.ReadAll(os.Stdin)
	var request struct {
		Operation string `json:"operation"`
	}
	_ = json.Unmarshal(raw, &request)
	if request.Operation != "projection.install" {
		_, _ = fmt.Fprintf(os.Stdout, `{"schemaVersion":1,"kind":"rex.api-response.v1","operation":%q,"ok":false,"error":{"name":"Error","message":"unexpected fixture operation"}}`, request.Operation)
		os.Exit(1)
	}
	_, _ = io.WriteString(os.Stdout, `{"schemaVersion":1,"kind":"rex.api-response.v1","operation":"projection.install","ok":true,"result":{"kind":"rex.client-install-result.v1","client":"codex","status":"conflicts","installed":[],"updated":[],"adopted":[],"migrated":[],"skipped":[],"conflicts":[],"conflictDetails":[],"errors":[{"skillId":"rex-workflow","operation":"install","code":"EACCES"}],"recoveries":[],"prunedRecoveryBackups":[]}}`)
}

func fixtureRuntime(t *testing.T) (r.Runtime, string) {
	t.Helper()
	t.Setenv("NODE_OPTIONS", "")
	t.Setenv("NODE_PATH", "")
	t.Setenv(fixtureEnv, "1")
	base, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	packageRoot := filepath.Join(base, "runtime", "rex-harness")
	files := map[string]string{
		"package.json":        `{"name":"@rexleimo/rex-harness","version":"0.0.0-fixture"}`,
		"src/index.mjs":       "export const fixture = true;\n",
		"bin/rex-harness.mjs": "#!/usr/bin/env node\n",
	}
	type row struct {
		Relative string `json:"relative"`
		SHA256   string `json:"sha256"`
		Bytes    int64  `json:"bytes"`
	}
	rows := make([]row, 0, len(files))
	for relative, content := range files {
		raw := []byte(content)
		put(t, filepath.Join(packageRoot, filepath.FromSlash(relative)), raw)
		rows = append(rows, row{Relative: relative, SHA256: digest(raw), Bytes: int64(len(raw))})
	}
	sort.Slice(rows, func(i, j int) bool { return rows[i].Relative < rows[j].Relative })
	manifestBytes, err := json.Marshal(map[string]any{
		"package": "@rexleimo/rex-harness",
		"rows":    rows,
	})
	if err != nil {
		t.Fatal(err)
	}
	manifest := filepath.Join(base, "rex-manifest.json")
	put(t, manifest, manifestBytes)
	executable, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	executable, err = filepath.EvalSymlinks(executable)
	if err != nil {
		t.Fatal(err)
	}
	return r.Runtime{
		Executable:       executable,
		ExecutableSHA256: digest(read(t, executable)),
		PackageRoot:      packageRoot,
		Manifest:         manifest,
		ManifestSHA256:   digest(manifestBytes),
	}, base
}

func TestTransportSuccessWithCanonicalErrorsRemainsIncomplete(t *testing.T) {
	runtime, base := fixtureRuntime(t)
	install := filepath.Join(base, "install")
	roots := map[string]string{"codex": ".codex/skills"}
	manifest, err := json.Marshal(map[string]any{"generatedRoots": roots, "skills": []any{}})
	if err != nil {
		t.Fatal(err)
	}
	put(t, filepath.Join(install, "config/skills-sync-manifest.json"), manifest)
	workspace := filepath.Join(base, "project")
	if err = os.MkdirAll(workspace, 0700); err != nil {
		t.Fatal(err)
	}
	target := filepath.Join(workspace, roots["codex"])
	put(t, filepath.Join(target, "user-note"), []byte("preserve\n"))
	before := snapshot(t, target)
	service := r.Service{
		Runtime: runtime, InstallRoot: install, Workspace: workspace,
		Homes:   map[string]string{"codex": filepath.Join(base, "home", "codex")},
		Timeout: 30 * time.Second,
	}
	report, err := service.InstallSelected(context.Background(), l.Options{Scope: "project"}, []string{"codex"})
	var incomplete *r.Incomplete
	if !errors.As(err, &incomplete) || report.Status != "conflicts" || len(report.Errors) != 1 || len(report.Conflicts) != 0 {
		t.Fatalf("canonical nonempty errors treated as transport success: %+v %v", report, err)
	}
	if !reflect.DeepEqual(before, snapshot(t, target)) {
		t.Fatal("failed staging changed existing user bytes")
	}
	entries, err := os.ReadDir(target)
	if err != nil || len(entries) != 1 || entries[0].Name() != "user-note" {
		t.Fatal("failed stage leaked artifacts", entries, err)
	}
}
