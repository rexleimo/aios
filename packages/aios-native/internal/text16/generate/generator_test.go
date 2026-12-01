package main

import (
	"archive/zip"
	"bytes"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"
)

func pinned(t *testing.T) (manifest, map[string][]byte) {
	t.Helper()
	manifest, err := readManifest()
	if err != nil {
		t.Fatal(err)
	}
	files, err := loadSources(manifest, "", false)
	if err != nil {
		t.Fatal(err)
	}
	return manifest, files
}

func TestPinnedDataAndDeterministicRegeneration(t *testing.T) {
	manifest, files := pinned(t)
	data, err := parseSources(files, manifest.UnicodeVersion)
	if err != nil {
		t.Fatal(err)
	}
	if len(data.lower) != 1488 || data.finalSigma != 0x3a3 || data.finalLower != 0x3c2 {
		t.Fatal("pinned root lowercase data changed")
	}
	for name, count := range map[string]int{"letters": 684, "numbers": 146, "cased": 158, "ignorable": 464} {
		if got := len(spans(data.properties[name])); got != count {
			t.Fatalf("%s ranges=%d want %d", name, got, count)
		}
	}
	if !data.properties["letters"][0x2ebf0] || !data.properties["numbers"][0x10d40] || !data.properties["cjkScripts"][0x323b0] {
		t.Fatal("new Unicode ranges were not expanded")
	}
	if !data.properties["unspacedScripts"][0x323b0] || data.properties["unspacedScripts"][0xac00] || !data.properties["cjkScripts"][0xac00] {
		t.Fatal("three- and four-script contracts were not generated independently")
	}
	if !data.properties["punctuationSymbols"]['!'] || !data.properties["punctuationSymbols"][0x1f6d8] || data.properties["punctuationSymbols"][0x3099] {
		t.Fatal("P/S general categories were not preserved")
	}
	first, err := emit(data, manifest.UnicodeVersion)
	if err != nil {
		t.Fatal(err)
	}
	second, err := emit(data, manifest.UnicodeVersion)
	if err != nil || !reflect.DeepEqual(first, second) {
		t.Fatal("nondeterministic generated output")
	}
	out := t.TempDir()
	if err := run("", out, false, false); err != nil {
		t.Fatal(err)
	}
	if err := run("", out, true, false); err != nil {
		t.Fatal(err)
	}
	// Check the checked-in projection as well as a fresh isolated output.
	if err := run("", filepath.Join("..", "internal", "ucd17"), true, false); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(out, "lower.gen.go")
	if err := os.WriteFile(file, []byte("changed"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := run("", out, true, false); err == nil || !strings.Contains(err.Error(), "generated data differs") {
		t.Fatalf("modified generated output was not rejected: %v", err)
	}
	actual, _ := os.ReadFile(file)
	if !bytes.Equal(actual, []byte("changed")) {
		t.Fatal("verification mode wrote output")
	}
}

func TestHashMismatchFailsBeforeOutput(t *testing.T) {
	manifest, inputs := pinned(t)
	directory := t.TempDir()
	for name, data := range inputs {
		if err := os.WriteFile(filepath.Join(directory, name), data, 0600); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := loadSources(manifest, directory, false); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(directory, "UnicodeData.txt"), []byte("tampered"), 0600); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(t.TempDir(), "not-created")
	if err := run(directory, out, false, false); err == nil || !strings.Contains(err.Error(), "hash/length mismatch") {
		t.Fatalf("unauthenticated source accepted: %v", err)
	}
	if _, err := os.Stat(out); !os.IsNotExist(err) {
		t.Fatal("failed input authentication must not write generated data")
	}
}

func TestUnsupportedRulesAndVersionsFail(t *testing.T) {
	manifest, inputs := pinned(t)
	for _, rule := range []string{"Unknown_Context", "Final_Sigma Before_Dot"} {
		data := &database{lower: map[rune][]rune{}}
		source := append(bytes.Clone(inputs["SpecialCasing.txt"]), []byte("\n0041; 0061; 0041; 0041; "+rule+";\n")...)
		if err := data.specialCasing(source); err == nil || !strings.Contains(err.Error(), "unsupported root casing rule") {
			t.Fatalf("unsupported condition %q accepted: %v", rule, err)
		}
	}
	if _, err := parseSources(inputs, "18.0.0"); err == nil || !strings.Contains(err.Error(), "version mismatch") {
		t.Fatalf("unversioned sources accepted: %v", err)
	}
	if manifest.UnicodeVersion != "17.0.0" {
		t.Fatal("unexpected source manifest version")
	}
}

func TestArchivePathsAndMalformedRecordsFail(t *testing.T) {
	if _, err := unzip([]byte("not a zip")); err == nil {
		t.Fatal("invalid archive accepted")
	}
	for _, names := range [][]string{{"../UnicodeData.txt"}, {"UnicodeData.txt", "UnicodeData.txt"}} {
		var buffer bytes.Buffer
		archive := zip.NewWriter(&buffer)
		for _, name := range names {
			if _, err := archive.Create(name); err != nil {
				t.Fatal(err)
			}
		}
		if err := archive.Close(); err != nil {
			t.Fatal(err)
		}
		if _, err := unzip(buffer.Bytes()); err == nil {
			t.Fatalf("invalid archive names accepted: %q", names)
		}
	}
	data := &database{lower: map[rune][]rune{}, properties: map[string][]bool{"letters": make([]bool, codePointCount)}}
	for _, source := range []string{"0041;broken", "0041;<Range, Last>;Lo;0;L;;;;;N;;;;;"} {
		if err := data.unicodeData([]byte(source)); err == nil {
			t.Fatal("malformed UnicodeData accepted")
		}
	}
	for _, value := range []string{"110000", "FFFF..0000", "0000..0001..0002"} {
		if _, _, err := bounds(value); err == nil {
			t.Fatalf("invalid range %q accepted", value)
		}
	}
}

func TestExplicitDownloadAuthenticatesEverySource(t *testing.T) {
	manifest, inputs := pinned(t)
	var corrupt atomic.Bool
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		name := strings.TrimPrefix(r.URL.Path, "/")
		if corrupt.Load() {
			_, _ = w.Write([]byte("tampered"))
			return
		}
		data, ok := inputs[name]
		if !ok {
			http.NotFound(w, r)
			return
		}
		_, _ = w.Write(data)
	}))
	defer server.Close()
	for i := range manifest.Sources {
		manifest.Sources[i].URL = server.URL + "/" + manifest.Sources[i].Name
	}
	got, err := loadSources(manifest, "", true)
	if err != nil || !reflect.DeepEqual(got, inputs) {
		t.Fatalf("explicit source download: %v", err)
	}
	corrupt.Store(true)
	if _, err := loadSources(manifest, "", true); err == nil || !strings.Contains(err.Error(), "hash/length mismatch") {
		t.Fatalf("downloaded bytes bypassed authentication: %v", err)
	}
}

