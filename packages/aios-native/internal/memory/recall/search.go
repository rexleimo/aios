package recall

import (
	"context"
	"fmt"
	"math"
	"strings"
	"unicode/utf16"

	"github.com/rexleimo/aios/packages/aios-native/internal/memory/icu"
	"github.com/rexleimo/aios/packages/aios-native/internal/memory/store"
	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
)

type Options struct {
	Query                                                           string
	Limit                                                           int
	Sources                                                         []string
	Scope, Agent, Space, Project, SessionID, ExcludeSessionID, AsOf string
	IncludeInvalid, IncludeCandidates, IncludeArchived              bool
	SourceValues                                                    bool
}

type Result struct {
	Source string `json:"source"`
	Kind   string `json:"kind"`
	Path   string `json:"path,omitempty"`
	Title  string `json:"title"`
	Text   string `json:"text"`
	// TextUTF16 retains exact snippet units, including unpaired slice boundaries.
	// Text remains a compatible decoded view for Go callers.
	TextUTF16 []uint16 `json:"-"`
	EventID   string   `json:"eventId,omitempty"`
	TS        string   `json:"ts,omitempty"`
	Score     float64  `json:"score"`
	Refs      []string `json:"refs,omitempty"`
	Scope     string   `json:"scope,omitempty"`
	Agent     string   `json:"agent,omitempty"`
	SessionID string   `json:"sessionId,omitempty"`
	Project   string   `json:"project,omitempty"`
}

func (r Result) withText(units []uint16) Result {
	r.TextUTF16 = units
	r.Text = string(utf16.Decode(units))
	return r
}

// MarshalJSON retains JS's source-specific empty fields as well as its keys.
func (r Result) MarshalJSON() ([]byte, error) {
	row := map[string]any{"source": r.Source, "kind": r.Kind, "title": r.Title, "text": r.Text, "score": r.Score}
	if r.TextUTF16 != nil {
		row["text"] = text16.String(text16.FromUnits(r.TextUTF16))
	}
	if r.Kind == "file" {
		row["path"] = r.Path
	}
	if r.Source == "memory" {
		row["scope"] = r.Scope
		row["agent"] = r.Agent
	}
	if r.Kind == "memo" || r.Source == "contextdb" {
		row["eventId"] = r.EventID
		row["ts"] = r.TS
		refs := r.Refs
		if refs == nil {
			refs = []string{}
		}
		row["refs"] = refs
	}
	if r.Source == "contextdb" {
		row["sessionId"] = r.SessionID
		row["project"] = r.Project
		row["agent"] = r.Agent
	}
	return text16.Marshal(row)
}

var defaultSources = []string{"memory", "contextdb", "docs", "plans", "code"}
var sourceWeights = map[string]float64{"memory": 5, "contextdb": 4, "plans": 4, "docs": 3, "code": 2}

type searcher struct {
	ctx context.Context
	s   *store.Store
	u   *icu.Engine
	err error
}

func newUnicode() (*icu.Engine, error) { return icu.New() }

func sources(raw []string) ([]string, error) {
	out := []string{}
	seen := map[string]bool{}
	var add func(string) error
	add = func(value string) error {
		value = strings.ToLower(trim(value))
		if value == "" {
			return nil
		}
		if value == "all" {
			for _, source := range defaultSources {
				if err := add(source); err != nil {
					return err
				}
			}
			return nil
		}
		if value == "memo" {
			value = "memory"
		}
		if _, ok := sourceWeights[value]; !ok {
			return fmt.Errorf("--source must contain only: %s", strings.Join(defaultSources, ", "))
		}
		if !seen[value] {
			seen[value] = true
			out = append(out, value)
		}
		return nil
	}
	for _, value := range raw {
		if err := add(value); err != nil {
			return nil, err
		}
	}
	if len(out) == 0 {
		out = append(out, defaultSources...)
	}
	return out, nil
}

// Search ports searchAiosProject without invoking a production JS process.
func Search(ctx context.Context, s *store.Store, options Options) ([]Result, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	options.Query = trim(options.Query)
	if options.Query == "" {
		return nil, fmt.Errorf("search requires query text")
	}
	selected, err := sources(options.Sources)
	if err != nil {
		return nil, err
	}
	if options.Limit <= 0 {
		options.Limit = 20
	}
	if options.Limit > 100 {
		options.Limit = 100
	}
	if options.Space == "" {
		options.Space = "default"
	}
	u, err := icu.NewWithDirectory(s.LookupEnv("AIOS_ICU_LIBRARY_DIR"))
	if err != nil {
		return nil, err
	}
	defer u.Close()
	x := &searcher{ctx: ctx, s: s, u: u}
	perSource := options.Limit
	if perSource < 10 {
		perSource = 10
	}
	results := []Result{}
	// Execution order is observable for stable ties, independent of input order.
	for _, source := range []string{"memory", "contextdb", "plans", "docs", "code"} {
		if !contains(selected, source) {
			continue
		}
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		var rows []Result
		switch source {
		case "memory":
			rows, err = x.memory(options, perSource)
		case "contextdb":
			rows, err = x.contextDB(options, perSource)
		default:
			rows, err = x.references(options.Query, source, perSource)
		}
		if err != nil {
			return nil, err
		}
		results = append(results, rows...)
	}
	x.sort(results)
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if err := u.Err(); err != nil {
		return nil, err
	}
	if x.err != nil {
		return nil, x.err
	}
	return take(results, options.Limit), nil
}

func contains(values []string, value string) bool {
	for _, item := range values {
		if item == value {
			return true
		}
	}
	return false
}

func take(rows []Result, limit int) []Result {
	if len(rows) > limit {
		return rows[:limit]
	}
	return rows
}

func (x *searcher) score(text, query, source string) float64 {
	text, needle := x.u.Lower(text), x.u.Lower(trim(query))
	words := lexical(x.u.Lower(query), false)
	score := sourceWeights[source]
	if needle != "" && strings.Contains(text, needle) {
		score += 10
	}
	if len(words) > 0 {
		hits := 0
		for _, word := range words {
			if strings.Contains(text, word) {
				hits++
			}
		}
		score += float64(hits) / float64(len(words)) * 8
	}
	return math.Round(score*10000) / 10000
}

func (x *searcher) matches(text, query string) bool {
	text, needle := x.u.Lower(text), x.u.Lower(trim(query))
	if needle == "" || strings.Contains(text, needle) {
		return true
	}
	words := lexical(x.u.Lower(query), false)
	if len(words) == 0 {
		return false
	}
	for _, word := range words {
		if !strings.Contains(text, word) {
			return false
		}
	}
	return true
}
