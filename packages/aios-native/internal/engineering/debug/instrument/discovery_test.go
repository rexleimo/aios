package instrument

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"testing"
)

func writeDiscoveryFixture(t *testing.T, path string, data []byte) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
}

func TestNativeDiscoveryWalksExtensionsSkipsJunkAndBinary(t *testing.T) {
	t.Setenv("PATH", "") // Prove discovery never shells out to external grep.
	root := t.TempDir()

	matched := []string{
		filepath.Join(root, "a.ts"),
		filepath.Join(root, "sub", "b.tsx"),
		filepath.Join(root, "sub", "c.js"),
		filepath.Join(root, "sub", "d.jsx"),
		filepath.Join(root, "py", "e.py"),
		filepath.Join(root, "go", "f.go"),
		filepath.Join(root, "rs", "g.rs"),
	}
	for _, p := range matched {
		writeDiscoveryFixture(t, p, []byte("keep\n// DH:sess-42 marker\nend\n"))
	}

	// Unsupported extension, skipped dirs, binary file, non-matching file.
	writeDiscoveryFixture(t, filepath.Join(root, "notes.md"), []byte("// DH:sess-42\n"))
	writeDiscoveryFixture(t, filepath.Join(root, ".git", "hook.js"), []byte("// DH:sess-42\n"))
	writeDiscoveryFixture(t, filepath.Join(root, "node_modules", "pkg", "index.ts"), []byte("// DH:sess-42\n"))
	writeDiscoveryFixture(t, filepath.Join(root, "bin.js"), []byte{0x00, 0x01, '/', '/', ' ', 'D', 'H', ':', 's', 'e', 's', 's', '-', '4', '2', '\n'})
	writeDiscoveryFixture(t, filepath.Join(root, "clean.ts"), []byte("export const ok = true;\n"))

	got := Discovery(context.Background(), "sess-42", root, root, nil)
	sort.Strings(got)
	sort.Strings(matched)
	if !reflect.DeepEqual(got, matched) {
		t.Fatalf("native discovery mismatch:\nwant %v\ngot  %v", matched, got)
	}
}

func TestNativeDiscoveryBREAndLiteralPatterns(t *testing.T) {
	t.Setenv("PATH", "")
	root := t.TempDir()

	breFile := filepath.Join(root, "bre.ts")
	writeDiscoveryFixture(t, breFile, []byte("keep\r\n// DH:sA0\r\n"))

	literalMetaFile := filepath.Join(root, "meta.go")
	writeDiscoveryFixture(t, literalMetaFile, []byte("// DH:a+b(c)?|d\n"))

	invalidBREFile := filepath.Join(root, "unclosed.py")
	writeDiscoveryFixture(t, invalidBREFile, []byte("# DH:broken[1\n"))

	if got := Discovery(context.Background(), "s.[0]", root, root, nil); !reflect.DeepEqual(got, []string{breFile}) {
		t.Fatalf("BRE discovery failed: got %v, want [%s]", got, breFile)
	}
	if got := Discovery(context.Background(), "a+b(c)?|d", root, root, nil); !reflect.DeepEqual(got, []string{literalMetaFile}) {
		t.Fatalf("BRE literal metachar discovery failed: got %v, want [%s]", got, literalMetaFile)
	}
	if got := Discovery(context.Background(), "broken[1", root, root, nil); !reflect.DeepEqual(got, []string{invalidBREFile}) {
		t.Fatalf("invalid BRE literal fallback failed: got %v, want [%s]", got, invalidBREFile)
	}
}

func TestNativeDiscoveryRelativeWorkspaceAndMissingRoot(t *testing.T) {
	root := t.TempDir()
	file := filepath.Join(root, "src", "app.ts")
	writeDiscoveryFixture(t, file, []byte("// DH:rel-1\n"))

	got := Discovery(context.Background(), "rel-1", "src", root, nil)
	if !reflect.DeepEqual(got, []string{file}) {
		t.Fatalf("relative workspace discovery mismatch: got %v, want [%s]", got, file)
	}

	missing := Discovery(context.Background(), "rel-1", filepath.Join(root, "does-not-exist"), root, nil)
	if len(missing) != 0 {
		t.Fatalf("missing workspace returned matches: %v", missing)
	}
}
