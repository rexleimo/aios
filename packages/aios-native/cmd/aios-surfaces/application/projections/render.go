package projections

import (
	"bytes"
	"fmt"
	"path/filepath"
	"strings"

	v "github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/application/configuration/values"
	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
)

const Begin = "<!-- AIOS NATIVE BEGIN -->"
const End = "<!-- AIOS NATIVE END -->"

type Operation struct {
	Kind, TargetPath string
	Content          *v.Value
}
type Repair struct{ ForceReplaceManagedFiles, ResetInvalidJSON bool }
type Rendered struct {
	Text   string
	Remove bool
	Status string
}

func HasManaged(text string) (bool, error) {
	text = text16.TrimSpace(text)
	begin, end := strings.Contains(text, Begin), strings.Contains(text, End)
	if begin != end {
		return false, fmt.Errorf("malformed managed markdown block")
	}
	return begin && end, nil
}
func trimEnd(text string) string { return strings.TrimRightFunc(text, text16.IsSpace) }
func stripBlock(text string) string {
	rows := strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n")
	out := []string{}
	skip := false
	for _, row := range rows {
		switch text16.TrimSpace(row) {
		case Begin:
			skip = true
			continue
		case End:
			skip = false
			continue
		}
		if !skip {
			out = append(out, row)
		}
	}
	return trimEnd(strings.Join(out, "\n"))
}
func wrap(body string) string { return Begin + "\n" + text16.TrimSpace(body) + "\n" + End + "\n" }
func equivalent(left, right *v.Value) bool {
	missing := func(value *v.Value) bool { return value == nil || value.Kind == v.Undefined }
	if missing(left) || missing(right) {
		return missing(left) && missing(right)
	}
	a, errA := left.Encode("", false)
	b, errB := right.Encode("", false)
	return errA == nil && errB == nil && bytes.Equal(a, b)
}
func objectText(text, file string) (*v.Value, error) {
	if text16.TrimSpace(text) == "" {
		return v.NewObject(), nil
	}
	parsed, err := v.Parse([]byte(text16.TrimSpace(text)))
	if err != nil {
		return nil, err
	}
	if parsed.Kind != v.Object {
		return nil, fmt.Errorf("expected JSON object for %s", file)
	}
	return parsed, nil
}
func merge(existing, fragment *v.Value, defaults bool) *v.Value {
	next := existing.Clone()
	for _, key := range fragment.Keys() {
		value, previous := fragment.Get(key), next.Get(key)
		if previous == nil {
			next.Set(key, value.Clone())
			continue
		}
		if previous.Kind == v.Object && value.Kind == v.Object {
			next.Set(key, merge(previous, value, defaults))
		} else if !defaults && previous.Kind == v.Array && value.Kind == v.Array {
			array := previous.Clone()
			for _, item := range value.Items {
				found := false
				for _, prior := range array.Items {
					found = found || equivalent(prior, item)
				}
				if !found {
					array.Items = append(array.Items, item.Clone())
				}
			}
			next.Set(key, array)
		} else if !defaults {
			next.Set(key, value.Clone())
		}
	}
	return next
}

func Render(previous string, exists bool, operation Operation, uninstall bool, repair Repair) (Rendered, error) {
	if result, handled, err := renderCanonical(previous, exists, operation, uninstall); handled {
		return result, err
	}
	result := Rendered{Text: previous, Status: "reused"}
	kind, file := operation.Kind, operation.TargetPath
	content := operation.Content
	if content == nil {
		content = v.NewObject()
	}
	managed, managedErr := HasManaged(previous)
	if uninstall {
		if !exists && previous == "" {
			return result, nil
		}
		switch kind {
		case "markdown-block":
			if managedErr != nil {
				return result, managedErr
			}
			if !managed {
				return result, nil
			}
			result.Text = stripBlock(text16.TrimSpace(previous))
			if result.Text != "" {
				result.Text += "\n"
			}
			result.Remove = result.Text == ""
		case "managed-file", "managed-exact-file":
			if managedErr != nil {
				return result, managedErr
			}
			if !managed {
				return result, nil
			}
			result.Text = ""
			result.Remove = true
		default:
			parsed, err := objectText(previous, file)
			if err != nil {
				return result, err
			}
			next := parsed.Clone()
			if kind == "json-default-merge" {
				for _, key := range content.Keys() {
					if equivalent(next.Get(key), content.Get(key)) {
						next.Delete(key)
					}
				}
				if equivalent(next, parsed) {
					return result, nil
				}
			} else {
				if parsed.Get("aiosNative") == nil {
					return result, nil
				}
				next.Delete("aiosNative")
			}
			if len(next.Keys()) == 0 {
				result.Text = ""
				result.Remove = true
			} else {
				raw, err := next.Encode("  ", false)
				if err != nil {
					return result, err
				}
				result.Text = string(raw) + "\n"
			}
		}
		result.Status = "removed"
		return result, nil
	}
	switch kind {
	case "markdown-block":
		if managedErr != nil {
			return result, managedErr
		}
		base := text16.TrimSpace(previous)
		if managed {
			base = stripBlock(base)
		}
		result.Text = wrap(content.CoerceString())
		if base != "" {
			result.Text = base + "\n\n" + result.Text
		}
	case "managed-file", "managed-exact-file":
		if previous != "" {
			if managedErr != nil && !repair.ForceReplaceManagedFiles {
				return result, fmt.Errorf("malformed managed block: %s", filepath.Base(file))
			}
			if !managed && !repair.ForceReplaceManagedFiles {
				return result, fmt.Errorf("unmanaged conflict: %s", filepath.Base(file))
			}
		}
		result.Text = wrap(content.CoerceString())
		if kind == "managed-exact-file" {
			result.Text = trimEnd(strings.ReplaceAll(content.CoerceString(), "\r\n", "\n")) + "\n"
		}
	case "json-merge", "json-top-level-merge", "json-default-merge":
		parsed, err := objectText(previous, file)
		if err != nil {
			if !repair.ResetInvalidJSON {
				return result, fmt.Errorf("invalid json: %s", filepath.Base(file))
			}
			parsed = v.NewObject()
		}
		if kind == "json-merge" {
			parsed.Set("aiosNative", content.Clone())
		} else {
			parsed = merge(parsed, content, kind == "json-default-merge")
		}
		raw, err := parsed.Encode("  ", false)
		if err != nil {
			return result, err
		}
		result.Text = string(raw) + "\n"
	default:
		return result, fmt.Errorf("unsupported native operation: %s", kind)
	}
	compare := kind != "managed-file" && kind != "managed-exact-file" || managed
	if compare && strings.ReplaceAll(previous, "\r\n", "\n") == strings.ReplaceAll(result.Text, "\r\n", "\n") {
		return result, nil
	}
	result.Status = "installed"
	if exists {
		result.Status = "updated"
	}
	return result, nil
}

// Selection priority comes from shared.mjs AGENTS_MD_COWRITERS. This function
// receives the declared eligible writers; it never infers ownership from a path.
func SharedInstructionWinner(selected, eligible []string) string {
	set := map[string]bool{}
	for _, client := range selected {
		set[client] = true
	}
	priority := []string{"codex", "opencode", "grok"}
	for _, client := range eligible {
		if client != "codex" && client != "opencode" && client != "grok" {
			priority = append(priority, client)
		}
	}
	for _, client := range priority {
		if set[client] {
			for _, allowed := range eligible {
				if client == allowed {
					return client
				}
			}
		}
	}
	return ""
}
