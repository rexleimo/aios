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
		cmd.Wait()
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
		p := newPair(t)
		p.seed("file")
		for _, w := range []string{p.node, p.native} {
			for _, relative := range []string{".aios/memo/split/events/ä-space", ".aios/memo/split/events/z", ".aios/memo/derived"} {
				if err := os.MkdirAll(filepath.Join(w, filepath.FromSlash(relative)), 0755); err != nil {
					t.Fatal(err)
				}
			}
			denyConfigRename(t, filepath.Join(w, configPath))
		}
		before := read(t, filepath.Join(p.native, configPath))
		want, got := p.oracle([]string{"storage", "use", "split"}), p.call([]string{"storage", "use", "split"})
		if want.Exit != 1 || got.Exit != 1 || want.Out != "" || got.Out != "" || got.Err == "" || strings.Contains(got.Err, "unsupported") {
			t.Fatalf("activation failure not reached Node=%+v Go=%+v", want, got)
		}
		if read(t, filepath.Join(p.native, configPath)) != before {
			t.Fatal("failed activation changed config")
		}
		if len(rows(t, p.native, "split")) != 2 {
			t.Fatal("target data must survive activation failure")
		}
		checkDigest(t, p.native, "split")
	})
}

func TestStorageFailures(t *testing.T) {
	for _, kind := range []string{"strict-config", "source-jsonl", "target-json", "legacy-jsonl", "file-is-directory", "partial-canonical", "derived-parent-file", "post-activation-status"} {
		t.Run(kind, func(t *testing.T) {
			p := newPair(t)
			p.seed("file")
			switch kind {
			case "strict-config":
				p.put(configPath, "{bad")
			case "source-jsonl":
				p.put(".aios/memo/file/events.jsonl", first+"\n{bad\n")
			case "target-json":
				p.put(".aios/memo/split/events/default/bad.json", "{bad")
			case "legacy-jsonl":
				p.rm(".aios/memo/file/events.jsonl")
				p.rm(".aios/memo/file/pinned/ä.md")
				p.rm(".aios/memo/file/pinned/nested/z.md")
				p.put("memory/context-db/sessions/workspace-memory--default/l2-events.jsonl", "{bad\n")
			case "file-is-directory":
				p.rm(".aios/memo/file/events.jsonl")
				p.mkdir(".aios/memo/file/events.jsonl")
			case "partial-canonical":
				p.mkdir(".aios/memo/split/events/ä-space/000000000001.json")
			case "derived-parent-file":
				p.put(".aios/memo/derived", "obstacle")
			case "post-activation-status":
				p.put(".aios/memo/file/events.jsonl", `{"text":"bad","scope":"invalid"}`+"\n")
				p.put(".aios/memo/split/events/default/1.json", second)
			}
			configBefore := read(t, filepath.Join(p.native, configPath))
			want, got := p.oracle([]string{"storage", "use", "split"}), p.call([]string{"storage", "use", "split"})
			if want.Exit != 1 || got.Exit != 1 || want.Out != "" || got.Out != "" {
				t.Fatalf("failure contract Node=%+v Go=%+v", want, got)
			}
			if kind == "file-is-directory" || kind == "partial-canonical" || kind == "derived-parent-file" {
				if got.Err == "" || strings.Contains(got.Err, "unsupported") {
					t.Fatal("wrong physical I/O failure")
				}
			} else if p.norm(want, p.node) != p.norm(got, p.native) {
				t.Fatalf("exact domain diagnostic differs Node=%+v Go=%+v", want, got)
			}
			after := read(t, filepath.Join(p.native, configPath))
			if kind == "post-activation-status" {
				if !strings.Contains(after, `"active": "split"`) {
					t.Fatal("later status error rolled back activated config")
				}
			} else if after != configBefore {
				t.Fatal("config changed before successful rebuild")
			}
			if kind == "partial-canonical" || kind == "derived-parent-file" {
				if _, err := os.Stat(filepath.Join(p.native, ".aios/memo/split/events/z/000000000001.json")); err != nil {
					t.Fatal("partial target data removed")
				}
			}
		})
	}
}
func TestStorageMainSilentExit(t *testing.T) {
	t.Run("false-report-exit", func(t *testing.T) {
		p := newPair(t)
		p.put(".aios/memo/file/events.jsonl", first+"\n{bad\n")
		expected := p.oracle([]string{"storage", "doctor"})
		if expected.Exit != 1 || expected.Err != "" {
			t.Fatal("INFRA: source false-report contract")
		}
		binary := os.Getenv("MEMO_STORAGE_BINARY")
		if binary == "" {
			name := "aios-native"
			if runtime.GOOS == "windows" {
				name += ".exe"
			}
			binary = filepath.Join(p.repo, "dist/native", name)
		}
		cmd := exec.Command(binary, "cli", "memo", "--workspace", p.native, "storage", "doctor")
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
		p := newPair(t)
		calls := [][]string{{"storage", "status"}, {"storage", "use", "split"}, {"storage", "rebuild"}, {"storage", "doctor"}, {"storage", "repair-locks"}}
		expected := []result{}
		for _, args := range calls {
			r := p.oracle(args)
			if r.Exit != 0 {
				t.Fatalf("INFRA: independent source setup failed %+v", r)
			}
			expected = append(expected, r)
		}
		t.Setenv("PATH", t.TempDir())
		for i, args := range calls {
			got := p.call(args)
			if p.norm(got, p.native) != p.norm(expected[i], p.node) {
				t.Fatalf("native operation delegated or differed with Node absent: argv=%q expected=%+v actual=%+v", args, expected[i], got)
			}
		}
	})
}
