package aging

import (
	"crypto/sha256"
	"encoding/hex"
	"regexp"
	"strings"
)

// MaxCompactTokens bounds the high-signal fact tokens kept in a compacted view.
const MaxCompactTokens = 48

var highSignalPatterns = []*regexp.Regexp{
	regexp.MustCompile("`[^`\\n]+`"),
	regexp.MustCompile(`(?i)https?://[^\s)>\]]+`),
	regexp.MustCompile(`(?:^|[\s(])((?:/|\.{1,2}/)?(?:[A-Za-z0-9_.-]+/)+[A-Za-z0-9_.-]+)`),
	regexp.MustCompile(`\b[A-Za-z0-9_-]+\.[A-Za-z][A-Za-z0-9]{0,8}\b`),
	regexp.MustCompile(`\b[A-Z][A-Z0-9_]{2,}\b`),
	regexp.MustCompile(`\b[A-Za-z]+_[A-Za-z0-9_]+\b`),
	regexp.MustCompile(`\b(?:E[A-Z0-9]{2,}|[A-Z]{2,}[_-]?\d{2,}|[45]\d\d)\b`),
}

type Compacted struct {
	Text   string   `json:"text"`
	Tokens []string `json:"tokens"`
	Digest string   `json:"digest"`
}

// ExtractTokens returns up to 48 unique high-signal tokens (paths, symbols,
// error codes, URLs, inline code) in source order.
func ExtractTokens(body string) []string {
	tokens := []string{}
	seen := map[string]bool{}
	add := func(token string) {
		token = strings.Trim(strings.TrimSpace(token), ",;:")
		if token == "" || len(token) < 2 || seen[token] || len(tokens) >= MaxCompactTokens {
			return
		}
		seen[token] = true
		tokens = append(tokens, token)
	}
	for _, pattern := range highSignalPatterns {
		for _, match := range pattern.FindAllStringSubmatch(body, -1) {
			token := match[0]
			if len(match) > 1 && match[1] != "" {
				token = match[1]
			}
			add(token)
		}
	}
	return tokens
}

// Summarize produces an L0/first-paragraph summary. The first paragraph is
// kept intact (including single-newline multi-line bodies); when the body has
// more than one paragraph, the first non-empty line is prepended as a title.
func Summarize(body string) string {
	normalized := strings.ReplaceAll(strings.TrimSpace(body), "\r\n", "\n")
	if normalized == "" {
		return ""
	}
	paragraphs := regexp.MustCompile(`\n\s*\n`).Split(normalized, -1)
	first := strings.TrimSpace(paragraphs[0])
	if len(paragraphs) > 1 {
		title := ""
		for _, line := range strings.Split(normalized, "\n") {
			if line = strings.TrimSpace(line); line != "" {
				title = line
				break
			}
		}
		if title != "" && !strings.HasPrefix(first, title) {
			first = strings.TrimSpace(title + "\n" + first)
		}
	}
	runes := []rune(first)
	if len(runes) > 512 {
		first = string(runes[:512])
	}
	return first
}

func Digest(text string) string {
	sum := sha256.Sum256([]byte(text))
	return hex.EncodeToString(sum[:])
}

// Compact builds the zero-LLM suggestion: summary first, then bulleted
// high-signal tokens. It never mutates the source event.
func Compact(body string) Compacted {
	tokens := ExtractTokens(body)
	summary := Summarize(body)
	parts := []string{}
	if summary != "" {
		parts = append(parts, summary)
	}
	if len(tokens) > 0 {
		parts = append(parts, "Facts: "+strings.Join(tokens, " "))
	}
	text := strings.Join(parts, "\n\n")
	return Compacted{Text: text, Tokens: tokens, Digest: Digest(strings.TrimSpace(body))}
}

// IsCompactionProtected reports whether an event carries pinned or handoff
// markers that exclude it from tier-down.
func IsCompactionProtected(refs []string) bool {
	for _, ref := range refs {
		switch strings.ToLower(strings.TrimSpace(ref)) {
		case "pinned", "handoff", "kind:pinned", "kind:handoff":
			return true
		}
	}
	return false
}
