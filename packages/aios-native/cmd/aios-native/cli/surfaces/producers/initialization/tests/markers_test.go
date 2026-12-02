package initialization_test

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	i "github.com/rexleimo/aios/packages/aios-native/cmd/aios-native/cli/surfaces/producers/initialization"
	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
)

func TestMarkerStateMatrix(t *testing.T) {
	cases := []struct {
		name       string
		body       []byte
		exists     bool
		wantApply  string
		wantDry    string
		wantReason string
		dryReason  string
	}{
		{"absent", nil, false, "created", "would-add", "file created with marker", "marker missing"},
		{"empty", []byte{}, true, "prepended", "would-add", "marker prepended to existing file", "marker missing"},
		{"user-crlf", []byte("# user\r\n"), true, "prepended", "would-add", "marker prepended to existing file", "marker missing"},
		{"modern", []byte("before\n" + i.Marker + "\nafter\n"), true, "skip", "skip", "marker already present", "marker already present"},
		{"legacy", []byte(i.LegacyMarker + "\nlegacy\n"), true, "skip", "skip", "marker already present", "marker already present"},
		{"duplicate", []byte(i.Marker + "\n" + i.Marker + "\n"), true, "skip", "skip", "marker already present", "marker already present"},
		{"bom", []byte("\ufeff# user\n"), true, "prepended", "would-add", "marker prepended to existing file", "marker missing"},
		{"invalid-utf8", []byte{'#', ' ', 0xff, '\n'}, true, "prepended", "would-add", "marker prepended to existing file", "marker missing"},
	}
	for _, c := range cases {
		for _, dry := range []bool{false, true} {
			t.Run(c.name+map[bool]string{false: "/apply", true: "/preview"}[dry], func(t *testing.T) {
				root := t.TempDir()
				file := filepath.Join(root, "AGENTS.md")
				if c.exists {
					put(t, file, c.body)
				}
				before, _ := os.Stat(file)
				got, err := i.EnsureMarker(context.Background(), root, "AGENTS.md", dry)
				if err != nil {
					t.Fatal(err)
				}
				absFile, err := filepath.Abs(file)
				if err != nil {
					t.Fatal(err)
				}
				want := i.MarkerResult{Path: absFile, Action: c.wantApply, Reason: c.wantReason}
				if dry {
					want.Action = c.wantDry
					want.Reason = c.dryReason
				}
				if !reflect.DeepEqual(got, want) {
					t.Fatalf("result mismatch: got=%+v want=%+v", got, want)
				}
				if !c.exists && dry {
					if _, err = os.Stat(file); !os.IsNotExist(err) {
						t.Fatal("preview created marker")
					}
					return
				}
				var expectedBytes []byte
				switch got.Action {
				case "created":
					expectedBytes = []byte(i.Marker + "\n")
				case "prepended":
					expectedBytes = []byte(text16.UTF8(i.Marker + "\n" + text16.DecodeUTF8(c.body)))
				default:
					expectedBytes = c.body
				}
				if !bytes.Equal(read(t, file), expectedBytes) {
					t.Fatalf("marker bytes differ: got=%q want=%q", read(t, file), expectedBytes)
				}
				if dry || got.Action == "skip" {
					after, _ := os.Stat(file)
					if before == nil || !before.ModTime().Equal(after.ModTime()) {
						t.Fatal("read-only marker path rewrote mtime")
					}
				}
			})
		}
	}
}

func TestMarkerDirectoryFailureRetainsDirectory(t *testing.T) {
	root := t.TempDir()
	file := filepath.Join(root, "AGENTS.md")
	if err := os.Mkdir(file, 0700); err != nil {
		t.Fatal(err)
	}
	if _, err := i.EnsureMarker(context.Background(), root, "AGENTS.md", false); err == nil {
		t.Fatal("directory write failure became success")
	}
	info, err := os.Stat(file)
	if err != nil || !info.IsDir() {
		t.Fatal("failed marker write removed directory", err)
	}
}
