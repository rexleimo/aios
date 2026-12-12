package selection

import "sync"

// GroupPicker tracks primary selections per group for one running gateway.
// Call only on dispatch, after removing unavailable models and duplicate accounts.
type GroupPicker struct {
	mu    sync.Mutex
	next  map[string]int
	usage map[string]map[string]uint64
}

func (p *GroupPicker) Pick(group, mode string, members []string) string {
	if len(members) == 0 {
		return ""
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	switch mode {
	case "rotate":
		if p.next == nil {
			p.next = make(map[string]int)
		}
		index := p.next[group] % len(members)
		p.next[group] = (index + 1) % len(members)
		return members[index]
	case "usage":
		if p.usage == nil {
			p.usage = make(map[string]map[string]uint64)
		}
		counts := p.usage[group]
		if counts == nil {
			counts = make(map[string]uint64)
			p.usage[group] = counts
		}
		best := members[0]
		for _, member := range members[1:] {
			if counts[member] < counts[best] {
				best = member
			}
		}
		counts[best]++
		return best
	default:
		return members[0]
	}
}
