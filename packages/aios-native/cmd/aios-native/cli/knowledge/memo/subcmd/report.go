package subcmd

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/rexleimo/aios/packages/aios-native/internal/memory/application/candidates"
	"github.com/rexleimo/aios/packages/aios-native/internal/memory/recall"
	"github.com/rexleimo/aios/packages/aios-native/internal/memory/store"
)

type reportSpace struct {
	Space             string   `json:"space"`
	SpaceKey          string   `json:"spaceKey"`
	Events            int      `json:"events"`
	Chars             int      `json:"chars"`
	Superseded        int      `json:"superseded"`
	OldestTs          *string  `json:"oldestTs"`
	NewestTs          *string  `json:"newestTs"`
	Impressions       int      `json:"impressions"`
	Useful            int      `json:"useful"`
	Candidates        int      `json:"candidates"`
	InvalidationRatio float64  `json:"invalidationRatio"`
	AdoptionRate      *float64 `json:"adoptionRate"`
}

type reportTotals struct {
	Events     int `json:"events"`
	Spaces     int `json:"spaces"`
	Superseded int `json:"superseded"`
}

type reportCandidates struct {
	Pending  int `json:"pending"`
	Promoted int `json:"promoted"`
	Rejected int `json:"rejected"`
	Expired  int `json:"expired"`
	Backlog  int `json:"backlog"`
}

type reportFeedback struct {
	Impressions  int      `json:"impressions"`
	Useful       int      `json:"useful"`
	AdoptionRate *float64 `json:"adoptionRate"`
}

type reportPinned struct {
	Source    string `json:"source"`
	Chars     int    `json:"chars"`
	MaxChars  int    `json:"maxChars"`
	Truncated bool   `json:"truncated"`
}

type memoryReport struct {
	GeneratedAt string           `json:"generatedAt"`
	Storage     string           `json:"storage"`
	Totals      reportTotals     `json:"totals"`
	Spaces      []reportSpace    `json:"spaces"`
	Candidates  reportCandidates `json:"candidates"`
	Feedback    reportFeedback   `json:"feedback"`
	Pinned      []reportPinned   `json:"pinned"`
}

func adoptionRate(useful, impressions int) *float64 {
	total := useful + impressions
	if total <= 0 {
		return nil
	}
	v := float64(useful) / float64(total)
	return &v
}

func formatPercent(v *float64) string {
	if v == nil {
		return "n/a"
	}
	return fmt.Sprintf("%.1f%%", (*v)*100)
}

