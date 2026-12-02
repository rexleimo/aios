package delivery

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"
	"unicode/utf16"

	"github.com/rexleimo/aios/packages/aios-native/internal/contextdb/query/value"
	"github.com/rexleimo/aios/packages/aios-native/internal/contextdb/store"
	"github.com/rexleimo/aios/packages/aios-native/internal/memory/store/files"
)

func obj(pairs ...any) map[string]any {
	v := make(map[string]any, len(pairs)/2)
	for n := 0; n < len(pairs); n += 2 {
		v[pairs[n].(string)] = pairs[n+1]
	}
	return v
}
func cloneMap(m map[string]any) map[string]any {
	out := make(map[string]any, len(m))
	for k, v := range m {
		out[k] = v
	}
	return out
}
func get(v any, key string) any {
	if m, ok := v.(map[string]any); ok {
		return m[key]
	}
	return nil
}
func str(v any) string {
	if !value.Truth(v) {
		return ""
	}
	return value.String(v)
}
func trim(v any) string { return strings.TrimSpace(str(v)) }
func first(values ...any) any {
	for _, v := range values {
		if value.Truth(v) {
			return v
		}
	}
	if len(values) > 0 {
		return values[len(values)-1]
	}
	return nil
}
func boolVal(v any) bool {
	b, _ := v.(bool)
	return b
}
func normalizeRef(v string) string {
	return strings.TrimPrefix(strings.ReplaceAll(strings.TrimSpace(v), `\`, "/"), "./")
}
func array(v any) []any {
	switch items := v.(type) {
	case []any:
		return items
	case []string:
		out := make([]any, len(items))
		for i, item := range items {
			out[i] = item
		}
		return out
	case []map[string]any:
		out := make([]any, len(items))
		for i, item := range items {
			out[i] = item
		}
		return out
	default:
		return nil
	}
}
func raw(v any) ([]byte, error) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		return nil, err
	}
	return bytes.TrimSuffix(buf.Bytes(), []byte("\n")), nil
}
func digest(v any) string {
	b, _ := raw(v)
	return files.SHA256Bytes(b)
}
func unitLen(s string) int { return len(utf16.Encode([]rune(s))) }
func sliceUnits(s string, maxUnits int) string {
	units := utf16.Encode([]rune(s))
	if len(units) > maxUnits {
		units = units[:maxUnits]
	}
	return string(utf16.Decode(units))
}
func (s Service) timestamp() string {
	now := time.Now()
	if s.Now != nil {
		now = s.Now()
	}
	return now.UTC().Format("2006-01-02T15:04:05.000Z")
}
func (s Service) data(root string) (*store.Store, error) {
	return store.Open(store.Config{Workspace: root, Env: s.Env})
}
func contained(root, target string) bool {
	relative, err := filepath.Rel(root, target)
	return err == nil && relative != ".." && !strings.HasPrefix(relative, ".."+string(filepath.Separator)) && !filepath.IsAbs(relative)
}
func localRef(root, input string) (ref, path string, valid bool) {
	input = normalizeRef(input)
	if input == "" {
		return "", "", false
	}
	root, _ = files.ResolvePath(root)
	path = input
	if !filepath.IsAbs(path) {
		path = filepath.Join(root, path)
	}
	path, _ = files.ResolvePath(path)
	if contained(root, path) {
		ref, _ = filepath.Rel(root, path)
		if ref == "." {
			ref = ""
		}
		return normalizeRef(ref), path, true
	}
	realRoot, e1 := filepath.EvalSymlinks(root)
	realTarget, e2 := filepath.EvalSymlinks(path)
	if e1 == nil && e2 == nil && contained(realRoot, realTarget) {
		ref, _ = filepath.Rel(realRoot, realTarget)
		if ref == "." {
			ref = ""
		}
		return normalizeRef(ref), realTarget, true
	}
	return input, "", false
}
func physicalRef(root, input string) (ref, path string, valid bool) {
	ref, path, valid = localRef(root, input)
	if !valid {
		return
	}
	realRoot, e1 := filepath.EvalSymlinks(root)
	realTarget, e2 := filepath.EvalSymlinks(path)
	if os.IsNotExist(e1) || os.IsNotExist(e2) {
		return
	}
	if e1 != nil || e2 != nil || !contained(realRoot, realTarget) {
		return ref, "", false
	}
	return ref, realTarget, true
}
func workspaceRef(root, input string) string {
	ref, _, valid := localRef(root, input)
	if valid {
		return ref
	}
	return normalizeRef(input)
}
func comparison(v string) string {
	v = normalizeRef(v)
	if runtime.GOOS == "windows" {
		v = strings.ToLower(v)
	}
	return v
}

type source struct {
	ref, hash, reason, content, excerpt string
	exists                              bool
	size                                int64
}

func readSource(ctx context.Context, root, ref, expected string, assembly bool) (source, error) {
	if err := ctx.Err(); err != nil {
		return source{}, err
	}
	normal, path, valid := physicalRef(root, ref)
	out := source{ref: normal}
	if !valid {
		out.reason = "invalid_ref"
		return out, nil
	}
	content, err := os.ReadFile(path)
	if err != nil {
		out.reason = "unreadable_source"
		if os.IsNotExist(err) {
			out.reason = "missing_source"
		}
		return out, nil
	}
	out.hash = files.SHA256Bytes(content)
	out.size = int64(len(content))
	out.exists = true
	if !assembly {
		return out, nil
	}
	if expected != "" && out.hash != expected {
		out.exists = false
		out.reason = "source_changed_before_delivery"
		return out, nil
	}
	out.content = strings.ToValidUTF8(string(content), "\ufffd")
	if strings.ContainsRune(out.content, 0) {
		out.exists = false
		out.reason = "binary_source"
		out.content = ""
		return out, nil
	}
	out.excerpt = strings.ReplaceAll(out.content, "\r\n", "\n")
	if unitLen(out.excerpt) > 160 {
		out.excerpt = sliceUnits(out.excerpt, 160) + "\n[excerpt truncated]"
	}
	return out, nil
}
func (s source) metadata() map[string]any {
	return obj("ref", s.ref, "exists", s.exists, "sourceHash", s.hash, "sourceReason", s.reason)
}
func persistValue(path string, v any) error {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(v); err != nil {
		return err
	}
	return files.AtomicText(path, buf.String())
}
