package packet

import (
	"fmt"
	"math"
	"regexp"
	"strings"

	"github.com/rexleimo/aios/packages/aios-native/internal/contextdb/query/value"
)

var important = regexp.MustCompile(`(?i)\b(error|failed|failure|exception|timeout|panic|blocked|retry|todo|next(?:\s+action)?|fix|bug|regression|cannot|can't|unable|denied|forbidden|auth)\b`)
var stackLine = regexp.MustCompile(`(?i)^\s*(?:at\s+\S+|traceback\b|caused by:|file\s+".+", line \d+|[a-z0-9_.-]+error:)`)
var commandSignal = regexp.MustCompile(`(?i)\b(?:npm|pnpm|yarn|git|node|python|pytest|cargo|go\s+test|make|cmake|bun)\b`)

const filePattern = `([A-Za-z0-9._/\\-]+\.(?:ts|tsx|js|jsx|mjs|cjs|py|json|md|sh|yaml|yml|toml|rs|go|java|rb|php|cpp|c|h))`

var fileSignal = regexp.MustCompile(`(?i)` + filePattern)
var fileTerms = regexp.MustCompile(filePattern)
var keywords = regexp.MustCompile(`\b(error|failed|failure|exception|timeout|panic|blocked|retry|todo|fix|bug|regression|auth|denied|forbidden)\b`)
var ansi = regexp.MustCompile("\x1b\\[[0-9;]*[A-Za-z]")
var protectedSignal = regexp.MustCompile(`(?i)\b(next action|todo|blocked|failure|error|fix)\b`)

func importantText(s string) bool {
	return important.MatchString(s) || commandSignal.MatchString(s) || fileSignal.MatchString(s)
}
func compress(text value.Text, aggressive bool) value.Text {
	raw := strings.ReplaceAll(ansi.ReplaceAllString(text.String(), ""), "\r\n", "\n")
	lines := strings.Split(raw, "\n")
	for i, line := range lines {
		lines[i] = value.Units(strings.ReplaceAll(line, "\t", "  ")).TrimEnd().String()
	}
	for len(lines) > 0 && value.TrimString(lines[0]) == "" {
		lines = lines[1:]
	}
	for len(lines) > 0 && value.TrimString(lines[len(lines)-1]) == "" {
		lines = lines[:len(lines)-1]
	}
	if len(lines) == 0 {
		return value.Inline(raw)
	}
	repeats := 2
	if aggressive {
		repeats = 1
	}
	collapsed := []string{}
	for i := 0; i < len(lines); {
		signature := value.TrimString(lines[i])
		end := i + 1
		for end < len(lines) && value.TrimString(lines[end]) == signature {
			end++
		}
		if signature == "" {
			if len(collapsed) == 0 || collapsed[len(collapsed)-1] != "" {
				collapsed = append(collapsed, "")
			}
		} else {
			for j := i; j < min(end, i+repeats); j++ {
				collapsed = append(collapsed, value.TrimString(lines[j]))
			}
			if end-i > repeats {
				collapsed = append(collapsed, fmt.Sprintf("... [%d repeated lines omitted]", end-i-repeats))
			}
		}
		i = end
	}
	lines = collapsed
	maximum, head, tail := 7, 3, 2
	if aggressive {
		maximum, head, tail = 4, 2, 1
	}
	collapsed = []string{}
	for i := 0; i < len(lines); {
		if !stackLine.MatchString(lines[i]) {
			collapsed = append(collapsed, lines[i])
			i++
			continue
		}
		end := i + 1
		for end < len(lines) && stackLine.MatchString(lines[end]) {
			end++
		}
		if end-i <= maximum {
			collapsed = append(collapsed, lines[i:end]...)
		} else {
			collapsed = append(collapsed, lines[i:i+head]...)
			collapsed = append(collapsed, fmt.Sprintf("... [%d stack lines omitted]", end-i-head-tail))
			collapsed = append(collapsed, lines[end-tail:end]...)
		}
		i = end
	}
	lines = collapsed
	maxLines := 70
	if aggressive {
		maxLines = 40
	}
	if len(lines) > maxLines {
		middle := lines[3 : len(lines)-3]
		kept := []string{}
		for _, line := range middle {
			if importantText(line) {
				kept = append(kept, line)
			}
		}
		kept = value.Take(kept, max(4, maxLines-7))
		omitted := max(0, len(middle)-len(kept))
		out := append([]string{}, lines[:3]...)
		out = append(out, kept...)
		if omitted > 0 {
			out = append(out, fmt.Sprintf("... [%d lines omitted]", omitted))
		}
		lines = append(out, lines[len(lines)-3:]...)
	}
	units := []value.Text{}
	for _, line := range lines {
		t := value.Units(line)
		if aggressive && len(t) > 220 && !importantText(line) {
			t = value.Concat(t.Slice(0, 220), " ... [trimmed]")
		}
		units = append(units, t)
	}
	return value.Lines(units).Trim()
}
func safeCompress(text value.Text, aggressive bool, l *value.Language) value.Text {
	candidate := compress(text, aggressive)
	if len(candidate.Trim()) == 0 || equalText(value.Inline(candidate), value.Inline(text)) {
		return text
	}
	terms := keywords.FindAllString(l.Lower(text.String()), -1)
	terms = append(terms, fileTerms.FindAllString(text.String(), -1)...)
	for i := range terms {
		terms[i] = l.Lower(terms[i])
	}
	terms = value.Unique(terms)
	if len(terms) > 0 {
		hits := 0
		lower := l.Lower(candidate.String())
		for _, term := range terms {
			if strings.Contains(lower, term) {
				hits++
			}
		}
		required := len(terms)
		if len(terms) > 3 {
			required = max(2, int(math.Ceil(float64(len(terms))*0.7)))
		}
		if hits < required {
			return text
		}
	}
	tokens := l.Tokens(text.String())
	if len(tokens) == 0 {
		return candidate
	}
	seen := map[string]bool{}
	for _, t := range l.Tokens(candidate.String()) {
		seen[t] = true
	}
	hits := 0
	for _, t := range tokens {
		if seen[t] {
			hits++
		}
	}
	threshold := 0.72
	if aggressive {
		threshold = 0.55
	}
	if float64(hits)/float64(len(tokens)) < threshold {
		return text
	}
	return candidate
}
func equalText(a, b value.Text) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}
func eventTokens(event R, text value.Text) int {
	return (len(value.Concat(value.String(value.Field(event, "role")), "/", value.String(value.Field(event, "kind")), ": ", value.Inline(text))) + 3) / 4
}
func truncate(text value.Text, budget float64) value.Text {
	limit := math.Max(32, math.Max(4, budget)*4)
	if float64(len(text)) <= limit {
		return text
	}
	// Convert only after the text length bounds the limit, avoiding overflow
	// for finite JavaScript budgets larger than a machine integer.
	maxChars := int(limit)
	if maxChars < 96 {
		return value.Concat(text.Slice(0, maxChars), " [truncated]")
	}
	marker := " ... [truncated] ... "
	available := max(16, maxChars-len(marker))
	head := max(12, int(math.Floor(float64(available)*0.65)))
	tail := max(4, available-head)
	return value.Concat(text.Slice(0, head), marker, text.Slice(-tail, len(text)))
}
