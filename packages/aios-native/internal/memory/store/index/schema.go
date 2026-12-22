package index

import "strings"

const schemaSQL = `
CREATE TABLE IF NOT EXISTS meta (key TEXT PRIMARY KEY, value TEXT NOT NULL);
CREATE TABLE IF NOT EXISTS events (
 event_id TEXT PRIMARY KEY,
 seq REAL NOT NULL DEFAULT 0,
 ts TEXT NOT NULL DEFAULT '',
 ts_epoch REAL NOT NULL DEFAULT 0,
 space_key TEXT NOT NULL DEFAULT '',
 scope TEXT NOT NULL DEFAULT '',
 agent TEXT NOT NULL DEFAULT '',
 trust_class TEXT NOT NULL DEFAULT 'model_generated',
 is_superseded INTEGER NOT NULL DEFAULT 0,
 event_json TEXT NOT NULL,
 access_count INTEGER NOT NULL DEFAULT 0,
 last_accessed_at TEXT NOT NULL DEFAULT ''
);
CREATE VIRTUAL TABLE IF NOT EXISTS events_fts USING fts5(
 event_id UNINDEXED, text, refs, grams, tokenize = 'unicode61 remove_diacritics 2'
);
CREATE INDEX IF NOT EXISTS idx_derived_events_space_ts ON events (space_key, ts_epoch DESC);
CREATE INDEX IF NOT EXISTS idx_derived_events_space_valid ON events (space_key, is_superseded);
`

func isCJK(r rune) bool {
	return r >= 0x3400 && r <= 0x4DBF || r >= 0x4E00 && r <= 0x9FFF || r >= 0xF900 && r <= 0xFAFF || r >= 0x3040 && r <= 0x30FF
}

// cjkBigrams emits overlapping two-character tokens for CJK runs so FTS5 can
// index unspaced scripts without a custom tokenizer extension.
func cjkBigrams(input string) string {
	var out []string
	run := []rune{}
	flush := func() {
		if len(run) == 0 {
			return
		}
		if len(run) == 1 {
			out = append(out, string(run[0]))
		} else {
			for i := 0; i+1 < len(run); i++ {
				out = append(out, string(run[i:i+2]))
			}
		}
		run = run[:0]
	}
	for _, r := range input {
		if isCJK(r) {
			run = append(run, r)
			continue
		}
		flush()
	}
	flush()
	return strings.Join(out, " ")
}

// queryStopwords removes question scaffolding from Latin terms so FTS5
// candidate selection ranks content words instead of "the"/"what"/"did".
var queryStopwords = map[string]bool{
	"a": true, "an": true, "and": true, "are": true, "as": true, "at": true, "be": true,
	"been": true, "but": true, "by": true, "can": true, "could": true, "did": true, "do": true,
	"does": true, "for": true, "from": true, "had": true, "has": true, "have": true, "he": true,
	"her": true, "here": true, "him": true, "his": true, "how": true, "i": true, "if": true,
	"in": true, "into": true, "is": true, "it": true, "its": true, "me": true, "might": true,
	"my": true, "of": true, "on": true, "or": true, "our": true, "she": true, "should": true,
	"some": true, "such": true, "than": true, "that": true, "the": true, "their": true,
	"them": true, "then": true, "there": true, "these": true, "they": true, "this": true,
	"those": true, "to": true, "us": true, "was": true, "we": true, "were": true, "what": true,
	"when": true, "where": true, "which": true, "who": true, "whom": true, "why": true,
	"will": true, "with": true, "would": true, "you": true, "your": true,
}

// IsQueryStopword reports whether a lowercase Latin query term is scaffolding.
func IsQueryStopword(term string) bool {
	return queryStopwords[strings.ToLower(term)]
}

// queryTerms mirrors the recall token set: Latin words and CJK bigrams.
func queryTerms(query string) []string {
	lower := strings.ToLower(query)
	seen := map[string]bool{}
	out := []string{}
	add := func(term string) {
		if term != "" && !seen[term] {
			seen[term] = true
			out = append(out, term)
		}
	}
	word := []rune{}
	flush := func() {
		if len(word) == 0 {
			return
		}
		allCJK := true
		for _, r := range word {
			if !isCJK(r) {
				allCJK = false
				break
			}
		}
		if allCJK {
			if len(word) == 1 {
				add(string(word[0]))
			}
			for i := 0; i+1 < len(word); i++ {
				add(string(word[i : i+2]))
			}
		} else if len(word) >= 2 {
			add(string(word))
		}
		word = word[:0]
	}
	for _, r := range lower {
		if r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == '_' || r == '-' || isCJK(r) {
			word = append(word, r)
			continue
		}
		flush()
	}
	flush()
	return out
}

// embeddingSchemaSQL keeps opt-in embedding vectors cached per
// (provider, model, dims) so switching models never reuses wrong vectors.
const embeddingSchemaSQL = `
CREATE TABLE IF NOT EXISTS embeddings (
 cache_key TEXT NOT NULL,
 content_hash TEXT NOT NULL,
 provider TEXT NOT NULL,
 model TEXT NOT NULL,
 dims INTEGER NOT NULL,
 vector TEXT NOT NULL,
 PRIMARY KEY (cache_key, content_hash)
);
`
