package files

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/rexleimo/aios/packages/aios-native/internal/contextdb/query/value"
	"github.com/rexleimo/aios/packages/aios-native/internal/memory/icu"
	"github.com/rexleimo/aios/packages/aios-native/internal/memory/store/files/stat"
	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
)

func parseError(file string, issue ParseIssue, jsonl bool) error {
	label, code := "Malformed memo JSON at "+issue.Path, "AIOS_MEMO_STORAGE_JSON_PARSE"
	if jsonl {
		label = fmt.Sprintf("Malformed memo JSONL at %s:%d", file, issue.Line)
		code = "AIOS_MEMO_STORAGE_JSONL_PARSE"
	}
	return &ParseError{Code: code, Message: label + ": " + issue.Message, Path: file, Line: issue.Line, ParseMessage: issue.Message}
}
func (r *Reader) ReadJSONL(ctx context.Context, file string, tolerate bool) (Raw, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	absolute, err := ResolvePath(file)
	if err != nil {
		return Raw{}, err
	}
	signature, err := stat.Read(absolute)
	if err != nil {
		return Raw{}, err
	}
	key := "jsonl:" + absolute
	if hit, ok := r.lookup(key, signature); ok {
		if len(hit.Malformed) > 0 && !tolerate {
			return Raw{}, parseError(file, hit.Malformed[0], true)
		}
		return hit, nil
	}
	raw, err := ReadText(absolute)
	if err != nil {
		return Raw{}, err
	}
	out := Raw{Events: []any{}, Malformed: []ParseIssue{}, Text: raw}
	for i, line := range strings.Split(raw, "\n") {
		if err = ctx.Err(); err != nil {
			return Raw{}, err
		}
		line = strings.TrimSuffix(line, "\r")
		if text16.TrimSpace(line) == "" {
			continue
		}
		item, parseErr := text16.DecodeOrdered([]byte(line))
		if parseErr != nil {
			issue := ParseIssue{Path: file, Line: i + 1, Message: value.JSONError([]byte(line), parseErr)}
			out.Malformed = append(out.Malformed, issue)
			if !tolerate {
				return Raw{}, parseError(file, issue, true)
			}
		} else {
			out.Events = append(out.Events, item)
		}
	}
	return r.put(key, signature, out), nil
}

type splitRoot struct {
	Dir       string
	Files     []string
	Signature []splitFile
}
type splitFile struct {
	Path string
	Stat stat.Signature
}

// Split signatures are sorted independently of traversal. Cached raw rows retain
// traversal order, so locale ties and nested directories keep source semantics.
func (r *Reader) ReadSplit(ctx context.Context, root, requestedSpace, workspace, icuDirectory string, tolerate bool) (Raw, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	roots := []splitRoot{}
	if requestedSpace != "" {
		roots = append(roots, splitRoot{Dir: filepath.Join(root, requestedSpace)})
	} else {
		entries, err := Entries(root, icuDirectory)
		if err != nil {
			return Raw{}, err
		}
		for _, entry := range entries {
			if entry.IsDir() {
				roots = append(roots, splitRoot{Dir: filepath.Join(root, entry.Name())})
			}
		}
	}
	for i := range roots {
		paths, err := Walk(ctx, roots[i].Dir, icuDirectory, func(_ context.Context, file string, _ os.DirEntry) (bool, error) {
			return strings.HasSuffix(file, ".json"), nil
		})
		if err != nil {
			return Raw{}, err
		}
		roots[i].Files = paths
		roots[i].Signature = []splitFile{}
		for _, file := range paths {
			sig, err := stat.Read(file)
			if err != nil {
				return Raw{}, err
			}
			relative, err := filepath.Rel(roots[i].Dir, file)
			if err != nil {
				return Raw{}, err
			}
			roots[i].Signature = append(roots[i].Signature, splitFile{filepath.ToSlash(relative), sig})
		}
		if len(paths) > 1 {
			u, err := icu.NewWithDirectory(icuDirectory)
			if err != nil {
				return Raw{}, err
			}
			sort.SliceStable(roots[i].Signature, func(a, b int) bool { return u.Compare(roots[i].Signature[a].Path, roots[i].Signature[b].Path) < 0 })
			err = u.Err()
			u.Close()
			if err != nil {
				return Raw{}, err
			}
		}
	}
	// Directory names and file signatures define cache identity; traversal paths
	// are excluded, matching the original snapshot projection.
	signature := []any{}
	for _, entry := range roots {
		dir, err := filepath.Rel(workspace, entry.Dir)
		if err != nil {
			return Raw{}, err
		}
		signature = append(signature, struct {
			Dir   string
			Files []splitFile
		}{filepath.ToSlash(dir), entry.Signature})
	}
	absolute, err := ResolvePath(root)
	if err != nil {
		return Raw{}, err
	}
	key := "split:" + absolute + ":" + requestedSpace
	if hit, ok := r.lookup(key, signature); ok {
		if len(hit.Malformed) > 0 && !tolerate {
			return Raw{}, parseError(hit.Malformed[0].Path, hit.Malformed[0], false)
		}
		return hit, nil
	}
	out := Raw{Events: []any{}, Malformed: []ParseIssue{}}
	for _, root := range roots {
		for _, file := range root.Files {
			if err = ctx.Err(); err != nil {
				return Raw{}, err
			}
			raw, err := ReadText(file)
			if err != nil {
				return Raw{}, err
			}
			item, parseErr := text16.DecodeOrdered([]byte(raw))
			if parseErr != nil {
				issue := ParseIssue{Path: file, Message: value.JSONError([]byte(raw), parseErr)}
				out.Malformed = append(out.Malformed, issue)
				if !tolerate {
					return Raw{}, parseError(file, issue, false)
				}
			} else {
				out.Events = append(out.Events, item)
			}
		}
	}
	return r.put(key, signature, out), nil
}
