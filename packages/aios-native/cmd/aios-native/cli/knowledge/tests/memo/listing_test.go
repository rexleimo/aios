package memo_test

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
)

func fixtureEvents(p *pair, storage string, events []map[string]any) {
	p.t.Helper()
	p.write(".aios/memo/config.json", `{"active":"`+storage+`"}`)
	if storage == "file" {
		lines := []string{}
		for _, event := range events {
			raw, _ := text16.Marshal(event)
			lines = append(lines, string(raw))
		}
		p.write(".aios/memo/file/events.jsonl", strings.Join(lines, "\n")+"\n")
		return
	}
	for i, event := range events {
		raw, _ := text16.MarshalIndent(event, "", "  ")
		p.write(fmt.Sprintf(".aios/memo/split/events/default/%012d.json", i+1), string(raw)+"\n")
	}
}
func fixture(id, ts, scope, agent, text string) map[string]any {
	return map[string]any{"eventId": id, "seq": 1, "ts": ts, "space": "default", "scope": scope, "agent": agent, "text": text, "kind": "memo", "role": "user", "refs": []string{"fixture"}, "claimStatus": "verified"}
}

func TestListNewestWithoutRankingAndVisibilityFilters(t *testing.T) {
	for _, storage := range []string{"file", "split"} {
		t.Run(storage, func(t *testing.T) {
			p := setup(t)
			events := []map[string]any{
				fixture("old", "2020-01-01T00:00:00.000Z", "project_shared", "", "old retired"),
				fixture("owner", "2026-11-26T00:00:00.000Z", "agent_private", "agent-a", "owner private"),
				fixture("foreign", "2026-11-26T01:00:00.000Z", "agent_private", "agent-b", "foreign private"),
				fixture("future", "2030-01-01T00:00:00.000Z", "project_shared", "", "future"),
				fixture("new", "2026-11-27T00:00:00.000Z", "project_shared", "", "latest shared\nrow"),
				fixture("expired", "2000-01-01T00:00:00.000Z", "agent_ephemeral", "agent-a", "expired private"),
			}
			events[4]["supersedes"] = []string{"old"}
			events[4]["validAt"] = "2021-01-01T00:00:00.000Z"
			candidate := fixture("candidate", "2026-11-27T01:00:00.000Z", "project_shared", "", "candidate hidden")
			candidate["claimStatus"] = "candidate"
			events = append(events, candidate)
			fixtureEvents(p, storage, events)
			feedback := strings.Repeat(`{"kind":"aios.memory-recall-feedback","eventId":"old","signal":"useful"}`+"\n", 8)
			p.write(".aios/context-db/telemetry/memory-recall-feedback.jsonl", feedback)
			for _, args := range [][]string{{"list"}, {"list", "--include-invalid"}, {"list", "ignored query", "--limit", "2tail"}, {"list", "--include-invalid", "--limit", "1000000000000000000000"}, {"list", "--agent", "agent-a"}, {"list", "--scope", "private", "--agent", "agent-a"}, {"list", "--include-invalid", "--agent", "agent-a"}, {"list", "--as-of", "2020-06-01"}, {"list", "--scope", "invalid"}} {
				p.run(args...)
			}
		})
	}
}

func TestLegacyFallbackIntentionallyIgnoresFilters(t *testing.T) {
	p := setup(t)
	p.write(".aios/context-db/sessions/workspace-memory--default/l2-events.jsonl", `{"ts":"2020-01-01T00:00:00.000Z","seq":1,"kind":"memo","role":"user","text":"legacy private-looking text","refs":["old"]}`+"\nmalformed partial\n"+`{"ts":"2020-01-02T00:00:00.000Z","seq":2,"kind":"memo","role":"assistant","text":"assistant omitted"}`+"\n")
	r := p.run("list", "--scope", "private", "--agent", "other", "--as-of", "2000-01-01")
	if !strings.Contains(r.Out, "legacy private-looking text") || strings.Contains(r.Out, "assistant omitted") {
		t.Fatal(r)
	}
	// Canonical nonempty pool can still become empty after filters, triggering
	// this compatibility fallback. This preserves source's existing behavior.
	fixtureEvents(p, "file", []map[string]any{fixture("future", "2030-01-01T00:00:00.000Z", "project_shared", "", "future canonical")})
	p.run("list", "--scope", "private", "--agent", "other", "--as-of", "2000-01-01")
}

func TestLegacyLargeLimitKeepsOriginalNumberSlice(t *testing.T) {
	p := setup(t)
	p.write(".aios/context-db/sessions/workspace-memory--default/l2-events.jsonl", `{"kind":"memo","text":"first","ts":"2020-01-01T00:00:00.000Z"}`+"\n"+`{"kind":"memo","text":"second","ts":"2020-01-02T00:00:00.000Z"}`+"\n")
	r := p.run("list", "--limit", "1000000000000000000000")
	if strings.Count(r.Out, "- [") != 2 {
		t.Fatalf("legacy slice unexpectedly used canonical reparse: %+v", r)
	}
}

