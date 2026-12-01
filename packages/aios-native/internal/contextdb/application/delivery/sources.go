package delivery

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"time"

	"github.com/rexleimo/aios/packages/aios-native/internal/contextdb/store"
	j "github.com/rexleimo/aios/packages/aios-native/internal/interception/jsonvalue"
	"github.com/rexleimo/aios/packages/aios-native/internal/memory/store/files"
	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
)

func obj(pairs ...any) j.Value {
	v := j.Obj()
	for n := 0; n < len(pairs); n += 2 {
		v.Set(pairs[n].(string), val(pairs[n+1]))
	}
	return v
}
func val(v any) j.Value {
	switch x := v.(type) {
	case j.Value:
		return x
	case string:
		return j.Str(x)
	case bool:
		return j.Bool(x)
	case int:
		return j.Num(float64(x))
	case int64:
		return j.Num(float64(x))
	case float64:
		return j.Num(x)
	case []string:
		a := j.Arr()
		for _, s := range x {
			a.Items = append(a.Items, j.Str(s))
		}
		return a
	case nil:
		return j.Value{Kind: j.Null}
	default:
		panic("unsupported internal delivery value")
	}
}
func str(v j.Value) string  { return j.First(v, j.Str("")).JSString() }
func trim(v j.Value) string { return text16.TrimSpace(str(v)) }
func normalizeRef(v string) string {
	return strings.TrimPrefix(strings.ReplaceAll(text16.TrimSpace(v), `\`, "/"), "./")
}
func array(v j.Value) []j.Value {
	if v.Kind == j.Array {
		return v.Items
	}
	return nil
}
func stable(v j.Value) j.Value {
	if v.Kind == j.Array {
		out := j.Arr()
		for _, x := range v.Items {
			out.Items = append(out.Items, stable(x))
		}
		return out
	}
	if v.Kind != j.Object {
		return v
	}
	keys := v.Keys()
	sort.Slice(keys, func(a, b int) bool { return utf16Less(keys[a], keys[b]) })
	out := j.Obj()
	for _, key := range keys {
		out.Set(key, stable(v.Get(key)))
	}
	return out
}
func utf16Less(a, b string) bool {
	x, y := text16.Units(a), text16.Units(b)
	for n := 0; n < len(x) && n < len(y); n++ {
		if x[n] != y[n] {
			return x[n] < y[n]
		}
	}
	return len(x) < len(y)
}
func digest(v j.Value) string       { raw, _ := j.Stringify(stable(v), 0); return files.SHA256Bytes(raw) }
func raw(v j.Value) ([]byte, error) { return j.Stringify(v, 0) }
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
		v = text16.RootLower(v)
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
	out.content = text16.DecodeUTF8(content)
	if strings.ContainsRune(out.content, 0) {
		out.exists = false
		out.reason = "binary_source"
		out.content = ""
		return out, nil
	}
	out.excerpt = strings.ReplaceAll(out.content, "\r\n", "\n")
	if len(text16.Units(out.excerpt)) > 160 {
		out.excerpt = text16.Slice(out.excerpt, 0, 160) + "\n[excerpt truncated]"
	}
	return out, nil
}
func (s source) metadata() j.Value {
	return obj("ref", s.ref, "exists", s.exists, "sourceHash", s.hash, "sourceReason", s.reason)
}
func persistValue(path string, value j.Value) error {
	raw, err := j.Stringify(value, 2)
	if err != nil {
		return err
	}
	return files.AtomicText(path, string(raw)+"\n")
}
