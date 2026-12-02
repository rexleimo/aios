package gateway

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
)

const redactedMarker = "[REDACTED]"

var (
	sensitiveHeaderExact = map[string]bool{
		"authorization":       true,
		"proxy-authorization": true,
		"x-api-key":           true,
		"api-key":             true,
		"x-auth-token":        true,
		"x-gateway-token":     true,
		"x-goog-api-key":      true,
		"cookie":              true,
		"set-cookie":          true,
	}
	sensitiveHeaderFragments = []string{
		"key", "token", "secret", "auth", "cookie", "credential", "password",
	}

	placeholderRE = regexp.MustCompile(`\{\{([A-Z_]+)_([a-f0-9]{8})\}\}`)
	bearerRE      = regexp.MustCompile(`(?i)\bBearer\s+[A-Za-z0-9._~+/=-]{6,}`)
	secretTokenRE = regexp.MustCompile(`\b(?:sk|pk|rk|ak|key|token|secret)[-_A-Za-z0-9]{12,}\b`)
	privateKeyRE  = regexp.MustCompile(`-----BEGIN [A-Z ]*PRIVATE KEY-----[\s\S]*?-----END [A-Z ]*PRIVATE KEY-----`)
	headerLeakRE  = regexp.MustCompile(`(?i)\b(x-api-key|authorization|api-key)\s*[:=]\s*([^\s,;]+)`)
	emailRE       = regexp.MustCompile(`\b[A-Za-z0-9._%+-]+@[A-Za-z0-9.-]+\.[A-Za-z]{2,}\b`)
)

// IsSensitiveHeader reports whether a header name carries credentials or secrets.
func IsSensitiveHeader(name string) bool {
	lower := strings.ToLower(strings.TrimSpace(name))
	if sensitiveHeaderExact[lower] {
		return true
	}
	for _, frag := range sensitiveHeaderFragments {
		if strings.Contains(lower, frag) {
			return true
		}
	}
	return false
}

// RedactHeaders returns a log-safe copy of h with all sensitive headers replaced
// by "[REDACTED]" and non-sensitive values scrubbed for inline secret tokens.
func RedactHeaders(h http.Header) map[string]string {
	if len(h) == 0 {
		return map[string]string{}
	}
	out := make(map[string]string, len(h))
	for name, values := range h {
		if IsSensitiveHeader(name) {
			out[name] = redactedMarker
			continue
		}
		out[name] = RedactValue(strings.Join(values, ", "))
	}
	return out
}

// RedactValue scrubs bearer tokens, API keys, private keys, and inline auth headers
// from free-form text (such as error messages or log fields).
func RedactValue(s string) string {
	if s == "" {
		return ""
	}
	out := privateKeyRE.ReplaceAllString(s, redactedMarker)
	out = bearerRE.ReplaceAllString(out, "Bearer "+redactedMarker)
	out = headerLeakRE.ReplaceAllString(out, "$1="+redactedMarker)
	out = secretTokenRE.ReplaceAllString(out, redactedMarker)
	return out
}

// MaskStore holds a request-local, in-memory mapping from deterministic placeholders
// back to original values. It is never persisted to disk or written to logs.
type MaskStore struct {
	mu     sync.RWMutex
	values map[string]string
}

// NewMaskStore allocates an empty request-local MaskStore.
func NewMaskStore() *MaskStore {
	return &MaskStore{values: map[string]string{}}
}

// Len returns the number of masked entries stored.
func (m *MaskStore) Len() int {
	if m == nil {
		return 0
	}
	m.mu.RLock()
	defer m.mu.RUnlock()
	return len(m.values)
}

// Set records a placeholder -> value mapping.
func (m *MaskStore) Set(placeholder, value string) {
	if m == nil {
		return
	}
	m.mu.Lock()
	m.values[placeholder] = value
	m.mu.Unlock()
}

// Get retrieves the original value for a placeholder.
func (m *MaskStore) Get(placeholder string) (string, bool) {
	if m == nil {
		return "", false
	}
	m.mu.RLock()
	v, ok := m.values[placeholder]
	m.mu.RUnlock()
	return v, ok
}

// PlaceholderFor computes the stable {{KIND_<8hex>}} placeholder matching masker.mjs.
func PlaceholderFor(kind, value string) string {
	sum := sha256.Sum256([]byte(value))
	return "{{" + kind + "_" + hex.EncodeToString(sum[:4]) + "}}"
}

