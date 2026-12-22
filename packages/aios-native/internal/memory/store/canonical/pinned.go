package canonical

import (
	"context"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/rexleimo/aios/packages/aios-native/internal/memory/care/safety"
	"github.com/rexleimo/aios/packages/aios-native/internal/memory/icu"
)

type PinnedOptions struct {
	Storage      string
	Space        string
	Content      string
	ExpectedHash *string
}
type PinnedLine struct {
	No   int    `json:"no"`
	Text string `json:"text"`
}
type RenderedPinned struct {
	MaxChars        int          `json:"maxChars"`
	Lines           []PinnedLine `json:"lines"`
	Truncated       bool         `json:"truncated"`
	Chars           int          `json:"chars"`
	Remaining       int          `json:"remaining"`
	EntriesTotal    int          `json:"entriesTotal"`
	EntriesIncluded int          `json:"entriesIncluded"`
	EntriesDropped  int          `json:"entriesDropped"`
	IncludedEntries []string     `json:"includedEntries"`
}
type PinnedReceipt struct {
	Served          bool `json:"served"`
	Chars           int  `json:"chars"`
	MaxChars        int  `json:"maxChars"`
	EntriesTotal    int  `json:"entriesTotal"`
	EntriesIncluded int  `json:"entriesIncluded"`
	EntriesDropped  int  `json:"entriesDropped"`
}

func NormalizePinnedContent(content string) string {
	v := strings.TrimRightFunc(content, jsSpace)
	if v != "" {
		return v + "\n"
	}
	return ""
}
func PinnedContentHash(content string) string { return hashText(NormalizePinnedContent(content)) }
func ClampPinnedMaxChars(n int) int {
	if n < 512 {
		return 512
	}
	if n > 20000 {
		return 20000
	}
	return n
}

var pinnedSeparators = regexp.MustCompile(`\n{2,}`)

func pinnedEntries(content string) []string {
	out := []string{}
	for _, v := range pinnedSeparators.Split(content, -1) {
		v = trim(v)
		if v != "" {
			out = append(out, v)
		}
	}
	return out
}

func SelectPinnedWindow(entries []string, limit int) []string {
	return SelectPinnedWindowSource(entries, float64(limit))
}

// SelectPinnedWindowSource preserves the exported source helper's unbounded
// numeric budget, including NaN and infinity, outside the rendered clamp.
func SelectPinnedWindowSource(entries []string, limit float64) []string {
	total := 0
	for _, entry := range entries {
		total += LengthUTF16(entry) + 2
	}
	reserve := 0.0
	if float64(total) > limit {
		reserve = math.Floor(limit / 4)
		if reserve > 96 {
			reserve = 96
		}
	}
	picked := map[int]bool{}
	used := 0
	try := func(i int) bool {
		cost := LengthUTF16(entries[i]) + 1
		if len(picked) > 0 {
			cost += 2
		}
		if float64(used+cost)+reserve > limit {
			return false
		}
		picked[i] = true
		used += cost
		return true
	}
	for i, entry := range entries {
		if !strings.HasPrefix(entry, "[checkpoint]") {
			try(i)
		}
	}
	for i := len(entries) - 1; i >= 0; i-- {
		if strings.HasPrefix(entries[i], "[checkpoint]") && !try(i) {
			break
		}
	}
	out := []string{}
	for i, entry := range entries {
		if picked[i] {
			out = append(out, entry)
		}
	}
	return out
}

// RenderPinned projects the manual rules and latest checkpoint suffix inside
// the JavaScript UTF-16 budget, retaining file chronology and a drop marker.
func RenderPinned(content string, maxChars int) RenderedPinned {
	limit := ClampPinnedMaxChars(maxChars)
	normalized := NormalizePinnedContent(content)
	entries := pinnedEntries(normalized)
	selected := SelectPinnedWindow(entries, limit)
	dropped := len(entries) - len(selected)
	included := ""
	if len(selected) > 0 {
		included = strings.Join(selected, "\n\n") + "\n"
	}
	if len(entries) > 0 && len(selected) == 0 {
		included = SliceUTF16(normalized, 0, limit)
		if last := strings.LastIndex(included, "\n"); last >= 0 {
			included = included[:last+1]
		}
	} else if dropped > 0 {
		marker := fmt.Sprintf("[pinned window: %d of %d entries served; %d older entries not injected]\n", len(selected), len(entries), dropped)
		if LengthUTF16(included)+LengthUTF16(marker) <= limit {
			included += marker
		}
	}
	rows := strings.Split(included, "\n")
	if len(rows) > 0 && rows[len(rows)-1] == "" {
		rows = rows[:len(rows)-1]
	}
	lines := []PinnedLine{}
	for i, row := range rows {
		lines = append(lines, PinnedLine{i + 1, row})
	}
	chars := LengthUTF16(included)
	// A cut between surrogate halves still occupies exactly one UTF-16 unit in
	// JavaScript. Retain that unit until an explicit JSON or UTF-8 boundary.
	return RenderedPinned{limit, lines, LengthUTF16(normalized) > limit, chars, limit - chars, len(entries), len(selected), dropped, selected}
}

func PinnedServeReceipt(content string, maxChars int) PinnedReceipt {
	r := RenderPinned(content, maxChars)
	entries := pinnedEntries(NormalizePinnedContent(content))
	served := false
	if len(entries) > 0 {
		served = contains(r.IncludedEntries, entries[len(entries)-1])
	}
	return PinnedReceipt{served, r.Chars, r.MaxChars, r.EntriesTotal, r.EntriesIncluded, r.EntriesDropped}
}

