package subcmd

import (
	"fmt"
	"math"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/rexleimo/aios/packages/aios-native/internal/memory/recall"
	"github.com/rexleimo/aios/packages/aios-native/internal/memory/store"
	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
)

type recallFlags struct {
	limit             int
	highlightLimit    int
	scope             string
	agent             string
	mode              string
	asOf              string
	includeInvalid    bool
	maxCharsPerMemory *float64
	maxTotalChars     *float64
	json              bool
}

var recallValueFlags = map[string]bool{
	"limit":                true,
	"highlight-limit":      true,
	"scope":                true,
	"agent":                true,
	"mode":                 true,
	"as-of":                true,
	"max-chars-per-memory": true,
	"max-total-chars":      true,
}

func parseRecallFlags(argv []string) ([]string, recallFlags, error) {
	f := recallFlags{limit: DefaultListLimit, highlightLimit: DefaultRecallHighlights, mode: "hybrid"}
	values := map[string]string{}
	positionals := []string{}
	delimiter := -1
	for i := 0; i < len(argv); i++ {
		arg := argv[i]
		if arg == "--" {
			delimiter = i
			break
		}
		if arg == "--include-invalid" {
			f.includeInvalid = true
			continue
		}
		if arg == "--json" {
			f.json = true
			continue
		}
		name, val, hasVal := strings.Cut(strings.TrimPrefix(arg, "--"), "=")
		if strings.HasPrefix(arg, "--") && recallValueFlags[name] {
			if !hasVal {
				if i+1 >= len(argv) {
					return nil, f, Usage("option '--" + name + "' requires a value")
				}
				i++
				val = argv[i]
			}
			values[name] = val
			continue
		}
		positionals = append(positionals, arg)
	}
	if delimiter >= 0 {
		positionals = argv[delimiter+1:]
	}
	if raw := values["limit"]; raw != "" {
		n, err := ParsePositiveInt(raw, "--limit")
		if err != nil {
			return nil, f, err
		}
		f.limit = n
	}
	if raw := values["highlight-limit"]; raw != "" {
		n, err := ParsePositiveInt(raw, "--highlight-limit")
		if err != nil {
			return nil, f, err
		}
		f.highlightLimit = n
	}
	if raw := values["mode"]; raw != "" {
		mode := text16.RootLower(Trim(raw))
		if mode != "fts-only" && mode != "hybrid" {
			return nil, f, Usage("--mode must be one of: fts-only, hybrid")
		}
		f.mode = mode
	}
	var err error
	if f.asOf, err = ParseISOFlag(values["as-of"], "--as-of"); err != nil {
		return nil, f, err
	}
	if raw := Trim(values["max-chars-per-memory"]); raw != "" {
		if n, err := strconv.Atoi(raw); err == nil && n > 0 {
			v := float64(n)
			f.maxCharsPerMemory = &v
		} else {
			return nil, f, Usage("--max-chars-per-memory must be a positive integer")
		}
	}
	if raw := Trim(values["max-total-chars"]); raw != "" {
		if n, err := strconv.Atoi(raw); err == nil && n > 0 {
			v := float64(n)
			f.maxTotalChars = &v
		} else {
			return nil, f, Usage("--max-total-chars must be a positive integer")
		}
	}
	f.scope = values["scope"]
	f.agent = values["agent"]
	return positionals, f, nil
}

type recallHighlight struct {
	Label string  `json:"label"`
	Text  string  `json:"text"`
	Score float64 `json:"score"`
}

type recallRow struct {
	Status     string            `json:"status"`
	SessionID  string            `json:"sessionId"`
	Project    string            `json:"project"`
	UpdatedAt  string            `json:"updatedAt"`
	Goal       string            `json:"goal"`
	Summary    string            `json:"summary"`
	MatchScore float64           `json:"matchScore"`
	Highlights []recallHighlight `json:"highlights"`
}

func scoreMemoMatch(row store.Event, query string) float64 {
	if raw, ok := row["matchScore"].(float64); ok && !math.IsNaN(raw) && !math.IsInf(raw, 0) {
		return raw
	}
	norm := text16.RootLower(Trim(query))
	if norm == "" {
		return 1
	}
	text := text16.RootLower(EventString(row, "text"))
	if text == "" {
		return 0
	}
	if strings.Contains(text, norm) {
		return 1
	}
	tokens := strings.FieldsFunc(norm, Whitespace)
	if len(tokens) == 0 {
		return 1
	}
	hits := 0
	for _, token := range tokens {
		if strings.Contains(text, token) {
			hits++
		}
	}
	return float64(hits) / float64(len(tokens))
}

func memoRecordToRecallRow(row store.Event, workspaceRoot, space, query string, highlightLimit int) recallRow {
	text := strings.Join(strings.FieldsFunc(EventString(row, "text"), Whitespace), " ")
	score := scoreMemoMatch(row, query)
	highlights := []recallHighlight{}
	if text != "" {
		highlights = append(highlights, recallHighlight{Label: "memo", Text: text, Score: score})
	}
	refs := ExtractRowRefs(row)
	remaining := highlightLimit - len(highlights)
	if remaining < 0 {
		remaining = 0
	}
	if len(refs) > remaining {
		refs = refs[:remaining]
	}
	for _, ref := range refs {
		highlights = append(highlights, recallHighlight{Label: "ref", Text: "#" + ref, Score: score})
	}
	if len(highlights) > highlightLimit {
		highlights = highlights[:highlightLimit]
	}
	updatedAt := EventString(row, "ts")
	if updatedAt == "" {
		updatedAt = EventString(row, "timestamp")
	}
	return recallRow{
		Status:     "running",
		SessionID:  SessionPrefix + store.SanitizeSpace(space),
		Project:    filepath.Base(workspaceRoot),
		UpdatedAt:  updatedAt,
		Goal:       `Workspace memory space "` + space + `"`,
		Summary:    text,
		MatchScore: score,
		Highlights: highlights,
	}
}

