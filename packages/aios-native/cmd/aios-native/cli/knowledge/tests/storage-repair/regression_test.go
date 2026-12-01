package repair_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestMemoRepairRegression(t *testing.T) {
	repo := repository(t)
	_, source, _, _ := runtime.Caller(0)
	raw, err := os.ReadFile(filepath.Join(filepath.Dir(source), "cases.json"))
	if err != nil {
		t.Fatal("INFRA: case inventory: ", err)
	}
	var cases []scenario
	if err := json.Unmarshal(raw, &cases); err != nil {
		t.Fatal("INFRA: case inventory: ", err)
	}
	if len(cases) != 37 {
		t.Fatalf("INFRA: frozen37 scenarios, found %d", len(cases))
	}
	binary := os.Getenv("MEMO_STORAGE_REPAIR_BINARY")
	if !filepath.IsAbs(binary) {
		t.Fatal("INFRA: exact-source Temp main binary required")
	}
	if _, err := os.Stat(binary); err != nil {
		t.Fatal("INFRA: Temp main missing: ", err)
	}
	for _, key := range []string{"AIOS_PROJECT_STATE_DIR", "WORKSPACE_MEMORY_SPACE", "AIOS_RUNTIME_IDENTITY", "AIOS_AGENT_ID", "AIOS_MEMO_PUBLISH_SHARED"} {
		t.Setenv(key, "")
	}
	t.Setenv("AIOS_NO_WORKSPACE_REGISTRY", "1")
	t.Setenv("AIOS_HOME", t.TempDir())
	platform := "linux-x64"
	if runtime.GOOS == "windows" {
		platform = "win32-x64"
	}
	t.Setenv("AIOS_ICU_LIBRARY_DIR", filepath.Join(repo, "dist/native/icu", platform))
	seen := map[string]bool{}
	for _, c := range cases {
		if runtime.GOOS == "windows" && c.WindowsOutcome != "" {
			c.Outcome = c.WindowsOutcome
		}
		if seen[c.ID] {
			t.Fatal("INFRA: duplicate scenario ", c.ID)
		}
		seen[c.ID] = true
		t.Run(c.ID, func(t *testing.T) {
			base := t.TempDir()
			oraclePath := filepath.Join(repo, "packages/aios-native/cmd/aios-native/cli/knowledge/tests/storage/oracle.mjs")
			var want response
			for _, backend := range []string{"oracle", "public", "main"} {
				root := filepath.Join(base, backend)
				mkdir(t, root, "")
				seed(t, root, c)
				before := snapshot(t, root)
				restore := func() {}
				if c.Permission != "" {
					restore = deny(t, root, c)
					t.Cleanup(restore)
				}
				var got response
				switch backend {
				case "oracle":
					request, _ := json.Marshal(map[string]any{"workspace": root, "args": c.Args})
					got = external(t, "node", []string{oraclePath}, root, string(request), true)
				case "public":
					got = nativeCall(t, root, c.Args)
				case "main":
					got = external(t, binary, append([]string{"cli", "memo", "--workspace", root}, c.Args...), root, "", false)
				}
				restore()
				after := snapshot(t, root)
				check(t, c, root, got)
				checkState(t, c, root, before, after)
				t.Logf("EVIDENCE backend=%s result=%+v before=%+v after=%+v", backend, normalized(got, root), before, after)
				if backend == "oracle" {
					want = normalized(got, root)
				} else {
					n := normalized(got, root)
					if n.Exit != want.Exit || (n.Out == "") != (want.Out == "") || (n.Err == "") != (want.Err == "") {
						t.Errorf("public shape differs from independent oracle: want=%+v got=%+v", want, n)
					}
					if c.Outcome != "legacy-error" && c.Outcome != "locks-error" && c.Outcome != "repair-error" && n != want {
						t.Errorf("public output differs: want=%+v got=%+v", want, n)
					}
					if strings.HasSuffix(c.Outcome, "error") && c.Permission != "" && strings.Contains(n.Out+n.Err, "recovery_in_progress") {
						t.Error("permission failure suppressed")
					}
				}
			}
		})
	}
}
