package packet

import (
	"math"
	"sort"
	"strings"

	"github.com/rexleimo/aios/packages/aios-native/internal/contextdb/query/value"
)

type selection struct {
	events                                    []R
	rawTokens, compressed, dropped, truncated int
}
type candidate struct {
	event                                     R
	index                                     int
	priority                                  float64
	protect, hardProtect                      bool
	raw, compressedText, chosen               value.Text
	rawTokens, compressedTokens, chosenTokens int
	compressedApplied, truncated, dropped     bool
}

func priority(event R, index, total int, l *value.Language) (float64, bool) {
	text := value.Inline(event["text"]).String()
	kind := l.Lower(value.Units(event["kind"]).String())
	recency := 1.0
	if total > 1 {
		recency = float64(index) / float64(total-1)
	}
	score := recency * 2.2
	if event["role"] == "user" {
		score += 1.2
	}
	if event["role"] == "assistant" {
		score += 0.6
	}
	if strings.Contains(kind, "error") {
		score += 3
	}
	if strings.Contains(kind, "warning") {
		score += 1.4
	}
	if importantText(text) {
		score += 2
	}
	if commandSignal.MatchString(text) {
		score += 0.9
	}
	if fileSignal.MatchString(text) {
		score += 0.8
	}
	if len(value.Refs(event["refs"])) > 0 {
		score += 0.6
	}
	t := value.Object(event["turn"])
	if len(value.List(t["workItemRefs"])) > 0 {
		score += 0.7
	}
	if t["outcome"] == "retry-needed" || t["outcome"] == "correction" {
		score += 1.1
	}
	return score, index == total-1 || score >= 4.6 || protectedSignal.MatchString(text)
}
func tierBudgetBytes(budget float64) int {
	if budget <= 0 {
		return 32768
	}
	bytes := int(budget * 4)
	if bytes < 512 {
		return 512
	}
	return bytes
}
func tokenStrategy(v any) string {
	s, ok := v.(string)
	if !ok {
		return "balanced"
	}
	s = strings.ToLower(value.TrimString(s))
	if s == "legacy" || s == "balanced" || s == "aggressive" {
		return s
	}
	return "balanced"
}
func legacyBudget(events []R, budget float64) selection {
	out := selection{events: []R{}}
	for _, e := range events {
		out.rawTokens += eventTokens(e, value.Units(e["text"]))
	}
	used := 0
	for i := len(events) - 1; i >= 0; i-- {
		e := events[i]
		cost := eventTokens(e, value.Units(e["text"]))
		if len(out.events) > 0 && float64(used+cost) > budget {
			break
		}
		if len(out.events) == 0 && float64(used+cost) > budget {
			e = value.Clone(e)
			e["text"] = truncate(value.Units(e["text"]), budget)
			out.events = append(out.events, e)
			break
		}
		out.events = append(out.events, e)
		used += cost
	}
	for i, j := 0, len(out.events)-1; i < j; i, j = i+1, j-1 {
		out.events[i], out.events[j] = out.events[j], out.events[i]
	}
	out.dropped = max(0, len(events)-len(out.events))
	for _, e := range out.events {
		if strings.Contains(value.Units(e["text"]).String(), "[truncated]") {
			out.truncated = 1
			break
		}
	}
	return out
}
func budgetEvents(events []R, budget float64, strategy string, l *value.Language) selection {
	if strategy == "legacy" {
		return legacyBudget(events, budget)
	}
	out := selection{events: []R{}}
	if len(events) == 0 {
		return out
	}
	candidates := []*candidate{}
	total := 0
	for i, event := range events {
		raw := value.Units(event["text"])
		compressed := safeCompress(raw, strategy == "aggressive", l)
		score, protect := priority(event, i, len(events), l)
		c := &candidate{event: event, index: i, priority: score, protect: protect, hardProtect: i == len(events)-1, raw: raw, compressedText: compressed, chosen: raw, rawTokens: eventTokens(event, raw), compressedTokens: eventTokens(event, compressed)}
		c.chosenTokens = c.rawTokens
		total += c.rawTokens
		candidates = append(candidates, c)
	}
	out.rawTokens = total
	if float64(total) > budget {
		order := []*candidate{}
		for _, c := range candidates {
			if c.compressedTokens < c.rawTokens {
				order = append(order, c)
			}
		}
		sort.SliceStable(order, func(i, j int) bool {
			a, b := order[i], order[j]
			if a.protect != b.protect {
				return !a.protect
			}
			sa, sb := a.rawTokens-a.compressedTokens, b.rawTokens-b.compressedTokens
			if sa != sb {
				return sa > sb
			}
			if a.priority != b.priority {
				return a.priority < b.priority
			}
			return a.index < b.index
		})
		for _, c := range order {
			if float64(total) <= budget {
				break
			}
			if c.chosenTokens <= c.compressedTokens {
				continue
			}
			total = total - c.chosenTokens + c.compressedTokens
			c.chosen, c.chosenTokens, c.compressedApplied = c.compressedText, c.compressedTokens, true
		}
	}
	less := func(a, b *candidate) bool {
		if a.hardProtect != b.hardProtect {
			return !a.hardProtect
		}
		if a.protect != b.protect {
			return !a.protect
		}
		if a.priority != b.priority {
			return a.priority < b.priority
		}
		return a.index < b.index
	}
	if float64(total) > budget {
		order := append([]*candidate{}, candidates...)
		sort.SliceStable(order, func(i, j int) bool { return less(order[i], order[j]) })
		kept := len(candidates)
		for _, c := range order {
			if float64(total) <= budget {
				break
			}
			if c.hardProtect || c.dropped {
				continue
			}
			if kept <= 1 {
				break
			}
			c.dropped = true
			kept--
			total -= c.chosenTokens
		}
	}
	active := func() []*candidate {
		out := []*candidate{}
		for _, c := range candidates {
			if !c.dropped {
				out = append(out, c)
			}
		}
		return out
	}
	for guard := 0; float64(total) > budget && guard < max(6, len(candidates)*6); guard++ {
		order := active()
		if len(order) == 0 {
			break
		}
		sort.SliceStable(order, func(i, j int) bool {
			a, b := order[i], order[j]
			if a.hardProtect == b.hardProtect && a.protect == b.protect && a.priority == b.priority && a.chosenTokens != b.chosenTokens {
				return a.chosenTokens > b.chosenTokens
			}
			return less(a, b)
		})
		c := order[0]
		reduction := max(1, int(math.Min(float64(total)-budget, math.Floor(float64(c.chosenTokens)*0.35))))
		text := truncate(c.chosen, float64(max(8, c.chosenTokens-reduction)))
		tokens := eventTokens(c.event, text)
		if tokens >= c.chosenTokens {
			if !c.hardProtect && len(order) > 1 {
				c.dropped = true
				total -= c.chosenTokens
				continue
			}
			break
		}
		total = total - c.chosenTokens + tokens
		c.chosen, c.chosenTokens, c.truncated = text, tokens, true
	}
	if float64(total) > budget {
		order := active()
		if len(order) > 1 {
			sort.SliceStable(order, func(i, j int) bool {
				a, b := order[i], order[j]
				if a.hardProtect != b.hardProtect {
					return a.hardProtect
				}
				if a.priority != b.priority {
					return a.priority > b.priority
				}
				return a.index > b.index
			})
			for _, c := range order[1:] {
				c.dropped = true
				total -= c.chosenTokens
			}
		}
	}
	if float64(total) > budget {
		order := active()
		if len(order) > 0 {
			c := order[0]
			c.chosen = truncate(c.chosen, budget)
			c.chosenTokens = eventTokens(c.event, c.chosen)
			c.truncated = true
		}
	}
	for _, c := range candidates {
		if c.dropped {
			out.dropped++
			continue
		}
		event := value.Clone(c.event)
		event["text"] = c.chosen
		out.events = append(out.events, event)
		if c.compressedApplied {
			out.compressed++
		}
		if c.truncated {
			out.truncated++
		}
	}
	if len(out.events) == 0 {
		e := value.Clone(events[len(events)-1])
		e["text"] = truncate(value.Units(e["text"]), budget)
		out.events = append(out.events, e)
	}
	return out
}