func renderRecallRow(row recallRow, index int) string {
	lines := []string{
		fmt.Sprintf("%d. [%s] %s score=%.4f%s%s",
			index+1,
			row.Status,
			row.SessionID,
			row.MatchScore,
			optionalField(" project=", row.Project),
			optionalField(" updated=", row.UpdatedAt),
		),
	}
	if row.Goal != "" {
		lines = append(lines, "   goal: "+row.Goal)
	}
	if row.Summary != "" {
		lines = append(lines, "   summary: "+row.Summary)
	}
	if len(row.Highlights) > 0 {
		lines = append(lines, "   highlights:")
		for _, h := range row.Highlights {
			lines = append(lines, fmt.Sprintf("   - [%s] (score=%.4f) %s", h.Label, h.Score, h.Text))
		}
	}
	return strings.Join(lines, "\n")
}

func optionalField(prefix, value string) string {
	if value == "" {
		return ""
	}
	return prefix + value
}

// Recall executes `aios memo recall [query] [options]`.
func Recall(c *Context, argv []string) error {
	positionals, f, err := parseRecallFlags(argv)
	if err != nil {
		return err
	}
	if len(positionals) == 0 || positionals[0] != "recall" {
		return Usage("Usage: memo recall [query] [--limit N] [--highlight-limit N]")
	}
	query := Trim(strings.Join(positionals[1:], " "))
	storage, err := c.Storage()
	if err != nil {
		return err
	}
	records, err := recall.SearchMemoSelected(c.Ctx, c.Store, storage, recall.MemoQuery{
		Options: recall.Options{
			Query:          query,
			Limit:          f.limit,
			Space:          c.Space,
			Scope:          f.scope,
			Agent:          c.ResolveAgent(f.agent),
			AsOf:           f.asOf,
			IncludeInvalid: f.includeInvalid,
		},
		MaxCharsPerMemory: f.maxCharsPerMemory,
		MaxTotalChars:     f.maxTotalChars,
	})
	if err != nil {
		return err
	}
	if len(records) == 0 && c.LegacyRows != nil {
		records, err = c.LegacyRows(query, f.limit)
		if err != nil {
			return err
		}
	}
	rows := make([]recallRow, 0, len(records))
	for _, rec := range records {
		rows = append(rows, memoRecordToRecallRow(rec, c.Store.WorkspaceRoot, c.Space, query, f.highlightLimit))
	}
	if f.json {
		return c.PrintJSON(rows)
	}
	if len(rows) == 0 {
		c.Log("(none)")
		return nil
	}
	for i, row := range rows {
		c.Log(renderRecallRow(row, i))
	}
	return nil
}

// SearchOptions holds already-parsed search flags from the memo CLI parser.
type SearchOptions struct {
	Query          string
	Limit          int
	LegacyLimit    int
	Scope          string
	Agent          string
	AsOf           string
	Level          string
	Semantic       bool
	IncludeInvalid bool
	JSON           bool
}

// Search executes `aios memo search <query> [options]`.
func Search(c *Context, opts SearchOptions) error {
	query := Trim(opts.Query)
	if query == "" {
		return Usage("memo search requires query text")
	}
	level := text16.RootLower(Trim(opts.Level))
	if level == "" {
		level = "full"
	}
	if level != "summary" && level != "full" {
		return Usage("memo search --level must be summary or full")
	}
	storage, err := c.Storage()
	if err != nil {
		return err
	}
	icuDir := c.Store.LookupEnv("AIOS_ICU_LIBRARY_DIR")
	embedder, err := recall.ResolveEmbedder(c.Store.LookupEnv(recall.EmbedderEnv), icuDir)
	if err != nil {
		return err
	}
	if opts.Semantic && embedder == nil {
		embedder = recall.NewHashLexical(256, icuDir)
	}
	rows, err := recall.SearchMemoSelected(c.Ctx, c.Store, storage, recall.MemoQuery{
		Options: recall.Options{
			Query:          query,
			Limit:          opts.Limit,
			Space:          c.Space,
			Scope:          opts.Scope,
			Agent:          c.ResolveAgent(opts.Agent),
			AsOf:           opts.AsOf,
			IncludeInvalid: opts.IncludeInvalid,
		},
		Embedder: embedder,
	})
	if err != nil {
		return err
	}
	if len(rows) == 0 && c.LegacyRows != nil {
		limit := opts.LegacyLimit
		if limit <= 0 {
			limit = opts.Limit
		}
		rows, err = c.LegacyRows(query, limit)
		if err != nil {
			return err
		}
	}
	if opts.JSON {
		return c.PrintJSON(map[string]any{
			"query":   query,
			"level":   level,
			"count":   len(rows),
			"entries": rows,
		})
	}
	if len(rows) == 0 {
		c.Log("(none)")
		return nil
	}
	packChars := 0
	for _, row := range rows {
		line := RenderMemoRow(row, level)
		packChars += store.LengthUTF16(line)
		c.Log(line)
	}
	c.Log(fmt.Sprintf("pack: %d entries, %d chars, level=%s", len(rows), packChars, level))
	return nil
}
