package icu

import (
	"reflect"
	"sort"
	"strings"
	"sync"
	"testing"

	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
	"golang.org/x/text/language"
)

func TestPureGoEngineRequiresNoEnvVars(t *testing.T) {
	t.Setenv("AIOS_ICU_LIBRARY_DIR", "")
	t.Setenv("LC_ALL", "")
	t.Setenv("LC_COLLATE", "")
	t.Setenv("LANG", "")

	engine, err := New()
	if err != nil {
		t.Fatalf("New() failed: %v", err)
	}
	defer engine.Close()

	if !strings.HasPrefix(engine.Version(), "pure-go/") {
		t.Fatalf("unexpected Version(): %q", engine.Version())
	}
	if engine.Locale() != language.English {
		t.Fatalf("default locale = %v, want %v", engine.Locale(), language.English)
	}
	if err := engine.Err(); err != nil {
		t.Fatalf("unexpected Err(): %v", err)
	}

	// Legacy NewWithDirectory accepts empty or nonexistent paths without failing.
	for _, dir := range []string{"", t.TempDir(), "/nonexistent/icu/dir"} {
		alt, err := NewWithDirectory(dir)
		if err != nil {
			t.Fatalf("NewWithDirectory(%q) failed: %v", dir, err)
		}
		alt.Close()
	}
}

func TestCaseFoldingAndRootLower(t *testing.T) {
	engine, err := New()
	if err != nil {
		t.Fatal(err)
	}
	defer engine.Close()

	cases := []struct {
		input string
		want  string
	}{
		{"Hello WORLD", "hello world"},
		{"İ I", "i\u0307 i"},
		{"ΟΣ ΣΟ ΟΣΑ", "ος σο οσα"},
		{"A\u0345Σ", "a\u0345ς"},
		{"\uA7CB", "ɤ"},
		{"日本語カタカナ", "日本語カタカナ"},
		{"a\x00中文\x00B", "a\x00中文\x00b"},
		{"A" + text16.FromUnits([]uint16{0xd800}) + "Σ", "a" + text16.FromUnits([]uint16{0xd800}) + "σ"},
		{"ΟΣ" + text16.FromUnits([]uint16{0xdc00}), "ος" + text16.FromUnits([]uint16{0xdc00})},
	}
	for _, tc := range cases {
		if got := engine.Lower(tc.input); got != tc.want {
			t.Errorf("Lower(%q) = %q, want %q", tc.input, got, tc.want)
		}
	}
}

func TestCollationAndUnicodeSorting(t *testing.T) {
	engine, err := NewWithLocale("en-US")
	if err != nil {
		t.Fatal(err)
	}
	defer engine.Close()

	// Canonical equivalence: NFC vs NFD compare equal.
	if got := engine.Compare("memo:é", "memo:e\u0301"); got != 0 {
		t.Fatalf("Compare(NFC, NFD) = %d, want 0", got)
	}

	// Case and accent sorting order matches Unicode collation.
	items := []string{"z.json", "É.json", "B.json", "a.json", "b.json", "A.json"}
	sort.SliceStable(items, func(i, j int) bool {
		return engine.Compare(items[i], items[j]) < 0
	})
	want := []string{"a.json", "A.json", "b.json", "B.json", "É.json", "z.json"}
	if !reflect.DeepEqual(items, want) {
		t.Fatalf("sorted = %q, want %q", items, want)
	}

	// Embedded NUL bytes are handled cleanly without truncation.
	if got := engine.Compare("a\x00b", "a\x00c"); got >= 0 {
		t.Fatalf("Compare with embedded NUL = %d, want < 0", got)
	}

	// Lone surrogates encoded as WTF-8 preserve deterministic ordering.
	hi := text16.FromUnits([]uint16{0xd800})
	lo := text16.FromUnits([]uint16{0xdc00})
	if got := engine.Compare(hi, lo); got != -1 {
		t.Fatalf("Compare(0xd800, 0xdc00) = %d, want -1", got)
	}
	if got := engine.Compare(lo, hi); got != 1 {
		t.Fatalf("Compare(0xdc00, 0xd800) = %d, want 1", got)
	}
	if got := engine.Compare(hi, hi); got != 0 {
		t.Fatalf("Compare(0xd800, 0xd800) = %d, want 0", got)
	}
}

