package cleanup_test

import (
	"context"
	d "github.com/rexleimo/aios/packages/aios-native/internal/engineering/debug/domain"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/debug/instrument"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/debug/storage"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"
	"time"
)

func TestDiscoveryAuthority(t *testing.T) {
	t.Run("CLEANUP-argv", func(t *testing.T) {
		for _, workspace := range []string{"/fixture/space dir", "-operand", "/x'; synthetic_command; echo '"} {
			calls := 0
			_ = instrument.Discovery(context.Background(), "id", workspace, "fixture-cwd", func(ctx context.Context, in instrument.Invocation) instrument.Result {
				calls++
				want := []string{"-rl", "--include=*.ts", "--include=*.tsx", "--include=*.js", "--include=*.jsx", "--include=*.py", "--include=*.go", "--include=*.rs", "-e", "DH:id", "--", workspace}
				if in.Program != "grep" || !reflect.DeepEqual(in.Args, want) || in.Cwd != "fixture-cwd" || in.Timeout != 10*time.Second || in.MaxBuffer != 1048576 || !in.WindowsHide || in.Shell {
					t.Fatalf("argv/options %#v", in)
				}
				return instrument.Result{}
			})
			if calls != 1 {
				t.Fatal("operand incorrectly rejected")
			}
		}
	})
	t.Run("CLEANUP-quotes", func(t *testing.T) {
		calls := 0
		_ = instrument.Discovery(context.Background(), "s'", "ordinary", "cwd", func(context.Context, instrument.Invocation) instrument.Result { calls++; return instrument.Result{} })
		if runtime.GOOS != "windows" && calls != 0 {
			t.Fatal("unterminated quote executed")
		}
		for _, id := range []string{"s''", "$(synthetic_command)", "s;synthetic_command"} {
			_ = instrument.Discovery(context.Background(), id, "workspace", "cwd", func(_ context.Context, in instrument.Invocation) instrument.Result {
				if in.Args[len(in.Args)-3] != "DH:"+id || in.Shell {
					t.Fatal("data interpreted")
				}
				return instrument.Result{}
			})
		}
	})
	t.Run("CLEANUP-partial", func(t *testing.T) {
		for _, r := range []instrument.Result{{Stdout: []byte(" /fixture/a.ts\n"), ExitCode: 2}, {ExitCode: 1}, {ExitCode: 2}, {Failed: true, Stdout: []byte("/must-not-select")}} {
			got := instrument.Discovery(context.Background(), "s", "root", "cwd", func(context.Context, instrument.Invocation) instrument.Result { return r })
			want := 0
			if len(r.Stdout) > 0 && !r.Failed {
				want = 1
			}
			if len(got) != want {
				t.Fatal("exit/partial output semantics")
			}
		}
	})
	t.Run("CLEANUP-bre", func(t *testing.T) {
		root := t.TempDir()
		file := filepath.Join(root, "a.ts")
		_ = os.WriteFile(file, []byte("keep\r\n// DH:abc-long\r\nend\r\n"), 0666)
		cfg := instrument.Config{Cwd: root, Execute: func(_ context.Context, in instrument.Invocation) instrument.Result {
			if in.Args[len(in.Args)-3] != "DH:abc" {
				t.Fatal("pattern")
			}
			return instrument.Result{Stdout: []byte(file + "\n")}
		}}
		report, e := instrument.Cleanup(context.Background(), d.Null, d.S("abc"), d.S(root), d.B(false), cfg)
		if e != nil || report.Get("linesRemoved").Num != 1 {
			t.Fatal(report, e)
		}
		raw, _ := os.ReadFile(file)
		if string(raw) != "keep\r\nend\r\n" {
			t.Fatal("CRLF/prefix semantics")
		}
		cfg.Execute = func(_ context.Context, in instrument.Invocation) instrument.Result {
			if !strings.Contains(strings.Join(in.Args, "|"), "DH:s.[0]") {
				t.Fatal("BRE rewritten")
			}
			return instrument.Result{Stdout: []byte(file + "\n")}
		}
		report, e = instrument.Cleanup(context.Background(), d.Null, d.S("s.[0]"), d.S(root), d.B(false), cfg)
		if e != nil || report.Get("filesScanned").Num != 1 || report.Get("linesRemoved").Num != 0 {
			t.Fatal("candidate is not literal-removal match", report, e)
		}
	})
	t.Run("CLEANUP-priority", func(t *testing.T) {
		root := t.TempDir()
		s := storage.New(storage.Config{DataDir: filepath.Join(root, "store")})
		defer s.Close()
		files := d.A(d.O(d.F("path", d.S(filepath.Join(root, "absent.ts"))), d.F("raw", d.S("first"))))
		record, e := s.RecordInstrument(d.S("s"), files)
		if e != nil {
			t.Fatal(e)
		}
		report, e := instrument.Cleanup(context.Background(), record, d.S("s"), d.S(root), d.B(false), instrument.Config{Cwd: root, Execute: func(context.Context, instrument.Invocation) instrument.Result {
			t.Fatal("record priority lost")
			return instrument.Result{}
		}})
		if e != nil || report.Get("filesScanned").Num != 0 {
			t.Fatal(report, e)
		}
		files.Items[0].Set("raw", d.S("later"))
		record, e = s.RecordInstrument(d.S("s"), files)
		if e != nil || record.Get("files").Items[0].Get("raw").Text != "first" {
			t.Fatal("first-wins merge")
		}
	})
}

func TestActualGrepBREAndLiteralRemoval(t *testing.T) {
	root := t.TempDir()
	file := filepath.Join(root, "candidate.ts")
	before := "keep\r\n// DH:sA0\r\nend\r\n"
	if err := os.WriteFile(file, []byte(before), 0600); err != nil {
		t.Fatal(err)
	}
	// A BRE candidate need not contain the literal marker removed by cleanup.
	report, err := instrument.Cleanup(context.Background(), d.Null, d.S("s.[0]"), d.S(root), d.B(false), instrument.Config{Cwd: root})
	if err != nil || report.Get("filesScanned").Num != 1 || report.Get("linesRemoved").Num != 0 {
		t.Fatal("actual grep BRE candidate", report, err)
	}
	raw, err := os.ReadFile(file)
	if err != nil || string(raw) != before {
		t.Fatal("BRE candidate incorrectly rewritten", string(raw), err)
	}
	before = "keep\r\n// DH:abc-long\r\nend\r\n"
	_ = os.WriteFile(file, []byte(before), 0600)
	report, err = instrument.Cleanup(context.Background(), d.Null, d.S("abc"), d.S(root), d.B(false), instrument.Config{Cwd: root})
	if err != nil || report.Get("filesScanned").Num != 1 || report.Get("linesRemoved").Num != 1 {
		t.Fatal("actual grep prefix selection", report, err)
	}
	raw, err = os.ReadFile(file)
	if err != nil || string(raw) != "keep\r\nend\r\n" {
		t.Fatal("CRLF changed", string(raw), err)
	}
}
