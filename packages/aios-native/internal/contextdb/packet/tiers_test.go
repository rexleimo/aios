package packet

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/rexleimo/aios/packages/aios-native/internal/contextdb/store"
)

func TestTierAllocationKeepsAllRulesVisibleBehindLargePinnedRule(t *testing.T) {
	big := "PINNED-BIG: " + strings.Repeat("critical workspace rule detail ", 140)
	items := []TierItem{{ID: "big", Kind: TierPinned, Body: big}}
	titles := []string{}
	for i := 0; i < 10; i++ {
		title := fmt.Sprintf("RULE-%02d: keep this invariant", i+1)
		titles = append(titles, title)
		items = append(items, TierItem{ID: fmt.Sprintf("rule-%d", i+1), Kind: TierPinned, Body: title + "\n" + strings.Repeat("extra detail ", 4)})
	}
	allocs := AllocateTiers(items, 1200)
	if len(allocs) != len(items) {
		t.Fatalf("allocation count mismatch: %d", len(allocs))
	}
	for i, title := range titles {
		text := allocs[i+1].Text
		if strings.TrimSpace(text) == "" || !strings.Contains(text, title) {
			t.Fatalf("rule %d was squeezed out: %q", i+1, text)
		}
	}
	if allocs[0].Level == LevelL2 {
		t.Fatalf("4KB pinned rule should not fit as L2 in 1200 byte budget")
	}
	if len(allocs[0].Text) > TierL1MaxBytes {
		t.Fatalf("non-L2 text exceeded L1 cap: %d", len(allocs[0].Text))
	}
}

func TestTierAllocationNeverPartiallyTruncatesL2(t *testing.T) {
	body := strings.Repeat("long continuous sentence without breaks ", 200)
	allocs := AllocateTiers([]TierItem{{ID: "one", Kind: TierPinned, Body: body}}, 2500)
	alloc := allocs[0]
	if alloc.Level == LevelL2 && alloc.Text != strings.TrimSpace(body) {
		t.Fatalf("L2 must equal full body")
	}
	if alloc.Level != LevelL2 && len(alloc.Text) > TierL1MaxBytes {
		t.Fatalf("L2 fallback partially cut body: %d bytes", len(alloc.Text))
	}
	if alloc.Level == LevelL2 && len(alloc.Text) > 2500+TierShortBodySlack {
		t.Fatalf("L2 exceeded budget plus slack: %d", len(alloc.Text))
	}
}

func TestTierAllocationPromotesAllL1BeforeL2(t *testing.T) {
	pinned := "P\n" + strings.Repeat("error path /workspace/rule.go must hold\n", 40)
	handoff := "H\n" + strings.Repeat("must keep next handoff detail\n", 8)
	items := []TierItem{
		{ID: "pinned", Kind: TierPinned, Body: pinned},
		{ID: "handoff", Kind: TierHandoff, Body: handoff},
	}
	l0Total := len(tierL0(pinned)) + len(tierL0(handoff))
	dP1 := len(tierL1(pinned)) - len(tierL0(pinned))
	dH1 := len(tierL1(handoff)) - len(tierL0(handoff))
	dP2 := 0
	if strings.TrimSpace(pinned) == tierL1(pinned) {
		t.Fatalf("fixture must require an L2 widening step")
	}
	dP2 = len(strings.TrimSpace(pinned)) - len(tierL1(pinned))
	if dH1 <= TierShortBodySlack || dP2 <= TierShortBodySlack {
		t.Fatalf("fixture deltas must exceed slack: dH1=%d dP2=%d", dH1, dP2)
	}
	budget := l0Total + dP1 + dH1 + dP2 - 1
	allocs := AllocateTiers(items, budget)
	if allocs[0].Level != LevelL1 || allocs[1].Level != LevelL1 {
		t.Fatalf("both entries must reach L1 before L2: pinned=%s handoff=%s", allocs[0].Level, allocs[1].Level)
	}
}

func TestTierAllocationPromotesUnchangedL1ToL2(t *testing.T) {
	body := "first line\n" + strings.Repeat("prose ", 300)
	allocs := AllocateTiers([]TierItem{{ID: "long", Kind: TierPinned, Body: body}}, 4096)
	if allocs[0].Level != LevelL2 || allocs[0].Text != strings.TrimSpace(body) {
		t.Fatalf("entry whose L1 equals L0 must still reach L2: level=%s len=%d", allocs[0].Level, len(allocs[0].Text))
	}
}

