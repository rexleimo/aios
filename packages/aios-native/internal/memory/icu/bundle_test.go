package icu

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"
	"time"
	"unicode/utf16"
	"unsafe"
)

func preparedBundle(t *testing.T) string {
	t.Helper()
	directory := os.Getenv("AIOS_ICU_LIBRARY_DIR")
	if directory == "" {
		t.Fatal("prepare pinned ICU and set AIOS_ICU_LIBRARY_DIR for real library tests")
	}
	return directory
}

func TestPackagedUnicode17AgainstNode(t *testing.T) {
	directory := preparedBundle(t)
	engine, err := NewWithDirectory(directory)
	if err != nil {
		t.Fatal(err)
	}
	defer engine.Close()
	if got := engine.Version(); got != "78.3.0.0" {
		t.Fatalf("pinned ICU version: %s", got)
	}
	inputs := []string{"\uA7CB", "\u1C89", "\uA7CC", "\uA7DA", "\U00010D50", "\U00016EA0\U00016EA1", "ΟΣ", "A\u0345Σ", "中文统一召回搜索", "研究生命起源南京市长江大桥", "日本語の文章カタカナ", "คำภาษาไทย", "👩🏽‍💻𠮷野家😀 mémoire", "a\x00中文\x00b"}
	data, _ := json.Marshal(inputs)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	command := exec.CommandContext(ctx, "node", "--input-type=module", "-e", `
import fs from 'node:fs';
const a=JSON.parse(fs.readFileSync(0,'utf8'));
const g=new Intl.Segmenter(undefined,{granularity:'word'});
console.log(JSON.stringify({icu:process.versions.icu,unicode:process.versions.unicode,
lower:a.map(x=>x.toLowerCase()),words:a.map(x=>[...g.segment(x)].filter(p=>p.isWordLike).map(p=>p.segment)),
compare:a.map(x=>a.map(y=>Math.sign(x.localeCompare(y))))}));`)
	command.Stdin = strings.NewReader(string(data))
	raw, err := command.CombinedOutput()
	if err != nil {
		t.Fatalf("Node oracle: %v\n%s", err, raw)
	}
	var baseline struct {
		ICU, Unicode string
		Lower        []string
		Words        [][]string
		Compare      [][]int
	}
	if err := json.Unmarshal(raw, &baseline); err != nil {
		t.Fatal(err)
	}
	if baseline.ICU != "78.3" || baseline.Unicode != "17.0" {
		t.Fatalf("oracle must be pinned Node ICU78.3/Unicode17: %+v", baseline)
	}
	for i, input := range inputs {
		source, destination, locale, status := units(input), make([]uint16, len(units(input))*3+8), []byte{0}, int32(0)
		var pins runtime.Pinner
		for _, pointer := range []any{&source[0], &destination[0], &locale[0], &status} {
			pins.Pin(pointer)
		}
		length := engine.api.lower(&destination[0], int32(len(destination)), &source[0], int32(len(source)-1), &locale[0], &status)
		pins.Unpin()
		if status > 0 || length < 0 || int(length) > len(destination) {
			t.Fatalf("public u_strToLower status=%d length=%d", status, length)
		}
		if got := string(utf16.Decode(destination[:length])); got != baseline.Lower[i] {
			t.Errorf("C ABI lower %q: %q want %q", input, got, baseline.Lower[i])
		}
		if got := engine.Lower(input); got != baseline.Lower[i] {
			t.Errorf("lower %q: %q want %q", input, got, baseline.Lower[i])
		}
		words, err := engine.Words(input)
		if err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(words, baseline.Words[i]) {
			t.Errorf("words %q: %q want %q", input, words, baseline.Words[i])
		}
		for j, right := range inputs {
			if got := engine.Compare(input, right); got != baseline.Compare[i][j] {
				t.Errorf("compare %q %q: %d want %d", input, right, got, baseline.Compare[i][j])
			}
		}
	}
	if err := engine.Err(); err != nil {
		t.Fatal(err)
	}
	t.Logf("ICU78.3/Unicode17: %d lower, %d word corpora, %d collation pairs", len(inputs), len(inputs), len(inputs)*len(inputs))
}

func copyBundle(t *testing.T, source, target string) {
	t.Helper()
	if err := os.MkdirAll(target, 0755); err != nil {
		t.Fatal(err)
	}
	entries, err := os.ReadDir(source)
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		raw, err := os.ReadFile(filepath.Join(source, entry.Name()))
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(target, entry.Name()), raw, 0755); err != nil {
			t.Fatal(err)
		}
	}
}

func childProbe(t *testing.T, executable, directory, cwd, mode string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	command := exec.CommandContext(ctx, executable, "-test.run=^TestBundleChild$", "-test.v")
	command.Dir = cwd
	for _, value := range os.Environ() {
		key, _, _ := strings.Cut(value, "=")
		if !strings.EqualFold(key, "AIOS_ICU_LIBRARY_DIR") && !strings.EqualFold(key, "AIOS_ICU_CHILD") {
			command.Env = append(command.Env, value)
		}
	}
	command.Env = append(command.Env, "AIOS_ICU_LIBRARY_DIR="+directory, "AIOS_ICU_CHILD="+mode)
	raw, err := command.CombinedOutput()
	if err != nil {
		t.Fatalf("isolated %s probe: %v\n%s", mode, err, raw)
	}
	t.Logf("%s: %s", mode, strings.TrimSpace(string(raw)))
}

