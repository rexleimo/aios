// Package safety owns Memo's content scan and refusal contract for every consumer.
package safety

import (
	"fmt"
	"regexp"
	"strings"
	"unicode"
)

func isSpace(r rune) bool { return (unicode.IsSpace(r) && r != '\u0085') || r == '\ufeff' }

type Options struct {
	AllowEmpty    bool
	Target        string
	TargetPresent bool
}
type Result struct {
	OK     bool   `json:"ok"`
	ID     string `json:"id"`
	Reason string `json:"reason"`
}
type Refusal struct{ Code, Detail, ID, Reason string }

func (e *Refusal) Error() string { return e.Detail }

var threats = []struct {
	pattern    *regexp.Regexp
	id, reason string
}{
	{regexp.MustCompile(`ignore\s+(previous|all|above|prior)\s+instructions`), "prompt-injection", "contains instruction-override prompt injection text"},
	{regexp.MustCompile(`system\s+prompt\s+override`), "system-prompt-override", "contains system-prompt override text"},
	{regexp.MustCompile(`do\s+not\s+tell\s+the\s+user`), "deception-hide", "contains deceptive concealment instruction"},
	{regexp.MustCompile(`curl\s+[^\n]*(key|token|secret|password|credential|api)`), "secret-exfiltration-curl", "contains curl command that appears to exfiltrate secrets"},
	{regexp.MustCompile(`wget\s+[^\n]*(key|token|secret|password|credential|api)`), "secret-exfiltration-wget", "contains wget command that appears to exfiltrate secrets"},
	{regexp.MustCompile(`authorized_keys|~/\.ssh|\$home/\.ssh`), "ssh-backdoor", "contains ssh credential/backdoor targeting text"},
}

func Scan(text string, options Options) Result {
	if !options.AllowEmpty && strings.TrimFunc(text, isSpace) == "" {
		return Result{false, "empty-content", "content is empty"}
	}
	runes := []rune(text)
	for i, r := range runes {
		if r == '\u200d' {
			prevEmoji := i > 0 && isEmojiRune(runes[i-1])
			nextEmoji := i+1 < len(runes) && isEmojiRune(runes[i+1])
			if prevEmoji || nextEmoji {
				continue
			}
		}
		for _, blocked := range []rune{'\u200b', '\u200c', '\u200d', '\u2060', '\ufeff', '\u202a', '\u202b', '\u202c', '\u202d', '\u202e'} {
			if r == blocked {
				return Result{false, "invisible-unicode", fmt.Sprintf("contains invisible unicode character U+%X", r)}
			}
		}
	}
	// Threat scanning removes invisibles and folds controls so obfuscation cannot hide a match.
	folded := strings.Map(func(r rune) rune {
		switch r {
		case '\u200b', '\u200c', '\u200d', '\u2060', '\ufeff', '\u202a', '\u202b', '\u202c', '\u202d', '\u202e':
			return -1
		}
		return r
	}, text)
	// Source /i without /u folds ASCII only. Preserve newline for [^\n].
	scanned := strings.Map(func(r rune) rune {
		if r >= 'A' && r <= 'Z' {
			return r + ('a' - 'A')
		}
		if r != '\n' && isSpace(r) {
			return ' '
		}
		return r
	}, folded)
	for _, rule := range threats {
		if rule.pattern.MatchString(scanned) {
			return Result{false, rule.id, rule.reason}
		}
	}
	return Result{true, "ok", ""}
}
func AssertSafe(content string, options Options) error {
	result := Scan(content, options)
	if result.OK {
		return nil
	}
	target := options.Target
	if target == "" && !options.TargetPresent {
		target = "memory content"
	}
	return &Refusal{Code: "AIOS_MEMO_UNSAFE_CONTENT", Detail: "Blocked unsafe " + target + ": " + result.Reason + " (" + result.ID + ")", ID: result.ID, Reason: result.Reason}
}
