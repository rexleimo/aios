package storage_test

import (
	"bufio"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func denyConfigRename(t *testing.T, file string) {
	t.Helper()
	if runtime.GOOS != "windows" {
		if os.Geteuid() == 0 {
			t.Fatal("INFRA: config EACCES fixture requires non-root Linux runner")
		}
		parent := filepath.Dir(file)
		if err := os.Chmod(parent, 0555); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() {
			if err := os.Chmod(parent, 0755); err != nil {
				t.Error(err)
			}
		})
		return
	}
	script := `$sig = '[System.Runtime.InteropServices.DllImport("kernel32.dll", CharSet=System.Runtime.InteropServices.CharSet.Unicode, SetLastError=true)] public static extern Microsoft.Win32.SafeHandles.SafeFileHandle CreateFileW(string p,uint a,uint s,System.IntPtr x,uint c,uint f,System.IntPtr z);'; Add-Type -MemberDefinition $sig -Name Native -Namespace MemoStorageTest; $p=[Console]::ReadLine(); $h=[MemoStorageTest.Native]::CreateFileW($p,2147483648,3,[IntPtr]::Zero,3,0,[IntPtr]::Zero); if($h.IsInvalid){exit 2}; [Console]::WriteLine('READY'); $null=[Console]::ReadLine(); $h.Dispose()`
	cmd := exec.Command("powershell", "-NoLogo", "-NoProfile", "-NonInteractive", "-Command", script)
	in, err := cmd.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	out, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	var errout strings.Builder
	cmd.Stderr = &errout
	if err = cmd.Start(); err != nil {
		t.Fatal(err)
	}
	fmt.Fprintln(in, file)
	scan := bufio.NewScanner(out)
	if !scan.Scan() || scan.Text() != "READY" {
		in.Close()
		_ = cmd.Wait()
		t.Fatalf("INFRA: no-delete config handle: %s", errout.String())
	}
	t.Cleanup(func() {
		in.Close()
		if err := cmd.Wait(); err != nil {
			t.Errorf("owned handle child: %v %s", err, errout.String())
		}
	})
}

func TestStorageConfigActivationFailure(t *testing.T) {
	t.Run("real-os-rename-denial", func(t *testing.T) {
		h := newHarness(t)
		h.seed("file")
		for _, relative := range []string{".aios/memo/split/events/ä-space", ".aios/memo/split/events/z", ".aios/memo/derived"} {
			if err := os.MkdirAll(filepath.Join(h.root, filepath.FromSlash(relative)), 0755); err != nil {
				t.Fatal(err)
			}
		}
		denyConfigRename(t, filepath.Join(h.root, configPath))
		before := read(t, filepath.Join(h.root, configPath))
		got := h.call("storage", "use", "split")
		if got.Exit != 1 || got.Out != "" || got.Err == "" || strings.Contains(got.Err, "unsupported") {
			t.Fatalf("activation failure not reached Go=%+v", got)
		}
		if read(t, filepath.Join(h.root, configPath)) != before {
			t.Fatal("failed activation changed config")
		}
		if len(rows(t, h.root, "split")) != 2 {
			t.Fatal("target data must survive activation failure")
		}
		checkDigest(t, h.root, "split")
	})
}

