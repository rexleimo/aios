package initialization_test

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	i "github.com/rexleimo/aios/packages/aios-native/cmd/aios-native/cli/surfaces/producers/initialization"
)

func TestOriginalMarkerStateMatrix(t *testing.T) {
	cases := []struct {
		name   string
		body   []byte
		exists bool
	}{
		{"absent", nil, false}, {"empty", []byte{}, true}, {"user-crlf", []byte("# user\r\n"), true},
		{"modern", []byte("before\n" + i.Marker + "\nafter\n"), true}, {"legacy", []byte(i.LegacyMarker + "\nlegacy\n"), true},
		{"duplicate", []byte(i.Marker + "\n" + i.Marker + "\n"), true}, {"bom", []byte("\ufeff# user\n"), true}, {"invalid-utf8", []byte{'#', ' ', 0xff, '\n'}, true},
	}
	for _, c := range cases {
		for _, dry := range []bool{false, true} {
			t.Run(c.name+map[bool]string{false: "/apply", true: "/preview"}[dry], func(t *testing.T) {
				root := t.TempDir()
				file := filepath.Join(root, "AGENTS.md")
				if c.exists {
					put(t, file, c.body)
				}
				want := oracle(t, map[string]any{"operation": "marker", "workspace": root, "config": "AGENTS.md", "target": file, "dryRun": dry})
				if want.Error != nil {
					t.Fatalf("source error: %+v", want.Error)
				}
				if c.exists {
					put(t, file, c.body)
				} else {
					os.Remove(file)
				}
				before, _ := os.Stat(file)
				got, err := i.EnsureMarker(context.Background(), root, "AGENTS.md", dry)
				if err != nil {
					t.Fatal(err)
				}
				var expected i.MarkerResult
				if err = json.Unmarshal(want.Result, &expected); err != nil {
					t.Fatal(err)
				}
				if !reflect.DeepEqual(got, expected) {
					t.Fatalf("result mismatch: %+v %+v", got, expected)
				}
				if !c.exists && dry {
					if _, err = os.Stat(file); !os.IsNotExist(err) {
						t.Fatal("preview created marker")
					}
					return
				}
				expectedBytes, err := base64.StdEncoding.DecodeString(want.RawBase64)
				if err != nil {
					t.Fatal(err)
				}
				if !bytes.Equal(read(t, file), expectedBytes) {
					t.Fatalf("marker bytes differ: %q %q", read(t, file), expectedBytes)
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
func TestOriginalMarkerDirectoryFailureRetainsDirectory(t *testing.T) {
	root := t.TempDir()
	file := filepath.Join(root, "AGENTS.md")
	if err := os.Mkdir(file, 0700); err != nil {
		t.Fatal(err)
	}
	want := oracle(t, map[string]any{"operation": "marker", "workspace": root, "config": "AGENTS.md", "target": file})
	if want.Error == nil {
		t.Fatal("original directory target unexpectedly succeeded")
	}
	if _, err := i.EnsureMarker(context.Background(), root, "AGENTS.md", false); err == nil {
		t.Fatal("directory write failure became success")
	}
	info, err := os.Stat(file)
	if err != nil || !info.IsDir() {
		t.Fatal("failed marker write removed directory", err)
	}
}