func TestPinnedUpperFullMappingsAndRootConditions(t *testing.T) {
	manifest, inputs := pinned(t)
	data, err := parseSources(inputs, manifest.UnicodeVersion)
	if err != nil {
		t.Fatal(err)
	}
	for cp, want := range map[rune][]rune{0xdf: {'S', 'S'}, 0xfb03: {'F', 'F', 'I'}, 0x1f80: {0x1f08, 0x399}, 0x10d70: {0x10d50}} {
		if !reflect.DeepEqual(data.upper[cp], want) {
			t.Fatalf("Upper U+%X got%x want%x", cp, data.upper[cp], want)
		}
	}
	if _, exists := data.upper[0x3a3]; exists {
		t.Fatal("Final_Sigma must not add a root uppercase identity mapping")
	}
	if !reflect.DeepEqual(data.upper['i'], []rune{'I'}) {
		t.Fatal("Locale-specific uppercase leaked into root data")
	}
	bad := bytes.Replace(inputs["SpecialCasing.txt"], []byte("03A3; 03C2; 03A3; 03A3; Final_Sigma;"), []byte("03A3; 03C2; 03A3; 0041; Final_Sigma;"), 1)
	if bytes.Equal(bad, inputs["SpecialCasing.txt"]) {
		t.Fatal("Missing pinned conditional fixture")
	}
	probe := &database{lower: map[rune][]rune{}}
	if err := probe.specialCasing(bad); err == nil || !strings.Contains(err.Error(), "unsupported root uppercase condition") {
		t.Fatalf("Unknown contextual uppercase accepted: %v", err)
	}
}

func TestUpperProjectionCheckIsReadOnly(t *testing.T) {
	out := t.TempDir()
	if err := run("", out, false, false); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(out, "upper.gen.go")
	if err := os.WriteFile(file, []byte("tampered uppercase"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := run("", out, true, false); err == nil || !strings.Contains(err.Error(), "generated data differs") {
		t.Fatalf("Upper projection bypassed check: %v", err)
	}
	actual, _ := os.ReadFile(file)
	if string(actual) != "tampered uppercase" {
		t.Fatal("Check repaired its own failing uppercase input")
	}
}
