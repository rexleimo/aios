package interception

import (
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"

	p "github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow/plan"
)

var errorPattern = regexp.MustCompile(`\b(error|failed|failure|exception|traceback|panic|fatal)\b`)
var keyPattern = regexp.MustCompile(`[a-z]:\\|\.m?[jt]s:\d+|\.tsx?:\d+|\.py:\d+|\.rs:\d+|\.go:\d+|exit code|status`)
var pathPattern = regexp.MustCompile(`[a-z]:\\[^ "'\n]+|[^ "'\n]+\.[cm]?[jt]sx?:\d+|[^ "'\n]+\.py:\d+|[^ "'\n]+\.rs:\d+|[^ "'\n]+\.go:\d+`)
var lowPattern = regexp.MustCompile(`\b(error|failed|failure|exception|traceback|panic|fatal)\b|[a-z]:\\|\.[cm]?[jt]sx?:\d+|\.\w+:\d+`)
var controlPattern = regexp.MustCompile(`model router|modelid=|clicommand=|role:|jobid:|decomposed work items|\bwi\.\d+\b|no-op handoff|do not run broad verification|output only|output contract|required fields|handoff|fromrole|torole`)
var codexPattern = regexp.MustCompile(`^([^\n\r\x{2028}\x{2029}]*?cliCommand=codex exec [^\n\r\x{2028}\x{2029}]*? -m [^\s\v"\x{00a0}\x{1680}\x{2000}-\x{200a}\x{2028}\x{2029}\x{202f}\x{205f}\x{3000}\x{feff}]+)`)

const spaceClass = `[\t\n\v\f\r \x{00a0}\x{1680}\x{2000}-\x{200a}\x{2028}\x{2029}\x{202f}\x{205f}\x{3000}\x{feff}]`

var promptPatterns = []*regexp.Regexp{
	regexp.MustCompile(`(` + spaceClass + `-p` + spaceClass + `+)[^\n\r\x{2028}\x{2029}]+$`),
	regexp.MustCompile(`(` + spaceClass + `--print` + spaceClass + `+)[^\n\r\x{2028}\x{2029}]+$`),
}

func lowerASCII(s string) string {
	b := []byte(s)
	for i, c := range b {
		if c >= 'A' && c <= 'Z' {
			b[i] = c + 32
		}
	}
	return string(b)
}
func runeLen(s string) int { return utf8.RuneCountInString(s) }
func clip(s string, n int) string {
	r := []rune(s)
	if len(r) > n {
		r = r[:n]
	}
	return string(r)
}
func lowSignal(s string) bool { return runeLen(s) >= 160 && !lowPattern.MatchString(lowerASCII(s)) }
func trimLine(line string) string {
	s := strings.TrimSpace(line)
	if strings.Contains(s, "cliCommand=") {
		if runeLen(s) <= 240 {
			return s
		}
		if m := codexPattern.FindStringSubmatch(s); m != nil {
			return m[1]
		}
		for _, pat := range promptPatterns {
			s = pat.ReplaceAllString(s, "${1}[prompt omitted]")
		}
		return clip(s, 240)
	}
	if runeLen(s) <= 240 {
		return s
	}
	signals := []string{}
	folded := lowerASCII(s)
	if m := pathPattern.FindStringIndex(folded); m != nil && runeLen(s[m[0]:m[1]]) <= 160 {
		signals = append(signals, "path="+s[m[0]:m[1]])
	}
	if m := errorPattern.FindString(folded); m != "" {
		signals = append(signals, "signal="+m)
	}
	ending := ""
	if len(signals) > 0 {
		ending = "; " + strings.Join(signals, "; ")
	}
	return "[long line omitted: " + strconv.Itoa(runeLen(s)) + " chars" + ending + "]"
}
func sliceEnd(n int, v p.Value) int {
	x := v.Number()
	if math.IsNaN(x) || x == 0 {
		return 0
	}
	if x >= float64(n) {
		return n
	}
	if x <= -float64(n) {
		return 0
	}
	i := int(math.Trunc(x))
	if i < 0 {
		return n + i
	}
	return i
}