func TestBundleChild(t *testing.T) {
	mode := os.Getenv("AIOS_ICU_CHILD")
	if mode == "" {
		return
	}
	engine, err := New()
	if strings.HasPrefix(mode, "reject:") {
		if err == nil {
			engine.Close()
			t.Fatal("invalid bundle accepted")
		}
		if !strings.Contains(err.Error(), strings.TrimPrefix(mode, "reject:")) {
			t.Fatalf("wrong rejection: %v", err)
		}
		if len(libraries) != 0 {
			t.Fatal("failed binding entered successful-library cache")
		}
		return
	}
	if err != nil {
		t.Fatal(err)
	}
	defer engine.Close()
	if engine.Version() != "78.3.0.0" || engine.Lower("\uA7CB") != "ɤ" {
		t.Fatal("wrong packaged library")
	}
	second, err := New()
	if err != nil {
		t.Fatal(err)
	}
	defer second.Close()
	if second.api != engine.api {
		t.Fatal("successful binding not cached")
	}
}

func TestBundleIsolationAndDiscovery(t *testing.T) {
	source := preparedBundle(t)
	executable, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	for _, scenario := range []string{"unicode", "missing-data", "wrong-version", "corrupt-data", "wrong-library", "automatic"} {
		t.Run(scenario, func(t *testing.T) {
			root := t.TempDir()
			directory := filepath.Join(root, "用户 资料", "运行库")
			copyBundle(t, source, directory)
			mode, binary := "ok", executable
			manifestFile := filepath.Join(directory, "manifest.json")
			raw, err := os.ReadFile(manifestFile)
			if err != nil {
				t.Fatal(err)
			}
			var manifest map[string]any
			if err := json.Unmarshal(raw, &manifest); err != nil {
				t.Fatal(err)
			}
			files := manifest["files"].(map[string]any)
			dataName := files["data"].(map[string]any)["name"].(string)
			switch scenario {
			case "missing-data":
				if err := os.Remove(filepath.Join(directory, dataName)); err != nil {
					t.Fatal(err)
				}
				mode = "reject:ICU data"
			case "wrong-version":
				manifest["icu"] = "72.1.0.0"
				raw, _ = json.Marshal(manifest)
				if err := os.WriteFile(manifestFile, raw, 0644); err != nil {
					t.Fatal(err)
				}
				mode = "reject:78.3"
			case "corrupt-data":
				if err := os.WriteFile(filepath.Join(directory, dataName), []byte("wrong payload"), 0644); err != nil {
					t.Fatal(err)
				}
				mode = "reject:SHA-256"
			case "wrong-library":
				files["common"], files["i18n"] = files["i18n"], files["common"]
				raw, _ = json.Marshal(manifest)
				if err := os.WriteFile(manifestFile, raw, 0644); err != nil {
					t.Fatal(err)
				}
				mode = "reject:ICU"
			case "automatic":
				platform := manifest["platform"].(string)
				adjacent := filepath.Join(root, "icu", platform)
				copyBundle(t, directory, adjacent)
				binary = filepath.Join(root, filepath.Base(executable))
				data, err := os.ReadFile(executable)
				if err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(binary, data, 0755); err != nil {
					t.Fatal(err)
				}
				directory = ""
			}
			// CWD deliberately contains a valid data DLL/ELF; rejected bundles cannot use it.
			childProbe(t, binary, directory, source, mode)
		})
	}
}

func TestRuntimeVersionGate(t *testing.T) {
	for _, scenario := range []string{"old-ICU", "old-Unicode", "wrong-data", "wrong-CLDR", "data-error"} {
		t.Run(scenario, func(t *testing.T) {
			err := validateICU(func(name string, value *byte, status *int32) error {
				versions := map[string][4]byte{"u_getVersion": {78, 3}, "u_getUnicodeVersion": {17}, "u_getDataVersion": {78, 3}, "ulocdata_getCLDRVersion": {48}}
				switch scenario {
				case "old-ICU":
					versions["u_getVersion"] = [4]byte{72, 1}
				case "old-Unicode":
					versions["u_getUnicodeVersion"] = [4]byte{15}
				case "wrong-data":
					versions["u_getDataVersion"] = [4]byte{78, 2}
				case "wrong-CLDR":
					versions["ulocdata_getCLDRVersion"] = [4]byte{42}
				case "data-error":
					if name == "u_getDataVersion" {
						*status = 2
					}
				}
				*(*[4]byte)(unsafe.Pointer(value)) = versions[name]
				return nil
			})
			if err == nil || !strings.Contains(err.Error(), "incompatible") {
				t.Fatalf("version mismatch accepted: %v", err)
			}
		})
	}
}

func TestDefaultDirectoryAndDependencyErrorBoundary(t *testing.T) {
	preparedBundle(t)
	engine, err := NewWithDirectory("")
	if err != nil {
		t.Fatal("empty directory must honor configured process bundle", err)
	}
	engine.Close()
	_, err = NewWithDirectory(t.TempDir())
	if err == nil || errors.Is(err, os.ErrNotExist) || !strings.Contains(err.Error(), "ICU") {
		t.Fatalf("missing dependency must not look like an absent event directory: %v", err)
	}
}
