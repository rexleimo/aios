package recall

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"unicode"

	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
)

const maxFileBytes = 256 * 1024
const maxContextBytes = 16 * 1024 * 1024

var extensions = strings.Fields(".md .mdx .txt .json .jsonl .js .mjs .cjs .ts .tsx .jsx .py .sh .yml .yaml .toml")
var skipDirectories = strings.Fields(".git .aios .cache .next dist node_modules coverage __pycache__")

// ECMAScript whitespace differs from unicode.IsSpace (notably U+0085/FEFF).
func whitespace(r rune) bool {
	return r == 0xFEFF || r == '\t' || r == '\n' || r == '\v' || r == '\f' || r == '\r' || r == 0x2028 || r == 0x2029 || unicode.Is(unicode.Zs, r)
}

func trim(text string) string { return strings.TrimFunc(text, whitespace) }
func compactWhitespace(text string) string {
	return strings.Join(strings.FieldsFunc(text, whitespace), " ")
}
func utfLength(text string) int { return len(text16.Units(text)) }

// JS whitespace occupies single BMP units. Trim without decoding surrogate
// halves that a preceding slice may have intentionally left unpaired.
func trimUnits(units []uint16, leading bool) []uint16 {
	if leading {
		for len(units) > 0 && whitespace(rune(units[0])) {
			units = units[1:]
		}
	}
	for len(units) > 0 && whitespace(rune(units[len(units)-1])) {
		units = units[:len(units)-1]
	}
	return units
}

func compact(text string) []uint16 {
	units := text16.Units(compactWhitespace(text))
	if len(units) <= 280 {
		return units
	}
	return append(trimUnits(units[:279:279], false), '.', '.', '.')
}

func (x *searcher) excerpt(text, query string) []uint16 {
	text = compactWhitespace(text)
	needle := x.u.Lower(trim(query))
	if needle == "" {
		return compact(text)
	}
	lower := x.u.Lower(text)
	byteIndex := strings.Index(lower, needle)
	if byteIndex < 0 {
		return compact(text)
	}
	start := utfLength(lower[:byteIndex]) - 80
	if start < 0 {
		start = 0
	}
	units := text16.Units(text)
	end := start + 280
	if end > len(units) {
		end = len(units)
	}
	snippet := make([]uint16, 0, 286)
	if start > 0 {
		snippet = append(snippet, '.', '.', '.')
	}
	// Lowercase expansion can put the JS index beyond the original string.
	if start > len(units) {
		start = len(units)
	}
	snippet = append(snippet, trimUnits(units[start:end], true)...)
	if end < len(units) {
		snippet = append(snippet, '.', '.', '.')
	}
	return snippet
}

func lexical(text string, dot bool) []string {
	return strings.FieldsFunc(text, func(r rune) bool {
		return !(text16.IsLetter(r) || text16.IsNumber(r) || r == '_' || r == '-' || (dot && r == '.'))
	})
}

func (x *searcher) sort(rows []Result) {
	sort.SliceStable(rows, func(i, j int) bool {
		a, b := rows[i], rows[j]
		if a.Score != b.Score {
			return a.Score > b.Score
		}
		if c := x.u.Compare(b.TS, a.TS); c != 0 {
			return c < 0
		}
		key := func(r Result) string {
			if r.Path != "" {
				return r.Path
			}
			if r.EventID != "" {
				return r.EventID
			}
			return r.Title
		}
		return x.u.Compare(key(a), key(b)) < 0
	})
}

func (x *searcher) listFiles(root string, output *[]string) error {
	if err := x.ctx.Err(); err != nil {
		return err
	}
	info, err := os.Stat(root)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	if info.Mode().IsRegular() {
		if info.Size() <= maxFileBytes && contains(extensions, strings.ToLower(filepath.Ext(root))) {
			*output = append(*output, root)
		}
		return nil
	}
	if !info.IsDir() {
		return nil
	}
	entries, err := os.ReadDir(root)
	if err != nil {
		return err
	}
	for _, entry := range entries {
		if contains(skipDirectories, entry.Name()) {
			continue
		}
		file := filepath.Join(root, entry.Name())
		rel, err := filepath.Rel(x.s.WorkspaceRoot, file)
		if err != nil || strings.HasPrefix(rel, "..") || filepath.IsAbs(rel) {
			continue
		}
		if entry.IsDir() {
			if err := x.listFiles(file, output); err != nil {
				return err
			}
			continue
		}
		if !entry.Type().IsRegular() {
			continue
		}
		if contains(extensions, strings.ToLower(filepath.Ext(file))) {
			if err := x.listFiles(file, output); err != nil {
				return err
			}
		}
	}
	return nil
}

