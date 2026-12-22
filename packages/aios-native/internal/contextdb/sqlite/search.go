package sqlite

import (
	"context"
	"math"
	"os"
	"strings"
	"unicode"
	"unicode/utf16"

	"github.com/rexleimo/aios/packages/aios-native/internal/contextdb"
)

func tokenize(query string) []string {
	query = strings.ToLower(query)
	out := []string{}
	seen := map[string]bool{}
	add := func(s string) {
		if !seen[s] {
			seen[s] = true
			out = append(out, s)
		}
	}
	for _, chunk := range strings.FieldsFunc(query, func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsNumber(r) }) {
		hasCJK := false
		length := 0
		chars := []rune{}
		for _, r := range chunk {
			length += utf16.RuneLen(r)
			if unicode.In(r, unicode.Han, unicode.Hiragana, unicode.Katakana, unicode.Hangul) {
				hasCJK = true
				chars = append(chars, r)
			}
		}
		if hasCJK {
			if len(chars) == 1 {
				add(string(chars[0]))
				continue
			}
			for i := 0; i < len(chars)-1; i++ {
				add(string(chars[i : i+2]))
			}
			if length <= 8 {
				add(chunk)
			}
		} else if length >= 2 {
			add(chunk)
		}
	}
	return out
}

func selectColumns(columns, alias string) string {
	fields := strings.Fields(columns)
	for i := range fields {
		fields[i] = alias + fields[i]
	}
	return strings.Join(fields, ", ")
}

type filters struct {
	clauses []string
	args    []any
}

func (f *filters) equal(column, value string) {
	if value != "" {
		f.clauses = append(f.clauses, column+" = ?")
		f.args = append(f.args, value)
	}
}

func (f *filters) in(column string, values []string) {
	if len(values) == 0 {
		return
	}
	f.clauses = append(f.clauses, column+" IN ("+strings.TrimSuffix(strings.Repeat("?, ", len(values)), ", ")+")")
	for _, value := range values {
		f.args = append(f.args, value)
	}
}

func (f filters) where() string {
	if len(f.clauses) == 0 {
		return ""
	}
	return " WHERE " + strings.Join(f.clauses, " AND ")
}

type searchTable struct {
	table, alias, id, columns, weights string
	like                               []string
	mapRow                             func(contextdb.Record) contextdb.Record
}

var eventSearch = searchTable{"events", "e.", "event_id", eventColumns, "4.0, 2.0, 1.0", []string{"e.text", "e.kind", "e.refs_flat"}, eventRecord}
var checkpointSearch = searchTable{"checkpoints", "c.", "checkpoint_id", checkpointColumns, "2.5, 4.5, 1.5, 1.0, 1.0", []string{"c.summary", "c.status", "c.next_actions_json", "c.artifacts_json", "COALESCE(c.failure_category, '')"}, checkpointRecord}

func (d *DB) SearchEvents(ctx context.Context, options contextdb.SearchOptions) ([]contextdb.Record, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if err := d.ensure(ctx); err != nil {
		return nil, err
	}
	f := filters{}
	f.equal("e.project", options.Project)
	f.equal("e.session_id", options.SessionID)
	f.equal("e.role", options.Role)
	f.in("e.kind", options.Kinds)
	refs := []string{}
	for _, ref := range options.Refs {
		if ref = trim(ref); ref != "" {
			refs = append(refs, ref)
		}
	}
	if len(refs) > 0 {
		rf := filters{}
		rf.in("er.ref", refs)
		f.clauses = append(f.clauses, "EXISTS (SELECT 1 FROM event_refs AS er WHERE er.event_id = e.event_id AND "+rf.clauses[0]+")")
		f.args = append(f.args, rf.args...)
	}
	return d.search(ctx, eventSearch, f, options)
}

