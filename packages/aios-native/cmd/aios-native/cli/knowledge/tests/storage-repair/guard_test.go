package repair_test

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"sort"
	"strings"
	"testing"
)

type guardCase struct {
	ID             string   `json:"id"`
	Args           []string `json:"args"`
	GuardKind      string   `json:"guardKind"`
	ExpectedExit   int      `json:"expectedExit"`
	ExpectedReason string   `json:"expectedReason"`
}

const guardLock = ".aios/memo/.locks/guard link.lock"
const guardLockBytes = "{ \"pid\":1e100, \"acquiredAt\":\"opaque\", \"proof\":\"raw\\u0000data\" }\r\n"

// Preserve the link itself and its separately owned target, without walking a
// foreign reparse point. Normal fixture files are all under the owned root.
func guardTree(t *testing.T, root string) []entry {
	t.Helper()
	rows := []entry{}
	guard := filepath.Join(root, guardLock+".repair")
	err := filepath.WalkDir(root, func(file string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if file == root {
			return nil
		}
		rel, err := filepath.Rel(root, file)
		if err != nil {
			return err
		}
		row := entry{Path: filepath.ToSlash(rel), Kind: "directory"}
		if file == guard {
			target, err := os.Readlink(file)
			if err != nil {
				return err
			}
			row.Kind, row.SHA256 = "foreign-guard-link", fmt.Sprintf("%x", sha256.Sum256([]byte(target)))
		} else if !d.IsDir() {
			if !d.Type().IsRegular() {
				return fmt.Errorf("unsupported fixture entry: %s", file)
			}
			raw, err := os.ReadFile(file)
			if err != nil {
				return err
			}
			row.Kind, row.SHA256 = "file", fmt.Sprintf("%x", sha256.Sum256(raw))
		}
		rows = append(rows, row)
		return nil
	})
	if err != nil {
		t.Fatal("INFRA: guard fixture snapshot: ", err)
	}
	sort.Slice(rows, func(i, j int) bool { return rows[i].Path < rows[j].Path })
	return rows
}

func TestMemoRepairGuardLinks(t *testing.T) {
	repo := repository(t)
	raw, err := os.ReadFile(filepath.Join(repo, "scripts/tests/foundation/platform/native/compat/memo/guard-cases.json"))
	if err != nil {
		t.Fatal("INFRA: guard cases: ", err)
	}
	var cases []guardCase
	if err = json.Unmarshal(raw, &cases); err != nil || len(cases) != 2 {
		t.Fatalf("INFRA: exact two guard cases: %v count=%d", err, len(cases))
	}
	binary := os.Getenv("MEMO_STORAGE_REPAIR_BINARY")
	if !filepath.IsAbs(binary) {
		t.Fatal("INFRA: owned exact-source main was not prepared")
	}
	binaryRaw, err := os.ReadFile(binary)
	if err != nil {
		t.Fatal("INFRA: prepared main unreadable: ", err)
	}
	t.Logf("EVIDENCE compiler=%s actualMainSHA256=%x", runtime.Version(), sha256.Sum256(binaryRaw))
	for _, key := range []string{"AIOS_PROJECT_STATE_DIR", "WORKSPACE_MEMORY_SPACE", "AIOS_RUNTIME_IDENTITY", "AIOS_AGENT_ID", "AIOS_MEMO_PUBLISH_SHARED"} {
		t.Setenv(key, "")
	}
	t.Setenv("AIOS_NO_WORKSPACE_REGISTRY", "1")
	t.Setenv("AIOS_HOME", t.TempDir())
	seen := map[string]bool{}
	for _, c := range cases {
		if seen[c.ID] || c.GuardKind != "existing-directory-link" || c.ExpectedExit != 0 || c.ExpectedReason != "recovery_in_progress" {
			t.Fatal("INFRA: unexpected guard contract")
		}
		seen[c.ID] = true
		t.Run(c.ID, func(t *testing.T) {
			base := t.TempDir()
			var want response
			for _, backend := range []string{"oracle", "public", "main"} {
				root := filepath.Join(base, backend)
				mkdir(t, root, "foreign-target")
				put(t, root, "foreign-target/retained", "foreign marker\x00\r\n")
				put(t, root, guardLock, guardLockBytes)
				put(t, root, ".aios/memo/config.json", "{ \"active\":\"file\", \"proof\":\"preserve\" }\r\n")
				guard := filepath.Join(root, guardLock+".repair")
				target := filepath.Join(root, "foreign-target")
				fixture := external(t, "node", []string{"-e", "const fs=require('node:fs');fs.symlinkSync(process.argv[1],process.argv[2],process.platform==='win32'?'junction':'dir')", target, guard}, root, "", false)
				if fixture.Exit != 0 || fixture.Err != "" {
					t.Fatalf("INFRA: actual directory link fixture: %+v", fixture)
				}
				linkInfo, lstatErr := os.Lstat(guard)
				targetInfo, statErr := os.Stat(guard)
				if lstatErr != nil || statErr != nil || linkInfo.IsDir() || !targetInfo.IsDir() {
					t.Fatalf("INFRA: real Lstat=false/Stat=true precondition: lstat=%v stat=%v", lstatErr, statErr)
				}
				before := guardTree(t, root)
				var got response
				switch backend {
				case "oracle":
					request, _ := json.Marshal(map[string]any{"workspace": root, "args": c.Args})
					got = external(t, "node", []string{filepath.Join(repo, "packages/aios-native/cmd/aios-native/cli/knowledge/tests/storage/oracle.mjs")}, root, string(request), true)
				case "public":
					got = nativeCall(t, root, c.Args)
				case "main":
					got = external(t, binary, append([]string{"cli", "memo", "--workspace", root}, c.Args...), root, "", false)
				}
				after := guardTree(t, root)
				n := normalized(got, root)
				t.Logf("EVIDENCE backend=%s lstatIsDir=false statIsDir=true lstatMode=%s result=%+v before=%+v after=%+v", backend, linkInfo.Mode(), n, before, after)
				if backend == "oracle" {
					if got.Exit != 0 || got.Err != "" || !strings.Contains(got.Out, "- storage-lock-repair: warning - guard link: recovery_in_progress\n") || !strings.Contains(got.Out, "Memo storage doctor: ok\n") || !reflect.DeepEqual(before, after) {
						t.Fatalf("INFRA: shipped Node calibration differs from accepted existing-target link contract: %+v", got)
					}
					want = n
					continue
				}
				if n != want {
					t.Errorf("CONTRACT_FAILURE: existing guard link must retain Node contention stdout/diagnostic/exit; backend=%s want=%+v got=%+v", backend, want, n)
				}
				if !reflect.DeepEqual(before, after) {
					t.Errorf("CONTRACT_FAILURE: existing guard link, foreign marker or raw lock bytes changed; backend=%s before=%+v after=%+v", backend, before, after)
				}
			}
		})
	}
}