// Shrink compacts raw tool output into bounded summary, keyLines, and errors.
func Shrink(raw, exit, limits p.Value) (p.Value, error) {
	text := p.Coalesce(raw, p.Str("")).String()
	errors, keys := []string{}, []string{}
	if text == "" {
		return shrinkResult("", keys, errors, "", "empty"), nil
	}
	if limits.Kind == p.NullKind {
		return p.Value{}, fmt.Errorf("limits must not be null")
	}
	lines := strings.Split(text, "\n")
	for i := 0; i < len(lines)-1; i++ {
		lines[i] = strings.TrimSuffix(lines[i], "\r")
	}
	errorLimit := p.Coalesce(limits.Get("maxErrorLines"), p.Num(8))
	for _, line := range lines {
		if errorPattern.MatchString(lowerASCII(line)) {
			errors = append(errors, trimLine(line))
			if float64(len(errors)) >= errorLimit.Number() {
				break
			}
		}
	}
	seen := map[string]bool{}
	for _, s := range errors {
		seen[s] = true
	}
	keyLimit := p.Coalesce(limits.Get("maxKeyLines"), p.Num(12))
	for _, line := range lines {
		s := trimLine(line)
		if s == "" || seen[s] {
			continue
		}
		folded := lowerASCII(s)
		if controlPattern.MatchString(folded) || keyPattern.MatchString(folded) {
			keys = append(keys, s)
			seen[s] = true
			if float64(len(keys)) >= keyLimit.Number() {
				break
			}
		}
	}
	if len(keys) == 0 {
		head := 3
		if len(lines) < head {
			head = len(lines)
		}
		tail := len(lines) - 3
		if tail < 0 {
			tail = 0
		}
		samples := append(append([]string{}, lines[:head]...), lines[tail:]...)
		for _, line := range samples {
			s := trimLine(line)
			if s == "" || seen[s] {
				continue
			}
			if lowSignal(s) {
				keys = append(keys, "[long low-signal line omitted: "+strconv.Itoa(runeLen(s))+" chars]")
				continue
			}
			keys = append(keys, s)
			seen[s] = true
			if float64(len(keys)) >= keyLimit.Number() {
				break
			}
		}
	}
	summary := ""
	if len(errors) > 0 {
		summary = errors[0]
	} else {
		parts := []string{}
		for _, line := range lines {
			s := trimLine(line)
			if s == "" {
				continue
			}
			if lowSignal(s) {
				s = "[long low-signal line omitted: " + strconv.Itoa(runeLen(s)) + " chars]"
			}
			parts = append(parts, s)
		}
		summaryLimit := p.Coalesce(limits.Get("maxSummaryLines"), p.Num(8))
		end := sliceEnd(len(parts), summaryLimit)
		summary = strings.Join(parts[:end], " | ")
		if summary == "" {
			if exit.Kind == p.NumberKind && exit.Num == 0 {
				summary = "command completed with no output"
			} else {
				summary = "command exited with code " + exit.String()
			}
		}
	}
	compact := []string{}
	for _, s := range append(append([]string{summary}, errors...), keys...) {
		if s != "" {
			compact = append(compact, s)
		}
	}
	strategy := "small-output"
	if len(lines) > 12 {
		strategy = "head-tail-error-paths"
	}
	return shrinkResult(summary, keys, errors, strings.Join(compact, "\n"), strategy), nil
}
func shrinkResult(summary string, keys, errors []string, compact, strategy string) p.Value {
	return p.Obj(p.Field("summary", p.Str(summary)), p.Field("keyLines", stringsValue(keys)), p.Field("errors", stringsValue(errors)), p.Field("compactText", p.Str(compact)), p.Field("strategy", p.Str(strategy)))
}
