package recall

import (
	"math"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf16"

	"github.com/rexleimo/aios/packages/aios-native/internal/memory/application/dream"
	"github.com/rexleimo/aios/packages/aios-native/internal/memory/icu"
	"github.com/rexleimo/aios/packages/aios-native/internal/memory/store"
	"github.com/rexleimo/aios/packages/aios-native/internal/memory/store/dates"
	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
)

var decimalPrefix = regexp.MustCompile(`^[+-]?[0-9]+`)

const DefaultSupersedeThreshold = 0.82
const DefaultHintThreshold = 0.7

type Revision struct {
	EventID any `json:"eventId"`
	TS      any `json:"ts"`
	Text    any `json:"text"`
}
type SupersedeTarget struct {
	EventID    any     `json:"eventId"`
	TS         any     `json:"ts"`
	Text       any     `json:"text"`
	Similarity float64 `json:"similarity"`
}
type Proposal struct {
	Space      string            `json:"space"`
	Keep       Revision          `json:"keep"`
	Supersedes []SupersedeTarget `json:"supersedes"`
}
type ProposalOptions struct {
	Threshold    *float64
	ICUDirectory string
}

// Similarity uses the dream source's script-aware UTF-16 bigrams. This is one
// owner shared by proposal preview and authored-add observation hints.
func SimilarityTokens(text string) map[string]bool {
	out := map[string]bool{}
	for _, word := range strings.FieldsFunc(text16.RootLower(text), text16.IsSpace) {
		hasUnspaced := false
		for _, r := range word {
			if text16.IsUnspacedScript(r) {
				hasUnspaced = true
				break
			}
		}
		if !hasUnspaced {
			out[word] = true
			continue
		}
		var run strings.Builder
		unspaced := false
		flush := func() {
			if run.Len() == 0 {
				return
			}
			v := run.String()
			if unspaced && store.LengthUTF16(v) >= 2 {
				units := text16.Units(v)
				for i := 0; i+1 < len(units); i++ {
					out[text16.FromUnits(units[i:i+2])] = true
				}
			} else {
				out[v] = true
			}
			run.Reset()
		}
		units := text16.Units(word)
		for i := 0; i < len(units); {
			r, width := rune(units[i]), 1
			if r >= 0xd800 && r <= 0xdbff && i+1 < len(units) && units[i+1] >= 0xdc00 && units[i+1] <= 0xdfff {
				r, width = utf16.DecodeRune(r, rune(units[i+1])), 2
			}
			char := text16.FromUnits(units[i : i+width])
			i += width
			if text16.IsUnspacedScript(r) {
				if !unspaced {
					flush()
				}
				unspaced = true
				run.WriteString(char)
			} else if text16.IsPunctuationOrSymbol(r) {
				flush()
				unspaced = false
			} else {
				if unspaced {
					flush()
				}
				unspaced = false
				run.WriteString(char)
			}
		}
		flush()
	}
	return out
}
func TextSimilarity(a, b string) float64 {
	x, y := SimilarityTokens(a), SimilarityTokens(b)
	if len(x) == 0 && len(y) == 0 {
		return 1
	}
	hits := 0
	for token := range x {
		if y[token] {
			hits++
		}
	}
	union := len(x) + len(y) - hits
	if union == 0 {
		return 0
	}
	return float64(hits) / float64(union)
}
func ProposeSupersedes(events []store.Event, options ProposalOptions) ([]Proposal, error) {
	threshold := DefaultSupersedeThreshold
	if options.Threshold != nil {
		threshold = *options.Threshold
	}
	groups := map[string][]store.Event{}
	order := []string{}
	for _, event := range store.FilterTemporal(events, "", false) {
		if trim(str(event["text"])) == "" {
			continue
		}
		key := fallback(str(event["spaceKey"]), fallback(str(event["space"]), "default"))
		if _, ok := groups[key]; !ok {
			order = append(order, key)
		}
		groups[key] = append(groups[key], event)
	}
	out := []Proposal{}
	u, err := icu.NewWithDirectory(options.ICUDirectory)
	if err != nil {
		return nil, err
	}
	defer u.Close()
	for _, key := range order {
		rows := groups[key]
		sort.SliceStable(rows, func(i, j int) bool { return u.Compare(str(rows[i]["ts"]), str(rows[j]["ts"])) < 0 })
		claimed := map[string]bool{}
		for i := len(rows) - 1; i >= 0; i-- {
			candidate := rows[i]
			id := str(candidate["eventId"])
			if claimed[id] {
				continue
			}
			targets := []SupersedeTarget{}
			for j := i - 1; j >= 0; j-- {
				older := rows[j]
				olderID := str(older["eventId"])
				if claimed[olderID] || !store.CanSupersedeEvent(candidate, older) {
					continue
				}
				score := TextSimilarity(str(candidate["text"]), str(older["text"]))
				if score < threshold {
					continue
				}
				claimed[olderID] = true
				targets = append(targets, SupersedeTarget{older["eventId"], older["ts"], older["text"], score})
			}
			if len(targets) > 0 {
				out = append(out, Proposal{key, Revision{candidate["eventId"], candidate["ts"], candidate["text"]}, targets})
			}
		}
	}
	return out, u.Err()
}