func TestTierAllocationSlackUsesPromotionDelta(t *testing.T) {
	first := strings.Repeat("a", 60)
	atLimit := TierItem{ID: "at-limit", Kind: TierPinned, Body: first + "\n" + strings.Repeat("b", TierShortBodySlack-1)}
	if delta := len(tierL1(atLimit.Body)) - len(tierL0(atLimit.Body)); delta != TierShortBodySlack {
		t.Fatalf("fixture delta = %d, want %d", delta, TierShortBodySlack)
	}
	okAllocs := AllocateTiers([]TierItem{atLimit}, len(first)+TierShortBodySlack-10)
	if okAllocs[0].Level != LevelL1 {
		t.Fatalf("delta == TierShortBodySlack must use slack despite long final body: level=%s", okAllocs[0].Level)
	}
	over := atLimit
	over.Body = first + "\n" + strings.Repeat("b", TierShortBodySlack)
	overAllocs := AllocateTiers([]TierItem{over}, len(first)+TierShortBodySlack-10)
	if overAllocs[0].Level != LevelL0 {
		t.Fatalf("delta > TierShortBodySlack must not use slack: level=%s", overAllocs[0].Level)
	}
}

func TestTierAllocationShortBodySlackAndContinuityCoverage(t *testing.T) {
	short := strings.Repeat("a", 100) + "\n" + strings.Repeat("b", 19)
	items := []TierItem{
		{ID: "pinned", Kind: TierPinned, Body: "pinned rule"},
		{ID: "continuity", Kind: TierContinuity, Body: short},
		{ID: "handoff", Kind: TierHandoff, Body: "handoff intent\nnext step"},
	}
	allocs := AllocateTiers(items, 5)
	for _, alloc := range allocs {
		if alloc.Text == "" {
			t.Fatalf("coverage dropped item %s", alloc.ID)
		}
	}
	wider := AllocateTiers(items, 150)
	if wider[1].Text != short {
		t.Fatalf("short body should upgrade intact under slack, got level %s len %d", wider[1].Level, len(wider[1].Text))
	}
}

func TestHandoffBlockRespectsClaimGate(t *testing.T) {
	workspace := t.TempDir()
	s, err := store.Open(store.Config{Workspace: workspace})
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(s.Root, "sessions", "source")
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	write := func(packet map[string]any) string {
		t.Helper()
		raw, err := json.Marshal(packet)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "handoff.json"), raw, 0644); err != nil {
			t.Fatal(err)
		}
		return handoffBlock(s, dir, "receiver")
	}

	if got := write(map[string]any{"intent": "open packet"}); !strings.Contains(got, "open packet") {
		t.Fatalf("open packet must render: %q", got)
	}
	if got := write(map[string]any{"intent": "claimed elsewhere", "claimStatus": "claimed", "claimedBy": "other", "receivingCwd": workspace}); got != "" {
		t.Fatalf("claimed-by-other packet must not render: %q", got)
	}
	if got := write(map[string]any{"intent": "wrong cwd", "claimStatus": "claimed", "claimedBy": "receiver", "receivingCwd": filepath.Join(workspace, "elsewhere")}); got != "" {
		t.Fatalf("claimed packet in another workspace must not render: %q", got)
	}
	if got := write(map[string]any{"intent": "legacy claimed", "claimStatus": "claimed", "claimedBy": "receiver"}); got != "" {
		t.Fatalf("claimed packet without receivingCwd must not render: %q", got)
	}
	if got := write(map[string]any{"intent": "claimed here", "claimStatus": "claimed", "claimedBy": "receiver", "receivingCwd": workspace}); !strings.Contains(got, "claimed here") {
		t.Fatalf("claimed packet for owning session must render: %q", got)
	}
	if got := write(map[string]any{"intent": "superseded", "claimStatus": "superseded", "claimedBy": "receiver", "receivingCwd": workspace}); got != "" {
		t.Fatalf("superseded packet must not render: %q", got)
	}
}
