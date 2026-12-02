// Package subcmd implements the native Memo CLI subcommands directly on top of
// internal/memory without spawning a Node runtime.
package subcmd

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"os"
	"regexp"
	"strconv"
	"strings"
	"unicode"

	"github.com/rexleimo/aios/packages/aios-native/internal/contextdb/query/value"
	"github.com/rexleimo/aios/packages/aios-native/internal/memory/store"
	"golang.org/x/text/cases"
	"golang.org/x/text/language"
)

const (
	SessionPrefix             = "workspace-memory--"
	DefaultListLimit          = 20
	DefaultRecallHighlights   = 3
	MaxPrintChars             = 12000
	DefaultPinnedMaxChars     = 5000
	MemoSummaryMaxChars       = 400
	memoSummaryMaxTokenRepeat = 2
)

// Error retains Memo's stable domain code and CLI exit contract.
type Error struct {
	Code    string
	Message string
}

func (e *Error) Error() string { return e.Message }
func (e *Error) ExitCode() int { return 1 }

func Usage(message string) error {
	return &Error{Code: "AIOS_MEMO_USAGE", Message: message + "\n\nRun: aios memo --help"}
}

// Context carries shared execution dependencies from the parent memo command.
type Context struct {
	Ctx             context.Context
	Store           *store.Store
	Space           string
	Output          io.Writer
	Error           io.Writer
	RuntimeIdentity map[string]any
	Storage         func() (string, error)
	LegacyRows      func(query string, limit int) ([]store.Event, error)
}

func (c *Context) Log(text string) {
	fmt.Fprintln(c.Output, text)
}

func (c *Context) PrintJSON(v any) error {
	raw, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	c.Log(string(raw))
	return nil
}

func (c *Context) SafePrint(text string) {
	out := text
	if store.LengthUTF16(out) > MaxPrintChars {
		out = store.SliceUTF16(out, 0, MaxPrintChars) + "\n[truncated]"
	}
	c.Log(TrimEnd(out))
}

func (c *Context) ResolveAgent(flagAgent string) string {
	if v := Trim(flagAgent); v != "" {
		return v
	}
	return Trim(os.Getenv("AIOS_AGENT_ID"))
}

func Whitespace(r rune) bool  { return (unicode.IsSpace(r) && r != '\u0085') || r == '\ufeff' }
func Trim(v string) string    { return strings.TrimFunc(v, Whitespace) }
func TrimEnd(v string) string { return strings.TrimRightFunc(v, Whitespace) }
func rootLower(v string) string {
	return cases.Lower(language.Und).String(v)
}
func asString(v any) string {
	if v == nil {
		return ""
	}
	if s, ok := v.(string); ok {
		return s
	}
	return fmt.Sprint(v)
}

var integerPrefix = regexp.MustCompile(`^[+-]?[0-9]+`)

func ParseInteger(raw string) (float64, bool) {
	v := integerPrefix.FindString(Trim(raw))
	if v == "" {
		return 0, false
	}
	n, err := strconv.ParseFloat(v, 64)
	return n, err == nil && !math.IsInf(n, 0)
}

func ParsePositiveInt(raw, flagName string) (int, error) {
	n, ok := ParseInteger(raw)
	if !ok || n < 1 || n > float64(math.MaxInt) {
		return 0, Usage(flagName + " must be a positive integer")
	}
	return int(n), nil
}

func SliceLimit(n float64) int {
	if n >= float64(math.MaxInt) {
		return math.MaxInt
	}
	return int(n)
}

func ParseISOFlag(raw, flagName string) (string, error) {
	v := Trim(raw)
	if v == "" {
		return "", nil
	}
	normalized := store.NormalizeISO(v)
	if normalized == "" {
		return "", Usage(flagName + " must be an ISO 8601 timestamp")
	}
	return normalized, nil
}

// SummarizeMemoText implements C4 summary level (~100 tokens per row) with
// degenerate token-run collapse (>2 repeats) before UTF-16 char capping.
func SummarizeMemoText(text string, maxChars int) string {
	if maxChars <= 0 {
		maxChars = MemoSummaryMaxChars
	}
	flat := strings.Join(strings.FieldsFunc(text, Whitespace), " ")
	if flat == "" {
		return ""
	}
	tokens := strings.Split(flat, " ")
	kept := make([]string, 0, len(tokens))
	for i := 0; i < len(tokens); i++ {
		if i >= memoSummaryMaxTokenRepeat && tokens[i] == tokens[i-1] && tokens[i] == tokens[i-2] {
			continue
		}
		kept = append(kept, tokens[i])
	}
	collapsed := len(kept) < len(tokens)
	summary := strings.Join(kept, " ")
	if store.LengthUTF16(summary) > maxChars {
		cut := maxChars - 1
		if cut < 0 {
			cut = 0
		}
		summary = store.SliceUTF16(summary, 0, cut) + "…"
	} else if collapsed {
		summary += "…"
	}
	return summary
}

// RenderMemoRow formats one memo event line at level "full" or "summary".
func RenderMemoRow(row store.Event, level string) string {
	ts, id, text := "", "", ""
	if value.Truth(row["ts"]) {
		ts = value.String(row["ts"])
	}
	if value.Truth(row["eventId"]) {
		id = " (" + value.String(row["eventId"]) + ")"
	}
	if value.Truth(row["text"]) {
		text = strings.Join(strings.FieldsFunc(value.String(row["text"]), Whitespace), " ")
	}
	if level == "summary" {
		text = SummarizeMemoText(text, MemoSummaryMaxChars)
	}
	refs := ExtractRowRefs(row)
	if len(refs) > 12 {
		refs = refs[:12]
	}
	label := ""
	if len(refs) > 0 {
		tagged := make([]string, len(refs))
		for i, r := range refs {
			tagged[i] = "#" + r
		}
		label = " " + strings.Join(tagged, " ")
	}
	return fmt.Sprintf("- [%s]%s%s: %s", ts, id, label, text)
}

func ExtractRowRefs(row store.Event) []string {
	refs := []string{}
	switch list := row["refs"].(type) {
	case []string:
		for _, ref := range list {
			if v := Trim(ref); v != "" {
				refs = append(refs, v)
			}
		}
	case []any:
		for _, ref := range list {
			if v := Trim(value.String(value.Or(ref, ""))); v != "" {
				refs = append(refs, v)
			}
		}
	}
	return refs
}

func EventString(row store.Event, key string) string {
	if row == nil || !value.Truth(row[key]) {
		return ""
	}
	return value.String(row[key])
}