type HintOptions struct {
	Threshold      *float64
	Limit          int
	ExcludeEventID string
	ICUDirectory   string
}

func FindSupersedeCandidates(events []store.Event, text string, options HintOptions) ([]SupersedeTarget, error) {
	subject := trim(text)
	out := []SupersedeTarget{}
	if subject == "" {
		return out, nil
	}
	threshold := DefaultHintThreshold
	if options.Threshold != nil {
		threshold = *options.Threshold
	}
	for _, event := range store.FilterTemporal(events, "", false) {
		if str(event["eventId"]) == options.ExcludeEventID || trim(str(event["text"])) == "" {
			continue
		}
		score := TextSimilarity(subject, str(event["text"]))
		if score >= threshold {
			out = append(out, SupersedeTarget{event["eventId"], event["ts"], event["text"], score})
		}
	}
	u, err := icu.NewWithDirectory(options.ICUDirectory)
	if err != nil {
		return nil, err
	}
	defer u.Close()
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Similarity != out[j].Similarity {
			return out[i].Similarity > out[j].Similarity
		}
		return u.Compare(str(out[i].TS), str(out[j].TS)) < 0
	})
	limit := max(1, options.Limit)
	if len(out) > limit {
		out = out[:limit]
	}
	return out, u.Err()
}

func (x *searcher) scope(value string) (string, error) { return store.NormalizeScope(value) }

// Temporal authority remains in Store. Retrieval applies identity and private TTL
// after that whole-space fold, preserving includeInvalid's TTL bypass.
func (x *searcher) visible(events []store.Event, options Options) ([]store.Event, error) {
	requested := ""
	if options.Scope != "" {
		var err error
		requested, err = store.NormalizeScope(options.Scope)
		if err != nil {
			return nil, err
		}
	}
	rows := store.FilterTemporal(events, options.AsOf, options.IncludeInvalid)
	days := float64(30)
	if prefix := decimalPrefix.FindString(trim(x.s.LookupEnv("AIOS_AGENT_PRIVATE_TTL_DAYS"))); prefix != "" {
		if parsed, err := strconv.ParseFloat(prefix, 64); err == nil && !math.IsInf(parsed, 0) && parsed >= 0 {
			days = parsed
		}
	}
	cutoff := ""
	if !options.IncludeInvalid && days != 0 {
		at := store.NormalizeISO(options.AsOf)
		if at == "" {
			at = store.FormatISO(time.Now())
		}
		base, _ := dates.Parse(at)
		millis := float64(base.UnixMilli()) - days*86400000
		if math.IsInf(millis, 0) || math.IsNaN(millis) || math.Abs(millis) > 8640000000000000 {
			return nil, &text16.ValueError{Name: "RangeError", Message: "Invalid time value"}
		}
		cutoff = store.FormatISO(time.UnixMilli(int64(millis)))
	}
	visible := []store.Event{}
	agent := store.NormalizeAgent(options.Agent)
	for _, row := range rows {
		if err := x.ctx.Err(); err != nil {
			return nil, err
		}
		if !options.IncludeCandidates && row["claimStatus"] == "candidate" {
			continue
		}
		scope, err := store.NormalizeScope(str(row["scope"]))
		if err != nil {
			return nil, err
		}
		if requested != "" && scope != requested {
			continue
		}
		if scope != "project_shared" && (agent == "" || store.NormalizeAgent(str(row["agent"])) != agent) {
			continue
		}
		if cutoff != "" && scope != "project_shared" {
			at := store.NormalizeISO(fallback(str(row["validAt"]), str(row["ts"])))
			if at != "" && at < cutoff {
				continue
			}
		}
		visible = append(visible, row)
	}
	return visible, nil
}