func TestStorageFailures(t *testing.T) {
	cases := []struct {
		kind    string
		wantSub string
	}{
		{"strict-config", "Invalid memo storage config"},
		{"source-jsonl", "Malformed memo"},
		{"target-json", "Malformed memo"},
		{"legacy-jsonl", "Malformed memo"},
		{"file-is-directory", ""},
		{"partial-canonical", ""},
		{"derived-parent-file", ""},
		{"post-activation-status", "memo scope must be one of"},
	}
	for _, tc := range cases {
		t.Run(tc.kind, func(t *testing.T) {
			h := newHarness(t)
			h.seed("file")
			switch tc.kind {
			case "strict-config":
				h.put(configPath, "{bad")
			case "source-jsonl":
				h.put(".aios/memo/file/events.jsonl", first+"\n{bad\n")
			case "target-json":
				h.put(".aios/memo/split/events/default/bad.json", "{bad")
			case "legacy-jsonl":
				h.rm(".aios/memo/file/events.jsonl")
				h.rm(".aios/memo/file/pinned/ä.md")
				h.rm(".aios/memo/file/pinned/nested/z.md")
				h.put("memory/context-db/sessions/workspace-memory--default/l2-events.jsonl", "{bad\n")
			case "file-is-directory":
				h.rm(".aios/memo/file/events.jsonl")
				h.mkdir(".aios/memo/file/events.jsonl")
			case "partial-canonical":
				h.mkdir(".aios/memo/split/events/ä-space/000000000001.json")
			case "derived-parent-file":
				h.put(".aios/memo/derived", "obstacle")
			case "post-activation-status":
				h.put(".aios/memo/file/events.jsonl", `{"text":"bad","scope":"invalid"}`+"\n")
				h.put(".aios/memo/split/events/default/1.json", second)
			}
			configBefore := read(t, filepath.Join(h.root, configPath))
			got := h.call("storage", "use", "split")
			if got.Exit != 1 || got.Out != "" || got.Err == "" || strings.Contains(got.Err, "unsupported") {
				t.Fatalf("failure contract Go=%+v", got)
			}
			if tc.wantSub != "" && !strings.Contains(got.Err, tc.wantSub) {
				t.Fatalf("kind=%s expected %q in stderr, got %+v", tc.kind, tc.wantSub, got)
			}
			after := read(t, filepath.Join(h.root, configPath))
			if tc.kind == "post-activation-status" {
				if !strings.Contains(after, `"active": "split"`) {
					t.Fatal("later status error rolled back activated config")
				}
			} else if after != configBefore {
				t.Fatal("config changed before successful rebuild")
			}
			if tc.kind == "partial-canonical" || tc.kind == "derived-parent-file" {
				if _, err := os.Stat(filepath.Join(h.root, ".aios/memo/split/events/z/000000000001.json")); err != nil {
					t.Fatal("partial target data removed")
				}
			}
		})
	}
}

func resolveNativeBinary(t *testing.T, repo string) string {
	t.Helper()
	if binary := os.Getenv("MEMO_STORAGE_BINARY"); binary != "" {
		return binary
	}
	name := "aios-native"
	targetDir := runtime.GOOS + "-" + runtime.GOARCH
	if runtime.GOOS == "windows" {
		name += ".exe"
		targetDir = "win32-" + runtime.GOARCH
		if runtime.GOARCH == "amd64" {
			targetDir = "win32-x64"
		}
	} else if runtime.GOARCH == "amd64" {
		targetDir = runtime.GOOS + "-x64"
	}
	for _, cand := range []string{
		filepath.Join(repo, "dist/native", targetDir, name),
		filepath.Join(repo, "dist/native", name),
	} {
		if _, err := os.Stat(cand); err == nil {
			return cand
		}
	}
	built := filepath.Join(t.TempDir(), name)
	cmd := exec.Command("go", "build", "-o", built, "./cmd/aios-native")
	cmd.Dir = filepath.Join(repo, "packages/aios-native")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("build fallback binary: %v\n%s", err, out)
	}
	return built
}

func TestStorageMainSilentExit(t *testing.T) {
	t.Run("false-report-exit", func(t *testing.T) {
		h := newHarness(t)
		h.put(".aios/memo/file/events.jsonl", first+"\n{bad\n")
		expected := h.call("storage", "doctor")
		if expected.Exit != 1 || expected.Err != "" || !strings.HasPrefix(expected.Out, "Memo storage doctor: error\n") {
			t.Fatalf("unexpected direct doctor contract: %+v", expected)
		}
		binary := resolveNativeBinary(t, h.repo)
		cmd := exec.Command(binary, "cli", "memo", "--workspace", h.root, "storage", "doctor")
		var out, errout strings.Builder
		cmd.Stdout = &out
		cmd.Stderr = &errout
		err := cmd.Run()
		status, ok := err.(*exec.ExitError)
		if !ok || status.ExitCode() != 1 || errout.Len() != 0 || out.String() != expected.Out {
			t.Fatalf("actual main projection exit=%v out=%q err=%q expected=%q", err, out.String(), errout.String(), expected.Out)
		}
	})
}

func TestStorageNativeWithoutNode(t *testing.T) {
	t.Run("all-five-native-only", func(t *testing.T) {
		h := newHarness(t)
		t.Setenv("PATH", t.TempDir())
		calls := [][]string{
			{"storage", "status"},
			{"storage", "use", "split"},
			{"storage", "rebuild"},
			{"storage", "doctor"},
			{"storage", "repair-locks"},
		}
		for _, args := range calls {
			got := h.mustCall(args...)
			if strings.TrimSpace(got.Out) == "" {
				t.Fatalf("expected non-empty output for %q: %+v", args, got)
			}
		}
	})
}
