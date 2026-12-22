package index

import (
	"os"
	"strings"
)

var knownFTSColumns = map[string]bool{"text": true, "refs": true, "grams": true}

// configuredStopwords resolves the Memo derived-index stopword set. Unset is
// backward compatible (no candidate filtering); "default" uses the built-in
// English question-scaffolding set; "none"/"off" disables; any other value is
// a comma/space separated custom list supplied via AIOS_FTS5_STOPWORDS.
func configuredStopwords() map[string]bool {
	raw, set := os.LookupEnv("AIOS_FTS5_STOPWORDS")
	if !set {
		return map[string]bool{}
	}
	trimmed := strings.TrimSpace(raw)
	if strings.EqualFold(trimmed, "none") || strings.EqualFold(trimmed, "off") || trimmed == "" {
		return map[string]bool{}
	}
	out := map[string]bool{}
	if strings.EqualFold(trimmed, "default") {
		for word := range queryStopwords {
			out[word] = true
		}
		return out
	}
	for _, word := range strings.FieldsFunc(trimmed, func(r rune) bool { return r == ',' || r == ' ' || r == '\t' || r == '\n' }) {
		if word = strings.ToLower(strings.TrimSpace(word)); word != "" {
			out[word] = true
		}
	}
	return out
}

// buildFTSMatch compiles a safe FTS5 MATCH expression. Double-quoted phrases
// stay exact and bypass stopword filtering; unknown col:term prefixes are
// stripped so they never surface as SQLite syntax errors.
func buildFTSMatch(query string) string {
	stop := configuredStopwords()
	parts := []string{}
	seen := map[string]bool{}
	add := func(column, term string) {
		if term == "" {
			return
		}
		quoted := `"` + strings.ReplaceAll(term, `"`, `""`) + `"`
		if column != "" {
			quoted = column + ":" + quoted
		}
		if !seen[quoted] {
			seen[quoted] = true
			parts = append(parts, quoted)
		}
	}
	runes := []rune(query)
	for i := 0; i < len(runes); {
		if runes[i] == ' ' || runes[i] == '\t' || runes[i] == '\n' || runes[i] == '\r' {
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
			if terms := queryTerms(phrase); len(terms) > 0 {
				add("", strings.Join(terms, " "))
			}
			continue
		}
		start := i
		for i < len(runes) && runes[i] != '"' && runes[i] != ' ' && runes[i] != '\t' && runes[i] != '\n' && runes[i] != '\r' {
			i++
		}
		word := string(runes[start:i])
		column := ""
		if at := strings.Index(word, ":"); at >= 0 {
			prefix := strings.ToLower(word[:at])
			word = word[at+1:]
			if knownFTSColumns[prefix] {
				column = prefix
			}
		}
		for _, term := range queryTerms(word) {
			if stop[term] {
				continue
			}
			add(column, term)
		}
	}
	return strings.Join(parts, " OR ")
}
