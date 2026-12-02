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
			var want response
			for _, backend := range []string{"public", "main"} {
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
				case "public":
					got = nativeCall(t, root, c.Args)
				case "main":
					got = external(t, binary, append([]string{"cli", "memo", "--workspace", root}, c.Args...), root, "", false)
				}
				restore()
				after := snapshot(t, root)
				check(t, c, root, got)
				checkState(t, c, root, before, after)
				n := normalized(got, root)
				t.Logf("EVIDENCE backend=%s result=%+v before=%+v after=%+v", backend, n, before, after)
				if strings.HasSuffix(c.Outcome, "error") && c.Permission != "" && strings.Contains(n.Out+n.Err, "recovery_in_progress") {
					t.Error("permission failure suppressed")
				}
				if backend == "public" {
					want = n
				} else {
					if n.Exit != want.Exit || (n.Out == "") != (want.Out == "") || (n.Err == "") != (want.Err == "") {
						t.Errorf("main CLI shape differs from public API: want=%+v got=%+v", want, n)
					}
					if c.Outcome != "legacy-error" && c.Outcome != "locks-error" && c.Outcome != "repair-error" && n != want {
						t.Errorf("main CLI output differs from public API: want=%+v got=%+v", want, n)
					}
				}
			}
		})
	}
}