func (x *searcher) references(query, source string, limit int) ([]Result, error) {
	roots := map[string][]string{
		"plans": {"docs/plans", "docs/superpowers/plans"},
		"docs":  {"README.md", "README-zh.md", "AGENTS.md", "docs", "docs-site", "mcp-server/README.md"},
		"code":  {"scripts", "mcp-server/src", "mcp-server/tests", "packages", "config"},
	}
	files := []string{}
	for _, root := range roots[source] {
		if err := x.listFiles(filepath.Join(x.s.WorkspaceRoot, root), &files); err != nil {
			return nil, err
		}
	}
	seen := map[string]bool{}
	rows := []Result{}
	for _, file := range files {
		if err := x.ctx.Err(); err != nil {
			return nil, err
		}
		if seen[file] {
			continue
		}
		seen[file] = true
		rel, _ := filepath.Rel(x.s.WorkspaceRoot, file)
		rel = filepath.ToSlash(rel)
		if source == "docs" && (strings.HasPrefix(rel, "docs/plans/") || strings.HasPrefix(rel, "docs/superpowers/plans/")) {
			continue
		}
		data, err := os.ReadFile(file)
		if err != nil {
			return nil, err
		}
		text := strings.ToValidUTF8(string(data), "\uFFFD")
		if !x.matches(rel+"\n"+text, query) {
			continue
		}
		rows = append(rows, Result{Source: source, Kind: "file", Path: rel, Title: rel, Score: x.score(rel+"\n"+text, query, source)}.withText(x.excerpt(text, query)))
	}
	x.sort(rows)
	return take(rows, limit), nil
}

// ContextDB indexes tolerate malformed individual lines, unlike canonical memo.
func (x *searcher) readRows(file string, bounded bool, tolerant bool) ([]map[string]any, error) {
	info, err := os.Stat(file)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if bounded && info.Size() > maxContextBytes {
		return nil, nil
	}
	data, err := os.ReadFile(file)
	if err != nil {
		return nil, err
	}
	rows := []map[string]any{}
	for i, line := range strings.Split(string(data), "\n") {
		if err := x.ctx.Err(); err != nil {
			return nil, err
		}
		if trim(line) == "" {
			continue
		}
		var value any
		if err := text16.Unmarshal([]byte(line), &value); err != nil {
			if tolerant {
				continue
			}
			return nil, fmt.Errorf("%s:%d: %w", file, i+1, err)
		}
		if row, ok := value.(map[string]any); ok && row != nil {
			rows = append(rows, row)
		}
	}
	return rows, nil
}

func (x *searcher) contextRoot() string {
	return x.s.ContextRoot(true)
}

func (x *searcher) contextDB(options Options, limit int) ([]Result, error) {
	results := []Result{}
	for _, itemType := range []string{"events", "checkpoints"} {
		rows, err := x.readRows(filepath.Join(x.contextRoot(), "index", itemType+".jsonl"), true, true)
		if err != nil {
			return nil, err
		}
		for _, row := range rows {
			if options.Project != "" && str(row["project"]) != options.Project {
				continue
			}
			if options.SessionID != "" && str(row["sessionId"]) != options.SessionID {
				continue
			}
			if options.ExcludeSessionID != "" && str(row["sessionId"]) == options.ExcludeSessionID {
				continue
			}
			if options.Agent != "" && str(row["agent"]) != options.Agent {
				continue
			}
			refs := list(row["refs"])
			artifacts := list(row["artifacts"])
			parts := []string{}
			for _, key := range []string{"text", "summary", "project", "agent", "sessionId", "kind", "status"} {
				parts = append(parts, str(row[key]))
			}
			parts = append(parts, refs...)
			parts = append(parts, artifacts...)
			if !x.matches(strings.Join(parts, " "), options.Query) {
				continue
			}
			text, kind := str(row["text"]), "event:"+fallback(str(row["role"]), "unknown")+":"+fallback(str(row["kind"]), "message")
			if itemType == "checkpoints" {
				text = str(row["summary"])
				kind = "checkpoint:" + fallback(str(row["status"]), "unknown")
				refs = append(append([]string{}, artifacts...), refs...)
			}
			id := fallback(str(row["eventId"]), fallback(str(row["checkpointId"]), fallback(str(row["sessionId"]), "session")+"#"+fallback(str(row["seq"]), "?")))
			results = append(results, Result{Source: "contextdb", Kind: kind, EventID: id, Title: fallback(str(row["sessionId"]), "session") + " " + kind, Score: x.score(text+" "+strings.Join(refs, " "), options.Query, "contextdb"), TS: str(row["ts"]), Refs: refs, SessionID: str(row["sessionId"]), Project: str(row["project"]), Agent: str(row["agent"])}.withText(x.excerpt(text, options.Query)))
		}
	}
	x.sort(results)
	return take(results, limit), nil
}

func fallback(value, other string) string {
	if value == "" {
		return other
	}
	return value
}
func str(value any) string {
	if value == nil || value == false {
		return ""
	}
	switch v := value.(type) {
	case string:
		return v
	case float64:
		if v == 0 {
			return ""
		}
		return fmt.Sprint(v)
	case map[string]any:
		return "[object Object]"
	case []any:
		return strings.Join(list(v), ",")
	default:
		return fmt.Sprint(v)
	}
}
func list(value any) []string {
	if v, ok := value.([]string); ok {
		return v
	}
	values, ok := value.([]any)
	if !ok {
		return []string{}
	}
	out := make([]string, len(values))
	for i, value := range values {
		out[i] = str(value)
	}
	return out
}
