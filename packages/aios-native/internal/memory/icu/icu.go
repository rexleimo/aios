// Package icu provides pure-Go Unicode collation, root case folding, and word
// segmentation without external shared libraries or CGo.
package icu

import (
	"fmt"
	"os"
	"slices"
	"strings"
	"unicode"

	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
	"golang.org/x/text/collate"
	"golang.org/x/text/language"
)

// Engine owns one collator. Use a separate Engine per concurrent search.
type Engine struct {
	collator *collate.Collator
	locale   language.Tag
	err      error
}

// New constructs a pure-Go Engine using the detected default locale.
func New() (*Engine, error) {
	tag := defaultLocale()
	return &Engine{
		collator: collate.New(tag),
		locale:   tag,
	}, nil
}

// NewWithDirectory returns a pure-Go Engine. The legacy directory argument is
// accepted for caller compatibility and ignored because no external DLLs exist.
func NewWithDirectory(_ string) (*Engine, error) {
	return New()
}

// NewWithLocale constructs a pure-Go Engine for an explicit BCP-47 or POSIX
// locale identifier. An empty string selects the default locale.
func NewWithLocale(locale string) (*Engine, error) {
	tag, err := resolveLocale(locale)
	if err != nil {
		return nil, err
	}
	return &Engine{
		collator: collate.New(tag),
		locale:   tag,
	}, nil
}

// Close releases Engine resources. Pure-Go engines hold no external handles.
func (e *Engine) Close() {}

// Err returns any sticky engine error.
func (e *Engine) Err() error {
	if e == nil {
		return nil
	}
	return e.err
}

// Locale returns the resolved language tag used for collation.
func (e *Engine) Locale() language.Tag {
	if e == nil {
		return language.Und
	}
	return e.locale
}

// Lower shares the pinned Unicode 17 root casing owner with storage.
func (e *Engine) Lower(text string) string {
	if e != nil && e.err != nil {
		return ""
	}
	return text16.RootLower(text)
}

// Compare performs locale-aware Unicode collation returning -1, 0, or +1.
func (e *Engine) Compare(a, b string) int {
	if e == nil || e.collator == nil {
		return strings.Compare(a, b)
	}
	if order := e.collator.CompareString(a, b); order != 0 {
		return order
	}
	// Preserve deterministic ordering when WTF-8 lone surrogates are present.
	if hasLoneSurrogate(a) || hasLoneSurrogate(b) {
		return slices.Compare(text16.Units(a), text16.Units(b))
	}
	return 0
}

func hasLoneSurrogate(text string) bool {
	for i := 0; i+2 < len(text); i++ {
		if text[i] == 0xed && text[i+1] >= 0xa0 && text[i+1] <= 0xbf && text[i+2]&0xc0 == 0x80 {
			return true
		}
	}
	return false
}

// Version reports the built-in pure-Go Unicode implementation identifier.
func (e *Engine) Version() string {
	return "pure-go/unicode-" + unicode.Version
}

func defaultLocale() language.Tag {
	for _, key := range []string{"LC_ALL", "LC_COLLATE", "LANG"} {
		value := strings.TrimSpace(os.Getenv(key))
		if value == "" {
			continue
		}
		if tag, err := resolveLocale(value); err == nil {
			return tag
		}
	}
	return language.English
}

func resolveLocale(raw string) (language.Tag, error) {
	cleaned := strings.TrimSpace(raw)
	if cleaned == "" {
		return defaultLocale(), nil
	}
	if cut, _, ok := strings.Cut(cleaned, "."); ok {
		cleaned = cut
	}
	if cut, _, ok := strings.Cut(cleaned, "@"); ok {
		cleaned = cut
	}
	cleaned = strings.ReplaceAll(strings.TrimSpace(cleaned), "_", "-")
	switch strings.ToLower(cleaned) {
	case "", "c", "posix", "en-us-posix":
		return language.English, nil
	}
	tag, err := language.Parse(cleaned)
	if err != nil {
		return language.Und, fmt.Errorf("invalid locale %q: %w", raw, err)
	}
	return tag, nil
}
