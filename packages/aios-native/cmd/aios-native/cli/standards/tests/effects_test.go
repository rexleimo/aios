package standards_test

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

func TestStandardsFreezeEffects(t *testing.T) {
	root := fixture(t, false, true, true)
	args := []string{"--rule", "directoryEntries", "--freeze"}
	want := oracle(t, root, args)
	file := filepath.Join(root, "config", "standards.json")
	wantConfig, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.RemoveAll(filepath.Dir(file)); err != nil {
		t.Fatal(err)
	}
	got := native(context.Background(), args, nil)
	if got != want {
		t.Fatalf("want %#v, got %#v", want, got)
	}
	gotConfig, err := os.ReadFile(file)
	if err != nil || string(gotConfig) != string(wantConfig) {
		t.Fatalf("freeze config differs: %v\nwant %s\ngot %s", err, wantConfig, gotConfig)
	}
	compare(t, root, []string{"--rule", "directoryEntries", "--json"})
	write(t, filepath.Join(root, "wide", "growth.mjs"), "export const growth = true;\n")
	git(t, root, "add", "-A")
	compare(t, root, []string{"--rule", "directoryEntries", "--json"})
}

func TestStandardsWriteEdgesEffects(t *testing.T) {
	root := fixture(t, true, false, true)
	write(t, filepath.Join(root, "src", "b.mjs"), "import { value } from './a.mjs';\nexport { value };\n")
	git(t, root, "add", "-A")
	args := []string{"--write-edges"}
	want := oracle(t, root, args)
	file := filepath.Join(root, ".aios", "standards", "module-edges.json")
	wantEdges, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.RemoveAll(filepath.Join(root, ".aios")); err != nil {
		t.Fatal(err)
	}
	got := native(context.Background(), args, nil)
	if got != want {
		t.Fatalf("want %#v, got %#v", want, got)
	}
	gotEdges, err := os.ReadFile(file)
	if err != nil || string(gotEdges) != string(wantEdges) {
		t.Fatalf("module edges differ: %v\nwant %s\ngot %s", err, wantEdges, gotEdges)
	}
}
