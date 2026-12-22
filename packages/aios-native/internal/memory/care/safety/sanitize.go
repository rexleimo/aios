package safety

import (
	"fmt"
	"regexp"
	"sort"
	"strings"
	"unicode"
)

// Redaction is an additive receipt entry for one redacted credential kind.
type Redaction struct {
	Kind  string `json:"kind"`
	Count int    `json:"count"`
}

// SanitizeResult carries cleaned text and the structured redaction receipt.
type SanitizeResult struct {
	Text       string      `json:"text"`
	Redactions []Redaction `json:"redactions"`
}

var (
	ansiPattern         = regexp.MustCompile(`\x1b(?:\[[0-?]*[ -/]*[@-~]|\][^\x07\x1b]*(?:\x07|\x1b\\)?|[@-Z\\-_])`)
	pemFullPattern      = regexp.MustCompile(`(?s)-----BEGIN [A-Z0-9 ]*PRIVATE KEY-----.*?-----END [A-Z0-9 ]*PRIVATE KEY-----`)
	pemTruncatedPattern = regexp.MustCompile(`-----BEGIN [A-Z0-9 ]*PRIVATE KEY-----(?:\r?\n[A-Za-z0-9+/=._-]{8,})+`)
	pgpFullPattern      = regexp.MustCompile(`(?s)` + "-----BEGIN PGP " + "PRIVATE KEY BLOCK-----" + `.*?` + "-----END PGP " + "PRIVATE KEY BLOCK-----")
	pgpTruncatedPattern = regexp.MustCompile(`-----BEGIN PGP ` + "PRIVATE KEY BLOCK" + `-----(?:\r?\n[A-Za-z0-9+/=._-]{8,})+`)
	urlCredsRe          = regexp.MustCompile(`(?i)([a-z][a-z0-9+.-]*://)[^\s/:@]+:[^\s/@]*@`)
	jwtPattern          = regexp.MustCompile(`eyJ[A-Za-z0-9_-]{4,}\.[A-Za-z0-9_-]{4,}\.[A-Za-z0-9_-]*`)
	apiKeyPatterns      = []*regexp.Regexp{
		regexp.MustCompile(`sk-ant-[A-Za-z0-9_-]{10,}`),
		regexp.MustCompile(`sk_(?:live|test)_[A-Za-z0-9]{10,}`),
		regexp.MustCompile(`sk-[A-Za-z0-9_-]{16,}`),
		regexp.MustCompile(`gh[pousr]_[A-Za-z0-9]{20,}`),
		regexp.MustCompile(`AKIA[0-9A-Z]{16}`),
		regexp.MustCompile(`xox[baprs]-[A-Za-z0-9-]{10,}`),
		regexp.MustCompile(`AIza[0-9A-Za-z_-]{35}`),
		regexp.MustCompile(`(?i)bearer\s+[A-Za-z0-9._~+/-]{20,}=*`),
	}
	keyValuePattern = regexp.MustCompile(`(?i)\b([A-Za-z0-9_.-]*(?:api[_-]?key|access[_-]?token|refresh[_-]?token|id[_-]?token|auth[_-]?token|token|client[_-]?secret|secret(?:[_-]?key)?|password|passwd|credential(?:s)?|access[_-]?key))"?\s*([:=])\s*("([^"\n]*)"|'([^'\n]*)'|[^\s,;&]+)`)
)

type redactor struct {
	text   string
	counts map[string]int
}

func (r *redactor) add(kind string, n int) {
	if n > 0 {
		r.counts[kind] += n
	}
}

func (r *redactor) replaceRegex(pattern *regexp.Regexp, kind, replacement string) {
	matches := pattern.FindAllStringIndex(r.text, -1)
	if len(matches) == 0 {
		return
	}
	r.add(kind, len(matches))
	r.text = pattern.ReplaceAllString(r.text, replacement)
}

func isEmojiRune(r rune) bool {
	return r >= 0x1F000 || (r >= 0x2600 && r <= 0x27BF) || (r >= 0x2300 && r <= 0x23FF) || r == 0xFE0F || r == 0x20E3
}

func stripControls(text string) string {
	text = ansiPattern.ReplaceAllString(text, "")
	// Normalize CRLF before stripping so Windows PEM/PGP header and body lines
	// stay contiguous enough for credential redaction.
	text = strings.ReplaceAll(text, "\r\n", "\n")
	var b strings.Builder
	b.Grow(len(text))
	runes := []rune(text)
	for i, r := range runes {
		switch {
		case r == 0:
			continue
		case r == '\n' || r == '\t':
			b.WriteRune(r)
		case r == '\u0085':
			// Preserve NEL: it is content in ECMAScript/CLI whitespace contracts.
			b.WriteRune(r)
		case r == '\r':
			b.WriteByte(' ')
		case r == '\v' || r == '\f':
			b.WriteByte(' ')
		case r < 0x20 || r == 0x7f:
			continue
		case r == '\u200d':
			// Keep ZWJ only inside emoji sequences; otherwise strip.
			prevEmoji := i > 0 && isEmojiRune(runes[i-1])
			nextEmoji := i+1 < len(runes) && isEmojiRune(runes[i+1])
			if prevEmoji || nextEmoji {
				b.WriteRune(r)
			}
		case r == '\u200b' || r == '\u200c' || r == '\u2060' || r == '\ufeff' || (r >= '\u202a' && r <= '\u202e') || (r >= '\u2066' && r <= '\u2069'):
			// Bidi and zero-width formatting characters are stripped.
		case unicode.IsControl(r):
			continue
		default:
			b.WriteRune(r)
		}
	}
	return b.String()
}

