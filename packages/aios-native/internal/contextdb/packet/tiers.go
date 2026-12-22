package packet

import (
	"regexp"
	"sort"
	"strings"
)

// Tiered context allocation keeps every pinned/continuity/handoff block
// visible at L0 before any block is deepened to L1 or full L2.
const (
	TierL0MaxBytes     = 256
	TierL1MaxBytes     = 1024
	TierShortBodySlack = 128
)

type TierKind int

const (
	TierPinned TierKind = iota
	TierHandoff
	TierContinuity
)

type TierLevel int

const (
	LevelL0 TierLevel = iota
	LevelL1
	LevelL2
)

func (l TierLevel) String() string {
	switch l {
	case LevelL0:
		return "L0"
	case LevelL1:
		return "L1"
	default:
		return "L2"
	}
}

type TierItem struct {
	ID   string
	Kind TierKind
	Body string
}

type TierAllocation struct {
	ID    string
	Kind  TierKind
	Level TierLevel
	Text  string
}

var tierSignal = regexp.MustCompile("(?i)([/\\\\][A-Za-z0-9_.-]+|[A-Za-z0-9_-]+\\.(go|ts|mjs|js|json|md|toml|yaml|yml)|https?://|`[^`]+`|\\b[A-Z][A-Z0-9_]{2,}\\b|\\b[a-z]+_[a-z0-9_]+\\b|error|must|never|always|禁止|必须)")

func cutUTF8Bytes(s string, limit int) string {
	if limit <= 0 {
		return ""
	}
	if len(s) <= limit {
		return s
	}
	cut := 0
	for i := range s {
		if i > limit {
			break
		}
		cut = i
	}
	if cut == 0 {
		return ""
	}
	return strings.TrimRight(s[:cut], " \t\r\n")
}

func tierL0(body string) string {
	for _, line := range strings.Split(strings.ReplaceAll(body, "\r\n", "\n"), "\n") {
		if line = strings.TrimSpace(line); line != "" {
			return cutUTF8Bytes(line, TierL0MaxBytes)
		}
	}
	return ""
}

// tierL1 builds an extractive view bounded by TierL1MaxBytes. Lines carrying
// paths, symbols, commands, or rules survive ahead of filler prose.
func tierL1(body string) string {
	body = strings.TrimSpace(strings.ReplaceAll(body, "\r\n", "\n"))
	if len(body) <= TierL1MaxBytes {
		return body
	}
	lines := strings.Split(body, "\n")
	picked := make([]bool, len(lines))
	if first := tierL0(body); first != "" {
		for i, line := range lines {
			if strings.TrimSpace(line) == first {
				picked[i] = true
				break
			}
		}
	}
	for i, line := range lines {
		if picked[i] || !tierSignal.MatchString(line) {
			continue
		}
		picked[i] = true
	}
	out := []string{}
	used := 0
	for i, line := range lines {
		if !picked[i] {
			continue
		}
		line = strings.TrimRight(line, " \t")
		cost := len(line)
		if len(out) > 0 {
			cost++
		}
		if used+cost > TierL1MaxBytes {
			if len(out) == 0 {
				out = append(out, cutUTF8Bytes(line, TierL1MaxBytes))
			}
			break
		}
		out = append(out, line)
		used += cost
	}
	if len(out) == 0 {
		return cutUTF8Bytes(body, TierL1MaxBytes)
	}
	return strings.Join(out, "\n")
}

func tierKindRank(k TierKind) int {
	switch k {
	case TierPinned:
		return 0
	case TierHandoff:
		return 1
	default:
		return 2
	}
}

// AllocateTiers performs phased allocation. Every item gets an L0 summary
// first. Then all items are promoted L0→L1 in pinned/handoff/continuity order
// before a second pass promotes L1 entries to full L2 in that same order. L2 is
// all-or-nothing: raw bodies are never cut mid-way.
func AllocateTiers(items []TierItem, budgetBytes int) []TierAllocation {
	out := make([]TierAllocation, len(items))
	if len(items) == 0 {
		return out
	}
	if budgetBytes < len(items) {
		budgetBytes = len(items)
	}
	l0 := make([]string, len(items))
	used := 0
	for i, item := range items {
		l0[i] = tierL0(item.Body)
		if l0[i] == "" {
			l0[i] = "-"
		}
		used += len(l0[i])
	}
	if used > budgetBytes {
		share := budgetBytes / len(items)
		if share < 1 {
			share = 1
		}
		used = 0
		for i, item := range items {
			l0[i] = cutUTF8Bytes(l0[i], share)
			if l0[i] == "" {
				l0[i] = "-"
			}
			used += len(l0[i])
			out[i] = TierAllocation{ID: item.ID, Kind: item.Kind, Level: LevelL0, Text: l0[i]}
		}
	} else {
		for i, item := range items {
			out[i] = TierAllocation{ID: item.ID, Kind: item.Kind, Level: LevelL0, Text: l0[i]}
		}
	}
	remaining := budgetBytes - used
	if remaining < 0 {
		remaining = 0
	}
	slack := TierShortBodySlack
	order := make([]int, len(items))
	for i := range order {
		order[i] = i
	}
	sort.SliceStable(order, func(a, b int) bool {
		ra, rb := tierKindRank(items[order[a]].Kind), tierKindRank(items[order[b]].Kind)
		if ra != rb {
			return ra < rb
		}
		return order[a] < order[b]
	})
	fits := func(cost int, short bool) (int, bool) {
		if cost <= remaining {
			return cost, true
		}
		over := cost - remaining
		if short && slack >= over {
			slack -= over
			return cost - over, true
		}
		return 0, false
	}
	for _, idx := range order {
		item := items[idx]
		body := strings.TrimSpace(strings.ReplaceAll(item.Body, "\r\n", "\n"))
		if body == "" {
			continue
		}
		l1 := tierL1(body)
		if out[idx].Level == LevelL0 {
			if l1 == out[idx].Text {
				out[idx].Level = LevelL1
				continue
			}
			delta := len(l1) - len(out[idx].Text)
			if delta > 0 {
				if spent, ok := fits(delta, delta <= TierShortBodySlack); ok {
					remaining -= spent
					out[idx].Level, out[idx].Text = LevelL1, l1
				}
			} else {
				out[idx].Level, out[idx].Text = LevelL1, l1
			}
		}
	}
	for _, idx := range order {
		item := items[idx]
		body := strings.TrimSpace(strings.ReplaceAll(item.Body, "\r\n", "\n"))
		if body == "" || out[idx].Level != LevelL1 || len(body) <= len(out[idx].Text) {
			continue
		}
		delta := len(body) - len(out[idx].Text)
		if spent, ok := fits(delta, delta <= TierShortBodySlack); ok {
			remaining -= spent
			out[idx].Level, out[idx].Text = LevelL2, body
		}
	}
	return out
}

func renderTieredBlock(alloc TierAllocation) string {
	text := strings.ReplaceAll(alloc.Text, "\n", "\n  ")
	return "- [" + alloc.Level.String() + "] " + text
}