func (s *Store) pinnedPath(storage, space string) (string, error) {
	resolved, err := s.storage(storage)
	if err != nil {
		return "", err
	}
	return filepath.Join(s.MemoRoot, resolved, "pinned", SanitizeSpace(space)+".md"), nil
}
func (s *Store) ReadPinned(storage, space string) (string, error) {
	file, err := s.pinnedPath(storage, space)
	if err != nil {
		return "", err
	}
	return readText(file)
}
func stalePinned(content string) error {
	return &Error{Code: "AIOS_MEMO_PINNED_STALE", Message: "pinned content changed since read; re-read and retry", CurrentHash: PinnedContentHash(content)}
}

func (s *Store) WritePinned(ctx context.Context, options PinnedOptions) (string, error) {
	file, err := s.pinnedPath(options.Storage, options.Space)
	if err != nil {
		return "", err
	}
	sanitized, err := safety.SanitizeIngress(options.Content, safety.Options{AllowEmpty: true, Target: "pinned memory"})
	if err != nil {
		return "", err
	}
	next := NormalizePinnedContent(sanitized.Text)
	err = s.locked(ctx, func() error {
		if options.ExpectedHash != nil {
			current, err := readText(file)
			if err != nil {
				return err
			}
			if PinnedContentHash(current) != *options.ExpectedHash {
				return stalePinned(current)
			}
		}
		return writeText(file, next)
	})
	if err != nil {
		return "", err
	}
	return next, nil
}

func (s *Store) AppendPinned(ctx context.Context, options PinnedOptions) (string, error) {
	file, err := s.pinnedPath(options.Storage, options.Space)
	if err != nil {
		return "", err
	}
	sanitized, err := safety.SanitizeIngress(options.Content, safety.Options{AllowEmpty: true, Target: "pinned memory"})
	if err != nil {
		return "", err
	}
	addition := trim(sanitized.Text)
	if addition == "" {
		return readText(file)
	}
	next := ""
	err = s.locked(ctx, func() error {
		current, err := readText(file)
		if err != nil {
			return err
		}
		if options.ExpectedHash != nil && PinnedContentHash(current) != *options.ExpectedHash {
			return stalePinned(current)
		}
		existing := strings.TrimSuffix(NormalizePinnedContent(current), "\n")
		next = addition + "\n"
		if existing != "" {
			next = existing + "\n\n" + next
		}
		return writeText(file, next)
	})
	if err != nil {
		return "", err
	}
	return next, nil
}

type PinnedEntry struct{ SafeSpace, Content string }

func (s *Store) ReadPinnedEntries(ctx context.Context, storage string) ([]PinnedEntry, error) {
	resolved, err := NormalizeStorage(storage)
	if err != nil {
		return nil, err
	}
	files, err := recursiveFiles(filepath.Join(s.MemoRoot, resolved, "pinned"), func(file string) bool { return strings.HasSuffix(file, ".md") }, s.eventEntries)
	if err != nil {
		return nil, err
	}
	out := []PinnedEntry{}
	for _, file := range files {
		if err = ctx.Err(); err != nil {
			return nil, err
		}
		content, err := readText(file)
		if err != nil {
			return nil, err
		}
		if content != "" {
			out = append(out, PinnedEntry{strings.TrimSuffix(filepath.Base(file), ".md"), content})
		}
	}
	return out, nil
}
func (s *Store) WritePinnedEntries(ctx context.Context, storage string, entries []PinnedEntry) error {
	resolved, err := NormalizeStorage(storage)
	if err != nil {
		return err
	}
	for _, entry := range entries {
		if err = ctx.Err(); err != nil {
			return err
		}
		if err = writeText(filepath.Join(s.MemoRoot, resolved, "pinned", entry.SafeSpace+".md"), entry.Content); err != nil {
			return err
		}
	}
	return nil
}

// CanonicalFiles owns source digest traversal. Collector and digest intentionally
// differ: split's top-level JSON participates only in the digest.
func (s *Store) CanonicalFiles(ctx context.Context, storage string) ([]string, error) {
	resolved, err := NormalizeStorage(storage)
	if err != nil {
		return nil, err
	}
	if err = ctx.Err(); err != nil {
		return nil, err
	}
	files := []string{}
	if resolved == "file" {
		file := filepath.Join(s.MemoRoot, "file/events.jsonl")
		if _, err := os.Stat(file); err == nil {
			files = append(files, file)
		}
	} else {
		files, err = recursiveFiles(filepath.Join(s.MemoRoot, "split/events"), func(file string) bool { return strings.HasSuffix(file, ".json") }, s.eventEntries)
		if err != nil {
			return nil, err
		}
	}
	pins, err := recursiveFiles(filepath.Join(s.MemoRoot, resolved, "pinned"), func(file string) bool { return strings.HasSuffix(file, ".md") }, s.eventEntries)
	if err != nil {
		return nil, err
	}
	files = append(files, pins...)
	if resolved == "split" && len(files) > 1 {
		u, err := icu.NewWithDirectory(s.LookupEnv("AIOS_ICU_LIBRARY_DIR"))
		if err != nil {
			return nil, err
		}
		defer u.Close()
		sort.SliceStable(files, func(i, j int) bool { return u.Compare(files[i], files[j]) < 0 })
		if err = u.Err(); err != nil {
			return nil, err
		}
	}
	return files, nil
}