func buildMemoryReport(c *Context, now time.Time) (memoryReport, error) {
	active, err := c.Storage()
	if err != nil {
		return memoryReport{}, err
	}
	view, err := c.Store.ReadEvents(c.Ctx, store.ReadOptions{
		Storage:           active,
		Space:             "",
		TolerateMalformed: true,
	})
	if err != nil {
		return memoryReport{}, err
	}
	feedback := recall.ReadFeedbackScores(c.Ctx, c.Store)
	terminalStates, err := candidates.New(c.Store, c.Store).TerminalStatuses(c.Ctx)
	if err != nil {
		return memoryReport{}, err
	}

	supersededIDs := map[string]bool{}
	for _, ev := range view.Events {
		for _, id := range store.Supersedes(ev["supersedes"]) {
			if id != "" {
				supersededIDs[id] = true
			}
		}
	}

	bySpace := map[string]*reportSpace{}
	feedbackImpressions, feedbackUseful := 0, 0
	var candTally reportCandidates
	totalSuperseded := 0

	for _, ev := range view.Events {
		spaceKey := EventString(ev, "spaceKey")
		if spaceKey == "" {
			spaceKey = "default"
		}
		bucket, ok := bySpace[spaceKey]
		if !ok {
			spaceName := EventString(ev, "space")
			if spaceName == "" {
				spaceName = spaceKey
			}
			bucket = &reportSpace{Space: spaceName, SpaceKey: spaceKey}
			bySpace[spaceKey] = bucket
		}
		bucket.Events++
		bucket.Chars += store.LengthUTF16(EventString(ev, "text"))
		eventID := EventString(ev, "eventId")
		if supersededIDs[eventID] {
			bucket.Superseded++
			totalSuperseded++
		}
		if ts := EventString(ev, "ts"); ts != "" {
			if bucket.OldestTs == nil || ts < *bucket.OldestTs {
				v := ts
				bucket.OldestTs = &v
			}
			if bucket.NewestTs == nil || ts > *bucket.NewestTs {
				v := ts
				bucket.NewestTs = &v
			}
		}
		fb := feedback.Get(eventID)
		if fb.Impressions > 0 || fb.Useful > 0 {
			bucket.Impressions += fb.Impressions
			bucket.Useful += fb.Useful
			feedbackImpressions += fb.Impressions
			feedbackUseful += fb.Useful
		}
		if EventString(ev, "scope") == "project_shared" && EventString(ev, "claimStatus") == "candidate" {
			bucket.Candidates++
			status := terminalStates[eventID]
			if status == "" {
				status = "pending"
			}
			switch status {
			case "pending":
				candTally.Pending++
			case "promoted":
				candTally.Promoted++
			case "rejected":
				candTally.Rejected++
			case "expired":
				candTally.Expired++
			}
		}
	}

	spaces := make([]reportSpace, 0, len(bySpace))
	for _, b := range bySpace {
		if b.Events > 0 {
			b.InvalidationRatio = float64(b.Superseded) / float64(b.Events)
		}
		b.AdoptionRate = adoptionRate(b.Useful, b.Impressions)
		spaces = append(spaces, *b)
	}
	sort.Slice(spaces, func(i, j int) bool { return spaces[i].SpaceKey < spaces[j].SpaceKey })

	pinned := []reportPinned{}
	for _, backend := range []string{"split", "file"} {
		blocks, err := c.Store.ReadPinnedEntries(c.Ctx, backend)
		if err != nil {
			return memoryReport{}, err
		}
		for _, block := range blocks {
			rendered := store.RenderPinned(block.Content, DefaultPinnedMaxChars)
			pinned = append(pinned, reportPinned{
				Source:    "memo:" + backend + ":" + block.SafeSpace,
				Chars:     store.LengthUTF16(store.NormalizePinnedContent(block.Content)),
				MaxChars:  rendered.MaxChars,
				Truncated: rendered.Truncated,
			})
		}
	}

	candTally.Backlog = candTally.Pending
	return memoryReport{
		GeneratedAt: store.FormatISO(now),
		Storage:     active,
		Totals: reportTotals{
			Events:     len(view.Events),
			Spaces:     len(spaces),
			Superseded: totalSuperseded,
		},
		Spaces:     spaces,
		Candidates: candTally,
		Feedback: reportFeedback{
			Impressions:  feedbackImpressions,
			Useful:       feedbackUseful,
			AdoptionRate: adoptionRate(feedbackUseful, feedbackImpressions),
		},
		Pinned: pinned,
	}, nil
}

func renderMemoryReport(r memoryReport) string {
	lines := []string{
		fmt.Sprintf("Memory report (storage: %s, generated %s)", r.Storage, r.GeneratedAt),
		"Spaces:",
	}
	if len(r.Spaces) == 0 {
		lines = append(lines, "  (none)")
	}
	for _, s := range r.Spaces {
		span := ""
		if s.OldestTs != nil && s.NewestTs != nil {
			span = ", " + *s.OldestTs + " -> " + *s.NewestTs
		}
		inv := s.InvalidationRatio
		lines = append(lines, fmt.Sprintf("  %s: %d events, %d chars, %d superseded (%s invalidated), %d candidates, feedback %d impressions/%d useful (adoption %s)%s",
			s.SpaceKey, s.Events, s.Chars, s.Superseded, formatPercent(&inv), s.Candidates, s.Impressions, s.Useful, formatPercent(s.AdoptionRate), span))
	}
	lines = append(lines, fmt.Sprintf("Feedback: %d impressions, %d useful, adoption %s",
		r.Feedback.Impressions, r.Feedback.Useful, formatPercent(r.Feedback.AdoptionRate)))
	lines = append(lines, fmt.Sprintf("Candidates: %d pending, %d promoted, %d rejected, %d expired (backlog %d)",
		r.Candidates.Pending, r.Candidates.Promoted, r.Candidates.Rejected, r.Candidates.Expired, r.Candidates.Backlog))
	lines = append(lines, "Pinned blocks:")
	if len(r.Pinned) == 0 {
		lines = append(lines, "  (none)")
	}
	for _, p := range r.Pinned {
		tag, trunc := "[ok]", ""
		if p.Truncated {
			tag, trunc = "[over-budget]", ", truncated"
		}
		lines = append(lines, fmt.Sprintf("  %s %s %d/%d chars%s", tag, p.Source, p.Chars, p.MaxChars, trunc))
	}
	return strings.Join(lines, "\n")
}

// Report executes `aios memo report [--json]`.
func Report(c *Context, argv []string) error {
	jsonOut := false
	for _, arg := range argv[1:] {
		if arg == "--json" {
			jsonOut = true
		} else {
			return Usage("Usage: memo report [--json]")
		}
	}
	report, err := buildMemoryReport(c, time.Now().UTC())
	if err != nil {
		return err
	}
	if jsonOut {
		return c.PrintJSON(report)
	}
	c.Log(renderMemoryReport(report))
	return nil
}
