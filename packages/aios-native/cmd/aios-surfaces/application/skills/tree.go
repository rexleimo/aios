package skills

import (
	"bytes"
	"context"
	"fmt"
	"path"
	"path/filepath"
	"strings"

	v "github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/application/configuration/values"
	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
)

const MetadataFile = ".aios-skill-sync.json"

type DirectoryEntry struct {
	Name      string
	Directory bool
}
type TreeEntry struct {
	Directory bool
	Raw       []byte
	Mode      uint32
	Link      string
}
type Tree map[string]TreeEntry
type Files interface {
	Exists(string) bool
	Read(context.Context, string) ([]byte, error)
	List(context.Context, string) ([]DirectoryEntry, error)
	ReadTree(context.Context, string) (Tree, error)
	ReplaceTree(context.Context, string, Tree) error
	Write(context.Context, string, []byte) error
	RemoveTree(context.Context, string) error
	Acquire(context.Context, string) (func() error, error)
}
type Service struct {
	Files Files
	IO    interface{ Write([]byte) (int, error) }
}

func (s *Service) log(format string, args ...any) {
	if s.IO != nil {
		_, _ = fmt.Fprintf(s.IO, format+"\n", args...)
	}
}
func metadata(entry Skill, surface, target string) *v.Value {
	return v.NewObject(v.Field("schemaVersion", v.NewNumber(1)), v.Field("managedBy", v.NewString("aios")), v.Field("kind", v.NewString("generated-skill")), v.Field("relativeSkillPath", v.NewString(text16.TrimSpace(entry.RelativeSkillPath))), v.Field("targetSurface", v.NewString(text16.TrimSpace(surface))), v.Field("targetRelativePath", v.NewString(text16.TrimSpace(target))), v.Field("source", v.NewString(path.Join("skill-sources", filepath.ToSlash(entry.RelativeSkillPath)))))
}
func (s *Service) materialize(ctx context.Context, root string, entry Skill, surface, target string) (Tree, error) {
	source := filepath.Join(root, "skill-sources", entry.RelativeSkillPath)
	if !s.Files.Exists(source) {
		return nil, fmt.Errorf("Canonical skill source not found: %s", source)
	}
	tree, err := s.Files.ReadTree(ctx, source)
	if err != nil {
		return nil, err
	}
	result := Tree{}
	for key, item := range tree {
		if key != "clients" && !strings.HasPrefix(key, "clients/") {
			result[key] = item
		}
	}
	overlay := filepath.Join(source, "clients", surface)
	if s.Files.Exists(overlay) {
		tree, err = s.Files.ReadTree(ctx, overlay)
		if err != nil {
			return nil, err
		}
		for key, item := range tree {
			result[key] = item
		}
	}
	if item, ok := result["SKILL.md"]; ok {
		item.Raw = []byte(StripFrontmatter(text16.DecodeUTF8(item.Raw)))
		result["SKILL.md"] = item
	}
	raw, err := metadata(entry, surface, target).Encode("  ", false)
	if err != nil {
		return nil, err
	}
	result[MetadataFile] = TreeEntry{Raw: raw, Mode: 0644}
	return result, nil
}
func snapshotEqual(left, right Tree, ignoreMeta bool) bool {
	count := func(tree Tree) int {
		total := 0
		for key := range tree {
			if !ignoreMeta || path.Base(key) != MetadataFile {
				total++
			}
		}
		return total
	}
	if count(left) != count(right) {
		return false
	}
	for key, item := range left {
		if ignoreMeta && path.Base(key) == MetadataFile {
			continue
		}
		other, exists := right[key]
		if !exists || item.Directory != other.Directory || !item.Directory && !bytes.Equal(bytes.ReplaceAll(item.Raw, []byte("\r\n"), []byte("\n")), bytes.ReplaceAll(other.Raw, []byte("\r\n"), []byte("\n"))) {
			return false
		}
	}
	return true
}
func readMetadata(tree Tree) (*v.Value, error) {
	item, ok := tree[MetadataFile]
	if !ok {
		return nil, nil
	}
	return v.Parse(item.Raw)
}
func identity(meta *v.Value) bool {
	return meta.Get("managedBy").CoerceString() == "aios" && meta.Get("kind").CoerceString() == "generated-skill"
}
func matches(meta, expected *v.Value, legacy bool) bool {
	if !identity(meta) {
		return false
	}
	for _, key := range []string{"relativeSkillPath", "targetRelativePath"} {
		if expected.Get(key).Truthy() && meta.Get(key).CoerceString() != expected.Get(key).CoerceString() {
			return false
		}
	}
	if legacy {
		return meta.Get("source").CoerceString() == expected.Get("source").CoerceString() && meta.Get("targetSurface").Truthy() && meta.Get("targetSurface").CoerceString() != expected.Get("targetSurface").CoerceString()
	}
	return !expected.Get("targetSurface").Truthy() || meta.Get("targetSurface").CoerceString() == expected.Get("targetSurface").CoerceString()
}
func validSource(meta *v.Value) bool {
	relative := strings.ReplaceAll(normalized(meta.Get("relativeSkillPath")), "\\", "/")
	return relative != "" && relative != "." && relative != ".." && !strings.HasPrefix(relative, "../") && !path.IsAbs(relative) && path.Clean(relative) == relative && meta.Get("source").CoerceString() == path.Join("skill-sources", relative)
}
