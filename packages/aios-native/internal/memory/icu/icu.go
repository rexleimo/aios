// Package icu uses public ICU C APIs for the Unicode operations used by recall.
// No C compiler or Node process is required at runtime.
package icu

import (
	"fmt"
	"os"
	"runtime"
	"unsafe"

	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
)

type bindings struct {
	wordOpen      func(int32, *byte, *uint16, int32, *int32) uintptr
	first         func(uintptr) int32
	next          func(uintptr) int32
	status        func(uintptr) int32
	wordClose     func(uintptr)
	lower         func(*uint16, int32, *uint16, int32, *byte, *int32) int32
	colOpen       func(*byte, *int32) uintptr
	compare       func(uintptr, *uint16, int32, *uint16, int32) int32
	colClose      func(uintptr)
	version       func(*byte)
	defaultLocale func() *byte
}

// Engine owns one collator. Use a separate Engine per concurrent search.
type Engine struct {
	api      *bindings
	collator uintptr
	err      error
	locale   []byte
}

func New() (*Engine, error) { return NewWithDirectory(os.Getenv("AIOS_ICU_LIBRARY_DIR")) }

// NewWithDirectory optionally loads an explicitly packaged ICU distribution.
func NewWithDirectory(directory string) (*Engine, error) {
	api, err := load(directory)
	if err != nil {
		return nil, err
	}
	status := int32(0)
	var pins runtime.Pinner
	pins.Pin(&status)
	defer pins.Unpin()
	var locale []byte
	// V8 maps ICU's C/POSIX fallback to en-US before constructing Intl objects.
	if api.defaultLocale != nil {
		pointer := api.defaultLocale()
		name := []byte{}
		for i := 0; pointer != nil && i < 256; i++ {
			b := *(*byte)(unsafe.Add(unsafe.Pointer(pointer), i))
			if b == 0 {
				break
			}
			name = append(name, b)
		}
		if string(name) == "en_US_POSIX" || string(name) == "c" {
			locale = []byte("en_US\x00")
		}
	}
	var localePointer *byte
	if len(locale) > 0 {
		pins.Pin(&locale[0])
		localePointer = &locale[0]
	}
	collator := api.colOpen(localePointer, &status)
	if status > 0 || collator == 0 {
		if collator != 0 {
			api.colClose(collator)
		}
		return nil, fmt.Errorf("ICU default collator: status %d", status)
	}
	return &Engine{api: api, collator: collator, locale: locale}, nil
}

func (e *Engine) Close() {
	if e.collator != 0 {
		e.api.colClose(e.collator)
		e.collator = 0
	}
}

func (e *Engine) Err() error { return e.err }

func units(text string) []uint16 {
	// Include storage even for empty strings; lengths always exclude terminator.
	return append(text16.Units(text), 0)
}

// Lower shares the pinned Unicode 17 root casing owner with storage. ICU remains
// responsible for word segmentation and collation, independently of lowercase.
func (e *Engine) Lower(text string) string {
	if e.err != nil {
		return ""
	}
	return text16.RootLower(text)
}

// Words returns ICU word-like segments, preserving original case.
func (e *Engine) Words(text string) ([]string, error) {
	source := units(text)
	status := int32(0)
	var pins runtime.Pinner
	pins.Pin(&source[0])
	pins.Pin(&status)
	defer pins.Unpin()
	var locale *byte
	if len(e.locale) > 0 {
		pins.Pin(&e.locale[0])
		locale = &e.locale[0]
	}
	iterator := e.api.wordOpen(1, locale, &source[0], int32(len(source)-1), &status)
	if status > 0 || iterator == 0 {
		if iterator != 0 {
			e.api.wordClose(iterator)
		}
		return nil, fmt.Errorf("ICU word iterator: status %d", status)
	}
	defer e.api.wordClose(iterator)
	words := []string{}
	start := e.api.first(iterator)
	for end := e.api.next(iterator); end != -1; end = e.api.next(iterator) {
		category := e.api.status(iterator)
		if category >= 100 && category < 500 {
			words = append(words, text16.FromUnits(source[start:end]))
		}
		start = end
	}
	return words, nil
}

func (e *Engine) Compare(a, b string) int {
	left, right := units(a), units(b)
	var pins runtime.Pinner
	pins.Pin(&left[0])
	pins.Pin(&right[0])
	defer pins.Unpin()
	return int(e.api.compare(e.collator, &left[0], int32(len(left)-1), &right[0], int32(len(right)-1)))
}

func (e *Engine) Version() string {
	var version [4]byte
	var pins runtime.Pinner
	pins.Pin(&version[0])
	defer pins.Unpin()
	e.api.version((*byte)(unsafe.Pointer(&version[0])))
	return fmt.Sprintf("%d.%d.%d.%d", version[0], version[1], version[2], version[3])
}