func TestSpacesUseActualSessionDirectoriesAndLocaleOrder(t *testing.T) {
	p := setup(t)
	p.run("use", "É Space")
	for _, suffix := range []string{"zeta", "ä", "é-space", "Alpha", "中文"} {
		for _, root := range []string{p.node, p.goRoot} {
			if err := os.MkdirAll(filepath.Join(root, ".aios/context-db/sessions/workspace-memory--"+suffix), 0755); err != nil {
				t.Fatal(err)
			}
		}
	}
	p.write(".aios/context-db/sessions/workspace-memory--not-a-directory", "")
	p.run("space", "list")
	// Canonical memo events alone do not invent a legacy space.
	p.write(".aios/memo/split/events/not-a-space/000000000001.json", `{"kind":"memo","text":"x"}`)
	p.run("space", "list")
	q := setup(t)
	q.write("memory/context-db/sessions/workspace-memory--legacy/meta.json", "{}")
	q.run("space", "list")
}

func TestHintsThresholdPreviewThreeLimitAndNoFactLinks(t *testing.T) {
	p := setup(t)
	base := "one two three four five six seven eight nine ten"
	events := []map[string]any{}
	for i := 0; i < 5; i++ {
		events = append(events, fixture(fmt.Sprint("hint-", i), fmt.Sprintf("2026-11-%02dT00:00:00.000Z", i+1), "project_shared", "", base))
	}
	events = append(events, fixture("private-hidden", "2026-11-20T00:00:00.000Z", "agent_private", "other", base))
	fixtureEvents(p, "file", events)
	r := p.run("add", base)
	if !strings.Contains(r.Out, "Hint: 3 existing fact(s)") || strings.Contains(r.Out, "private-hidden") {
		t.Fatal(r)
	}
	newRows := rows(t, filepath.Join(p.goRoot, ".aios/memo/file/events.jsonl"))
	if _, ok := newRows[len(newRows)-1]["supersedes"]; ok {
		t.Fatal("hint wrote link")
	}
	p.run("add", base, "--no-supersede-hint")
	t.Setenv("AIOS_MEMO_SUPERSEDE_HINT", "0")
	p.run("add", base)
	t.Setenv("AIOS_MEMO_SUPERSEDE_HINT", "")
	p.run("add", base, "--supersedes", "hint-0,hint-0,unknown")
	p.run("list", "--include-invalid")
	q := setup(t)
	q.run("add", "包管理器采用pnpm，默认Node版本固定为24，CI执行统一检查。")
	q.run("add", "包管理器采用pnpm，默认Node版本固定为25，CI执行统一检查。")
	q.run("add", "한글中文🩷。ＡＢＣ𠀀𠀁")
	q.run("add", "한글中文🩷。ＡＢＣ𠀀𠀁")
	q.run("add", strings.Repeat("事实", 35))
	q.run("add", strings.Repeat("事实", 35))
	q.run("add", strings.Repeat("😀", 31))
	q.run("add", strings.Repeat("😀", 31))
	// Isolated UTF-16 units remain distinct in mixed-script token sets. A Go
	// range that silently replaces them would inflate the Jaccard score here.
	rawA := text16.FromUnits(append(append(text16.Units("中文事实持续使用"), 0xd800), text16.Units("尾")...))
	rawB := text16.FromUnits(append(append(text16.Units("中文事实持续使用"), 0xd801), text16.Units("尾")...))
	q.run("add", rawA)
	q.run("add", rawB)
	threshold := setup(t)
	fixtureEvents(threshold, "file", []map[string]any{fixture("at-threshold", "2026-01-01T00:00:00.000Z", "project_shared", "", "a b c d e f g h i j"), fixture("below-threshold", "2026-01-02T00:00:00.000Z", "project_shared", "", "a b c d e f h i j k")})
	got := threshold.run("add", "a b c d e f g")
	if !strings.Contains(got.Out, "at-threshold (0.70)") || strings.Contains(got.Out, "below-threshold") {
		t.Fatalf("hint threshold changed: %+v", got)
	}
}

func TestHintsScanOnlyNewestFiveHundred(t *testing.T) {
	p := setup(t)
	events := []map[string]any{fixture("outside-scan", "2020-01-01T00:00:00.000Z", "project_shared", "", "unique matching older fact")}
	for i := 0; i < 500; i++ {
		events = append(events, fixture(fmt.Sprintf("recent-%03d", i), "2026-01-01T00:00:00.000Z", "project_shared", "", fmt.Sprint("other ", i)))
	}
	fixtureEvents(p, "file", events)
	r := p.run("add", "unique matching older fact")
	if strings.Contains(r.Out, "Hint:") {
		t.Fatal(r)
	}
}