// MaskText replaces detected secret patterns in text with stable placeholders,
// recording the reverse mapping in store when non-nil.
func MaskText(text string, store *MaskStore) string {
	if text == "" {
		return ""
	}
	replace := func(re *regexp.Regexp, kind, src string) string {
		return re.ReplaceAllStringFunc(src, func(match string) string {
			ph := PlaceholderFor(kind, match)
			store.Set(ph, match)
			return ph
		})
	}
	out := replace(privateKeyRE, "PRIVATE_KEY", text)
	out = replace(secretTokenRE, "API_KEY", out)
	out = replace(emailRE, "EMAIL", out)
	return out
}

// UnmaskText restores known placeholders in text using store.
// Unknown placeholders are left untouched (fail-closed).
func UnmaskText(text string, store *MaskStore) string {
	if text == "" || store == nil || store.Len() == 0 {
		return text
	}
	return placeholderRE.ReplaceAllStringFunc(text, func(ph string) string {
		if orig, ok := store.Get(ph); ok {
			return orig
		}
		return ph
	})
}

// MaskAny recursively masks string values in a decoded JSON structure.
func MaskAny(v any, store *MaskStore) any {
	switch val := v.(type) {
	case string:
		return MaskText(val, store)
	case []any:
		out := make([]any, len(val))
		for i, item := range val {
			out[i] = MaskAny(item, store)
		}
		return out
	case map[string]any:
		out := make(map[string]any, len(val))
		for k, item := range val {
			out[k] = MaskAny(item, store)
		}
		return out
	default:
		return v
	}
}

// UnmaskAny recursively restores placeholders in a decoded JSON structure.
func UnmaskAny(v any, store *MaskStore) any {
	if store == nil || store.Len() == 0 {
		return v
	}
	switch val := v.(type) {
	case string:
		return UnmaskText(val, store)
	case []any:
		out := make([]any, len(val))
		for i, item := range val {
			out[i] = UnmaskAny(item, store)
		}
		return out
	case map[string]any:
		out := make(map[string]any, len(val))
		for k, item := range val {
			out[k] = UnmaskAny(item, store)
		}
		return out
	default:
		return v
	}
}

// M and A are compact aliases for untyped JSON objects and arrays.
type M = map[string]any
type A = []any

func cloneMap(src M) M {
	var dst M
	if raw, err := json.Marshal(src); err == nil {
		_ = json.Unmarshal(raw, &dst)
	}
	return nonNilMap(dst)
}
func nonNilMap(m M) M {
	if m == nil {
		return M{}
	}
	return m
}
func asMap(v any) M         { m, _ := v.(M); return m }
func asMapOrEmpty(v any) M  { return nonNilMap(asMap(v)) }
func asSlice(v any) A       { s, _ := v.(A); return s }
func asString(v any) string { s, _ := v.(string); return s }
func asBool(v any) bool     { b, _ := v.(bool); return b }
func asInt(v any) int {
	switch n := v.(type) {
	case float64:
		return int(n)
	case int:
		return n
	case int64:
		return int(n)
	}
	return 0
}
func asOptFloat(v any) *float64 {
	if f, ok := v.(float64); ok {
		return &f
	}
	return nil
}
func asStringSlice(v any) []string {
	if s, ok := v.(string); ok && s != "" {
		return []string{s}
	}
	var out []string
	for _, item := range asSlice(v) {
		if str := asString(item); str != "" {
			out = append(out, str)
		}
	}
	return out
}
func parseJSONObj(s string) M {
	var out M
	if strings.TrimSpace(s) != "" && json.Unmarshal([]byte(s), &out) == nil {
		return nonNilMap(out)
	}
	return M{}
}
func marshalJSONObj(m M) string {
	b, _ := json.Marshal(nonNilMap(m))
	return string(b)
}
func extractText(raw any) string {
	if s, ok := raw.(string); ok {
		return s
	}
	var b strings.Builder
	for _, item := range asSlice(raw) {
		m := asMap(item)
		if t := asString(m["type"]); t == "" || t == "text" || t == "input_text" || t == "output_text" {
			b.WriteString(asString(m["text"]))
		}
	}
	return b.String()
}

func decisionFileWriter(stateDir string) func(Decision) {
	var mu sync.Mutex
	logPath := filepath.Join(stateDir, "decisions.jsonl")
	return func(d Decision) {
		line, err := json.Marshal(d)
		if err != nil {
			return
		}
		mu.Lock()
		defer mu.Unlock()
		if err := os.MkdirAll(stateDir, 0o700); err != nil {
			return
		}
		if f, err := os.OpenFile(logPath, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600); err == nil {
			_, _ = f.Write(append(line, '\n'))
			_ = f.Close()
		}
	}
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}

func appendUnique(dst []string, items ...string) []string {
	for _, item := range items {
		if item == "" {
			continue
		}
		exists := false
		for _, e := range dst {
			if e == item {
				exists = true
				break
			}
		}
		if !exists {
			dst = append(dst, item)
		}
	}
	return dst
}
