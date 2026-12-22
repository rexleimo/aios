package sqlite

import (
	"os"
	"strings"
)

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
