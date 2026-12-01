package skills

import (
	"bytes"
	"fmt"
	"path"
	"path/filepath"
	"sort"
	"strings"

	"golang.org/x/text/collate"
	"golang.org/x/text/language"
)

func orderedPaths(tree Tree) []string {
	keys := []string{}
	for key := range tree {
		keys = append(keys, key)
	}
	compare := collate.New(language.Und)
	sort.SliceStable(keys, func(i, j int) bool { return compare.CompareString(keys[i], keys[j]) < 0 })
	return keys
}
func describeDiff(current, expected Tree) string {
	missing, content, extra := []string{}, []string{}, []string{}
	for _, key := range orderedPaths(expected) {
		if path.Base(key) == MetadataFile {
			continue
		}
		item := expected[key]
		other, exists := current[key]
		if !exists {
			missing = append(missing, filepath.FromSlash(key))
		} else if item.Directory != other.Directory || !item.Directory && !bytes.Equal(bytes.ReplaceAll(item.Raw, []byte("\r\n"), []byte("\n")), bytes.ReplaceAll(other.Raw, []byte("\r\n"), []byte("\n"))) {
			content = append(content, filepath.FromSlash(key))
		}
	}
	for _, key := range orderedPaths(current) {
		if path.Base(key) == MetadataFile {
			continue
		}
		if _, exists := expected[key]; !exists {
			extra = append(extra, filepath.FromSlash(key))
		}
	}
	names := func(keys []string) string {
		shown := strings.Join(keys[:min(4, len(keys))], ", ")
		if len(keys) > 4 {
			shown += fmt.Sprintf(" +%d more", len(keys)-4)
		}
		return shown
	}
	parts := []string{}
	if len(missing) > 0 {
		parts = append(parts, "missing: "+names(missing))
	}
	if len(extra) > 0 {
		parts = append(parts, "extra in target: "+names(extra))
	}
	if len(content) > 0 {
		parts = append(parts, "content: "+names(content))
	}
	if len(parts) == 0 {
		return ""
	}
	return " (" + strings.Join(parts, "; ") + ")"
}