// Canonical proposals and ALLOW receipts own visibility. The derived cache uses
// the same Memo filesystem and lock owner as the frozen source protocol.
func (x *searcher) archived() (map[string]bool, error) {
	return dream.ReadArchiveIndex(x.ctx, x.s, x.u, x.deriveArchived)
}

func (x *searcher) deriveArchived() ([]string, error) {
	root := filepath.Join(x.s.MemoRoot, "dream")
	receipts, err := x.readRows(filepath.Join(root, "governance", "events.jsonl"), false, false)
	if err != nil {
		return nil, err
	}
	sort.SliceStable(receipts, func(i, j int) bool { return x.u.Compare(str(receipts[i]["at"]), str(receipts[j]["at"])) < 0 })
	states := map[string]string{}
	for _, row := range receipts {
		id := str(row["proposalId"])
		if str(row["kind"]) != "memo.dream-governance-receipt" || str(row["decision"]) != "ALLOW" || id == "" {
			continue
		}
		switch str(row["action"]) {
		case "approve":
			states[id] = "approved"
		case "reject":
			states[id] = "rejected"
		case "archive":
			states[id] = "archived"
		case "gc":
			states[id] = "gc"
		case "restore":
			states[id] = "restored"
		}
	}
	ids, seen := []string{}, map[string]bool{}
	entries, err := os.ReadDir(filepath.Join(root, "proposals"))
	if os.IsNotExist(err) {
		return ids, nil
	}
	if err != nil {
		return nil, err
	}
	sort.SliceStable(entries, func(i, j int) bool { return x.u.Compare(entries[i].Name(), entries[j].Name()) < 0 })
	if err := x.u.Err(); err != nil {
		return nil, err
	}
	for _, entry := range entries {
		if err := x.ctx.Err(); err != nil {
			return nil, err
		}
		if !entry.Type().IsRegular() || !strings.HasSuffix(entry.Name(), ".json") {
			continue
		}
		data, err := os.ReadFile(filepath.Join(root, "proposals", entry.Name()))
		if err != nil {
			return nil, err
		}
		var raw any
		if err = text16.Unmarshal(data, &raw); err != nil {
			return nil, err
		}
		proposal, ok := raw.(map[string]any)
		if !ok || str(proposal["kind"]) != "memo.dream-consolidation-proposal" {
			continue
		}
		state := states[str(proposal["proposalId"])]
		if state != "archived" && state != "gc" {
			continue
		}
		actions, _ := proposal["actions"].([]any)
		for _, value := range actions {
			if action, ok := value.(map[string]any); ok {
				if id := trim(str(action["eventId"])); id != "" && !seen[id] {
					seen[id] = true
					ids = append(ids, id)
				}
			}
		}
	}
	return ids, nil
}