func TestLocaleHandling(t *testing.T) {
	// POSIX / C locales fall back to English.
	for _, raw := range []string{"C", "POSIX", "en_US_POSIX", "en_US.UTF-8"} {
		e, err := NewWithLocale(raw)
		if err != nil {
			t.Fatalf("NewWithLocale(%q) failed: %v", raw, err)
		}
		if e.Compare("apple", "Banana") >= 0 {
			t.Errorf("locale %q: expected apple < Banana", raw)
		}
		e.Close()
	}

	// Swedish sorts 'ö' after 'z', whereas English sorts 'ö' with 'o' (before 'z').
	en, err := NewWithLocale("en-US")
	if err != nil {
		t.Fatal(err)
	}
	defer en.Close()
	sv, err := NewWithLocale("sv-SE")
	if err != nil {
		t.Fatal(err)
	}
	defer sv.Close()

	if en.Compare("ö", "z") >= 0 {
		t.Errorf("en-US: expected ö < z, got %d", en.Compare("ö", "z"))
	}
	if sv.Compare("ö", "z") <= 0 {
		t.Errorf("sv-SE: expected ö > z, got %d", sv.Compare("ö", "z"))
	}

	// Environment locale parsing via LC_ALL.
	t.Setenv("LC_ALL", "sv_SE.UTF-8")
	fromEnv, err := New()
	if err != nil {
		t.Fatal(err)
	}
	defer fromEnv.Close()
	if fromEnv.Compare("ö", "z") <= 0 {
		t.Errorf("LC_ALL=sv_SE.UTF-8: expected ö > z, got %d", fromEnv.Compare("ö", "z"))
	}

	// Explicit invalid locale returns an error.
	if _, err := NewWithLocale("invalid!!locale"); err == nil {
		t.Fatal("expected error for invalid locale tag")
	}
}

func TestWordsSegmentation(t *testing.T) {
	engine, err := New()
	if err != nil {
		t.Fatal(err)
	}
	defer engine.Close()

	cases := []struct {
		input string
		want  []string
	}{
		{"", []string{}},
		{"Hello CLIENT_ORDER 123.4", []string{"Hello", "CLIENT_ORDER", "123.4"}},
		{"don't stop a.b-c _", []string{"don't", "stop", "a", "b", "c"}},
		{"中文数据库", []string{"中文数据库"}},
		{"日本語の文章カタカナ", []string{"日本語", "の", "文章", "カタカナ"}},
		{"한국어 테스트", []string{"한국어", "테스트"}},
		{"İ I ΟΣ ΣΟ ΟΣΑ", []string{"İ", "I", "ΟΣ", "ΣΟ", "ΟΣΑ"}},
		{"a\x00中文\x00b", []string{"a", "中文", "b"}},
		{"👩🏽‍💻𠮷野家😀 mémoire", []string{"𠮷野家", "mémoire"}},
		{"A" + text16.FromUnits([]uint16{0xd800}) + "Σ", []string{"A", "Σ"}},
	}
	for _, tc := range cases {
		got, err := engine.Words(tc.input)
		if err != nil {
			t.Fatalf("Words(%q) error: %v", tc.input, err)
		}
		if !reflect.DeepEqual(got, tc.want) {
			t.Errorf("Words(%q) = %q, want %q", tc.input, got, tc.want)
		}
	}
}

func TestConcurrentEngines(t *testing.T) {
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			engine, err := New()
			if err != nil {
				t.Error(err)
				return
			}
			defer engine.Close()
			for j := 0; j < 50; j++ {
				words, err := engine.Words("中文\x00数据库")
				if err != nil || len(words) != 2 {
					t.Errorf("words=%q err=%v", words, err)
				}
				if engine.Lower("İ ΟΣ") != "i\u0307 ος" {
					t.Error("root lowercase mismatch")
				}
				if engine.Compare("alpha", "Beta") >= 0 {
					t.Error("unexpected collation order")
				}
			}
		}()
	}
	wg.Wait()
}