func isPlaceholder(value string) bool {
	v := strings.TrimSpace(strings.Trim(value, `"'`))
	if v == "" || strings.HasPrefix(v, "[REDACTED:") {
		return true
	}
	lower := strings.ToLower(v)
	if strings.HasPrefix(v, "<") && strings.HasSuffix(v, ">") {
		return true
	}
	if (strings.HasPrefix(v, "${") && strings.HasSuffix(v, "}")) || (strings.HasPrefix(v, "{{") && strings.HasSuffix(v, "}}")) {
		return true
	}
	if strings.HasPrefix(lower, "your_") || strings.Contains(lower, "example") || strings.HasPrefix(lower, "xxx") {
		return true
	}
	for _, r := range v {
		if r != '*' {
			return false
		}
	}
	return true
}

func redact(text string) (string, []Redaction) {
	r := &redactor{text: text, counts: map[string]int{}}
	r.replaceRegex(pemFullPattern, "private_key", "[REDACTED:private_key]")
	r.replaceRegex(pgpFullPattern, "private_key", "[REDACTED:private_key]")
	r.replaceRegex(pemTruncatedPattern, "private_key", "[REDACTED:private_key]")
	r.replaceRegex(pgpTruncatedPattern, "private_key", "[REDACTED:private_key]")
	r.replaceRegex(urlCredsRe, "url_credentials", "${1}[REDACTED:"+"url_credentials"+"]@")
	r.replaceRegex(jwtPattern, "jwt", "[REDACTED:jwt]")
	for _, pattern := range apiKeyPatterns {
		r.replaceRegex(pattern, "api_key", "[REDACTED:api_key]")
	}
	r.text = keyValuePattern.ReplaceAllStringFunc(r.text, func(match string) string {
		parts := keyValuePattern.FindStringSubmatch(match)
		if len(parts) < 4 {
			return match
		}
		value := parts[3]
		if len(parts) >= 5 && parts[4] != "" {
			value = parts[4]
		} else if len(parts) >= 6 && parts[5] != "" {
			value = parts[5]
		}
		if isPlaceholder(value) {
			return match
		}
		r.add("key_value", 1)
		prefix := parts[1] + parts[2]
		if strings.HasPrefix(parts[3], `"`) {
			return prefix + `"[REDACTED:key_value]"`
		}
		if strings.HasPrefix(parts[3], `'`) {
			return prefix + `'[REDACTED:key_value]'`
		}
		return prefix + "[REDACTED:key_value]"
	})
	receipt := make([]Redaction, 0, len(r.counts))
	for kind, count := range r.counts {
		receipt = append(receipt, Redaction{Kind: kind, Count: count})
	}
	sort.Slice(receipt, func(i, j int) bool { return receipt[i].Kind < receipt[j].Kind })
	return r.text, receipt
}

// SanitizeIngress is the single Go ingress sanitizer: strip controls, refuse
// prompt injection, redact credentials, and return an additive receipt.
func SanitizeIngress(text string, options Options) (SanitizeResult, error) {
	cleaned := stripControls(text)
	if result := Scan(cleaned, options); !result.OK {
		return SanitizeResult{Text: cleaned, Redactions: []Redaction{}}, &Refusal{Code: "AIOS_MEMO_UNSAFE_CONTENT", Detail: unsafeDetail(result, options), ID: result.ID, Reason: result.Reason}
	}
	out, receipt := redact(cleaned)
	return SanitizeResult{Text: out, Redactions: receipt}, nil
}

// FormatRedactionReceipt renders an additive, deterministic receipt line.
func FormatRedactionReceipt(redactions []Redaction) string {
	if len(redactions) == 0 {
		return ""
	}
	parts := make([]string, 0, len(redactions))
	for _, entry := range redactions {
		parts = append(parts, fmt.Sprintf("%s=%d", entry.Kind, entry.Count))
	}
	return "redactions: " + strings.Join(parts, ",")
}

// Sanitize is a short alias for SanitizeIngress.
func Sanitize(text string, options Options) (SanitizeResult, error) {
	return SanitizeIngress(text, options)
}

func unsafeDetail(result Result, options Options) string {
	target := options.Target
	if target == "" && !options.TargetPresent {
		target = "memory content"
	}
	return "Blocked unsafe " + target + ": " + result.Reason + " (" + result.ID + ")"
}