func (d *DB) SearchCheckpoints(ctx context.Context, options contextdb.SearchOptions) ([]contextdb.Record, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if err := d.ensure(ctx); err != nil {
		return nil, err
	}
	f := filters{}
	f.equal("c.project", options.Project)
	f.equal("c.session_id", options.SessionID)
	f.in("c.status", options.Statuses)
	return d.search(ctx, checkpointSearch, f, options)
}

func (d *DB) search(ctx context.Context, table searchTable, f filters, options contextdb.SearchOptions) ([]contextdb.Record, error) {
	limit := float64(20)
	if !math.IsNaN(options.Limit) && !math.IsInf(options.Limit, 0) {
		limit = math.Max(1, math.Floor(options.Limit))
	}
	// Bind exactly like Node: ordinary integral numbers as SQLite INTEGER, but
	// enormous finite limits as REAL (SQLite then reports datatype mismatch).
	var boundLimit any = limit
	if limit < 9223372036854775808.0 {
		boundLimit = int64(limit)
	}
	compiled := buildFTSQuery(table.table, options.Query, nil)
	tokens := compiled.tokens
	if strings.TrimSpace(options.Query) != "" && len(tokens) == 0 && compiled.hadTerms {
		return []contextdb.Record{}, nil
	}
	base := "SELECT " + selectColumns(table.columns, table.alias) + " FROM " + table.table + " AS " + strings.TrimSuffix(table.alias, ".")
	order := " ORDER BY " + table.alias + "ts_epoch DESC LIMIT ?;"
	args := append(append([]any{}, f.args...), boundLimit)
	var rows []contextdb.Record
	var err error
	if len(tokens) > 0 {
		fts := table.table + "_fts"
		ftsFilter := ""
		if len(f.clauses) > 0 {
			ftsFilter = " AND " + strings.Join(f.clauses, " AND ")
		}
		match := compiled.match
		if match == "" {
			match = strings.Join(tokens, " OR ")
		}
		ftsArgs := append([]any{match}, args...)
		rows, _ = d.query(ctx, "SELECT "+selectColumns(table.columns, table.alias)+" FROM "+fts+
			" INNER JOIN "+table.table+" AS "+strings.TrimSuffix(table.alias, ".")+" ON "+table.alias+table.id+" = "+fts+"."+table.id+
			" WHERE "+fts+" MATCH ?"+ftsFilter+" ORDER BY bm25("+fts+", "+table.weights+"), "+table.alias+"ts_epoch DESC LIMIT ?;", ftsArgs...)
		if len(rows) == 0 {
			clauses := []string{}
			for range tokens {
				parts := []string{}
				for _, column := range table.like {
					parts = append(parts, "LOWER("+column+") LIKE ?")
				}
				clauses = append(clauses, "("+strings.Join(parts, " OR ")+")")
			}
			f.clauses = append(f.clauses, "("+strings.Join(clauses, " OR ")+")")
			for _, token := range tokens {
				for range table.like {
					f.args = append(f.args, "%"+token+"%")
				}
			}
			rows, err = d.query(ctx, base+f.where()+order, append(f.args, boundLimit)...)
		}
	} else {
		rows, err = d.query(ctx, base+f.where()+order, args...)
	}
	if err != nil {
		return nil, err
	}
	out := []contextdb.Record{}
	for _, row := range rows {
		out = append(out, table.mapRow(row))
	}
	return out, nil
}

// DefaultFTS5Stopwords is the lightweight built-in English/CJK stopword set.
// Quoted exact phrases bypass stopword filtering.
var DefaultFTS5Stopwords = []string{
	"a", "an", "and", "are", "as", "at", "be", "but", "by", "for", "from",
	"if", "in", "into", "is", "it", "its", "of", "on", "or", "such", "that",
	"the", "their", "then", "there", "these", "they", "this", "to", "was",
	"will", "with",
	"的", "了", "和", "是", "在", "我", "有", "就", "不", "人", "都", "一",
	"一个", "上", "也", "很", "到", "说", "要", "去", "你", "会", "着", "没有",
	"看", "好", "自己", "这", "那", "与", "及", "或", "而", "被", "把",
}

