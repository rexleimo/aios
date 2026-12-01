package schema

import (
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
)

const pathSpace = `\x{0009}-\x{000d}\x{0020}\x{00a0}\x{1680}\x{2000}-\x{200a}\x{2028}\x{2029}\x{202f}\x{205f}\x{3000}\x{feff}`

var pathBefore = `(?:^|[` + pathSpace + "`\"'(<\\[]" + `)`
var pathPattern = regexp.MustCompile(pathBefore + `(~?/[^` + pathSpace + "`\"'<>\\])" + `]+|\.{1,2}/[^` + pathSpace + "`\"'<>\\])" + `]+|(?:[A-Za-z0-9_.-]+/)+[^` + pathSpace + "`\"'<>\\])" + `]+)`)
var barePattern = regexp.MustCompile(pathBefore + `([A-Za-z0-9_.-]+\.[A-Za-z][A-Za-z0-9]{0,8})`)
var trailingPathPunctuation = regexp.MustCompile(`[),;]+$`)
var sourceLineLocation = regexp.MustCompile(`:\d+(?::\d+)?$`)

func pathRoot(value string) string {
	value = text16.TrimSpace(value)
	if value == "" {
		return ""
	}
	absolute, err := filepath.Abs(value)
	if err != nil {
		return strings.ReplaceAll(value, `\`, "/")
	}
	return filepath.ToSlash(absolute)
}
func touchedCandidate(candidate, workspace, cwd string) string {
	value := strings.ReplaceAll(text16.TrimSpace(candidate), `\`, "/")
	if value == "" || strings.Contains(value, "://") {
		return ""
	}
	value = strings.TrimPrefix(value, "file://")
	value = strings.TrimSuffix(trailingPathPunctuation.ReplaceAllString(value, ""), ".")
	value = sourceLineLocation.ReplaceAllString(value, "")
	for _, root := range []string{workspace, cwd} {
		if root == "" {
			continue
		}
		if value == root {
			return ""
		}
		if strings.HasPrefix(value, root+"/") {
			value = value[len(root)+1:]
			break
		}
	}
	value = strings.TrimPrefix(value, "./")
	if strings.HasPrefix(value, "a/") || strings.HasPrefix(value, "b/") {
		value = value[2:]
	}
	if strings.HasPrefix(value, "/") {
		for _, anchor := range []string{"mcp-server/", "scripts/", "docs/", "memory/", "config/", "tasks/"} {
			if at := strings.Index(value, "/"+anchor); at >= 0 {
				value = value[at+1:]
				break
			}
		}
	}
	if strings.HasPrefix(value, ".aios/context-db/sessions/") || strings.HasPrefix(value, "memory/context-db/sessions/") {
		return ""
	}
	return value
}

// TouchedFiles is a text projection. It grants no path, evidence, or write authority.
func TouchedFiles(workspace, cwd string, values ...string) []string {
	workspace = pathRoot(workspace)
	if cwd == "" {
		cwd, _ = os.Getwd()
	}
	cwd = pathRoot(cwd)
	out, seen := []string{}, map[string]bool{}
	for _, text := range values {
		type match struct {
			index int
			value string
		}
		matches := []match{}
		for index, pattern := range []*regexp.Regexp{pathPattern, barePattern} {
			for _, found := range pattern.FindAllStringSubmatchIndex(text, -1) {
				end, valid := found[3], found[3] == len(text)
				if !valid {
					next := []rune(text[end:])[0]
					valid = text16.IsSpace(next) || strings.ContainsRune("`\"')>],", next) || index == 1 && strings.ContainsRune(".:", next)
				}
				if valid {
					matches = append(matches, match{found[0], text[found[2]:end]})
				}
			}
		}
		sort.SliceStable(matches, func(i, j int) bool { return matches[i].index < matches[j].index })
		for _, found := range matches {
			value := touchedCandidate(found.value, workspace, cwd)
			if value == "" || seen[value] {
				continue
			}
			seen[value] = true
			out = append(out, value)
			if len(out) == 24 {
				return out
			}
		}
	}
	return out
}