func stopwordSet(options []string) map[string]bool {
	words := options
	if len(words) == 0 {
		raw, set := os.LookupEnv("AIOS_FTS5_STOPWORDS")
		if set {
			trimmed := strings.TrimSpace(raw)
			if strings.EqualFold(trimmed, "none") || strings.EqualFold(trimmed, "off") {
				return map[string]bool{}
			}
			if trimmed == "" {
				words = DefaultFTS5Stopwords
			} else {
				words = strings.FieldsFunc(trimmed, func(r rune) bool { return r == ',' || r == ' ' || r == '\t' || r == '\n' })
			}
		} else {
			words = DefaultFTS5Stopwords
		}
	}
	out := map[string]bool{}
	for _, word := range words {
		word = strings.ToLower(strings.TrimSpace(word))
		if word != "" {
			out[word] = true
		}
	}
	return out
}

func knownFTSColumns(table string) map[string]bool {
	if table == "checkpoints" {
		return map[string]bool{"checkpoint_id": true, "status": true, "summary": true, "next_actions": true, "artifacts": true, "failure_category": true}
	}
	return map[string]bool{"event_id": true, "kind": true, "text": true, "refs": true}
}

type ftsQuery struct {
	match    string
	tokens   []string
	fields   map[string]bool
	hadTerms bool
}

// buildFTSQuery compiles a user query into a safe FTS5 MATCH expression.
// Quoted phrases stay exact and bypass stopword removal; unknown column
// prefixes (col:term) are stripped instead of surfacing SQLite syntax errors.
func buildFTSQuery(table, query string, stopwords []string) ftsQuery {
	stop := stopwordSet(stopwords)
	known := knownFTSColumns(table)
	parts := []string{}
	fallback := []string{}
	hadTerms := false
	seen := map[string]bool{}
	addFallback := func(token string) {
		token = strings.ToLower(token)
		if token != "" && !seen[token] {
			seen[token] = true
			fallback = append(fallback, token)
		}
	}
	runes := []rune(query)
	for i := 0; i < len(runes); {
		if isSpaceRune(runes[i]) {
			i++
			continue
		}
		if runes[i] == '"' {
			j := i + 1
			for j < len(runes) && runes[j] != '"' {
				j++
			}
			phrase := strings.TrimSpace(string(runes[i+1 : j]))
			i = j + 1
			if phrase == "" {
				continue
			}
			phraseTokens := tokenize(phrase)
			if len(phraseTokens) == 0 {
				continue
			}
			hadTerms = true
			quoted := `"` + strings.Join(phraseTokens, " ") + `"`
			if !seen[quoted] {
				seen[quoted] = true
				parts = append(parts, quoted)
			}
			addFallback(strings.ToLower(phrase))
			continue
		}
		start := i
		for i < len(runes) && runes[i] != '"' && !isSpaceRune(runes[i]) {
			i++
		}
		word := strings.TrimSpace(string(runes[start:i]))
		if word == "" {
			continue
		}
		column := ""
		if at := strings.Index(word, ":"); at >= 0 {
			prefix := strings.ToLower(word[:at])
			rest := word[at+1:]
			if known[prefix] {
				column = prefix
				word = rest
			} else {
				word = rest
			}
		}
		tokens := tokenize(word)
		if len(tokens) > 0 {
			hadTerms = true
		}
		for _, token := range tokens {
			lower := strings.ToLower(token)
			if stop[lower] {
				continue
			}
			term := lower + "*"
			if column != "" {
				term = column + ":" + term
			}
			if !seen[term] {
				seen[term] = true
				parts = append(parts, term)
			}
			addFallback(lower)
		}
	}
	return ftsQuery{match: strings.Join(parts, " OR "), tokens: fallback, fields: known, hadTerms: hadTerms}
}

func isSpaceRune(r rune) bool { return r == ' ' || r == '\t' || r == '\n' || r == '\r' }
