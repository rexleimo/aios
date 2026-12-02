package memo_test

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
)

func fixtureEvents(h *harness, storage string, events []map[string]any) {
	h.t.Helper()
	h.write(".aios/memo/config.json", `{"active":"`+storage+`"}`)
	if storage == "file" {
		lines := []string{}
		for _, event := range events {
			raw, _ := text16.Marshal(event)
			lines = append(lines, string(raw))
		}
		h.write(".aios/memo/file/events.jsonl", strings.Join(lines, "\n")+"\n")
		return
	}
	for i, event := range events {
		raw, _ := text16.MarshalIndent(event, "", "  ")
		h.write(fmt.Sprintf(".aios/memo/split/events/default/%012d.json", i+1), string(raw)+"\n")
	}
}

func fixture(id, ts, scope, agent, text string) map[string]any {
	return map[string]any{
		"eventId": id, "seq": 1, "ts": ts, "space": "default", "scope": scope,
		"agent": agent, "text": text, "kind": "memo", "role": "user",
		"refs": []string{"fixture"}, "claimStatus": "verified",
	}
}

func TestListNewestWithoutRankingAndVisibilityFilters(t *testing.T) {
	for _, storage := range []string{"file", "split"} {
		t.Run(storage, func(t *testing.T) {
			h := setup(t)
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
			fixtureEvents(h, storage, events)
			feedback := strings.Repeat(`{"kind":"aios.memory-recall-feedback","eventId":"old","signal":"useful"}`+"\n", 8)
			h.write(".aios/context-db/telemetry/memory-recall-feedback.jsonl", feedback)

			def := h.mustRun("list")
			if !strings.Contains(def.Out, "(new)") || strings.Contains(def.Out, "(old)") || strings.Contains(def.Out, "(future)") || strings.Contains(def.Out, "(owner)") || strings.Contains(def.Out, "(candidate)") {
				t.Fatalf("unexpected default list visibility: %+v", def)
			}

			all := h.mustRun("list", "--include-invalid")
			if !strings.Contains(all.Out, "(new)") || !strings.Contains(all.Out, "(old)") || !strings.Contains(all.Out, "(future)") || strings.Contains(all.Out, "(candidate)") {
				t.Fatalf("unexpected --include-invalid visibility: %+v", all)
			}

			lim := h.mustRun("list", "ignored query", "--include-invalid", "--limit", "2tail")
			if strings.Count(lim.Out, "- [") != 2 {
				t.Fatalf("expected limit 2, got %+v", lim)
			}

			huge := h.mustRun("list", "--include-invalid", "--limit", "1000000000000000000000")
			if strings.Count(huge.Out, "- [") != 1 || !strings.Contains(huge.Out, "(future)") {
				t.Fatalf("expected scientific-notation canonical limit reparse to 1 newest item, got %+v", huge)
			}

			agentList := h.mustRun("list", "--agent", "agent-a")
			if !strings.Contains(agentList.Out, "(owner)") || !strings.Contains(agentList.Out, "(new)") || strings.Contains(agentList.Out, "(foreign)") || strings.Contains(agentList.Out, "(expired)") {
				t.Fatalf("unexpected --agent output: %+v", agentList)
			}

			priv := h.mustRun("list", "--scope", "private", "--agent", "agent-a")
			if !strings.Contains(priv.Out, "(owner)") || strings.Contains(priv.Out, "(new)") || strings.Contains(priv.Out, "(foreign)") {
				t.Fatalf("unexpected private scope output: %+v", priv)
			}

			incAgent := h.mustRun("list", "--include-invalid", "--agent", "agent-a")
			if !strings.Contains(incAgent.Out, "(expired)") || !strings.Contains(incAgent.Out, "(owner)") {
				t.Fatalf("unexpected --include-invalid --agent output: %+v", incAgent)
			}

			asOf := h.mustRun("list", "--as-of", "2020-06-01")
			if !strings.Contains(asOf.Out, "(old)") || strings.Contains(asOf.Out, "(new)") || strings.Contains(asOf.Out, "(future)") {
				t.Fatalf("unexpected --as-of output: %+v", asOf)
			}

			if bad := h.run("list", "--scope", "invalid"); bad.Exit != 1 {
				t.Fatalf("expected exit 1 on invalid scope, got %+v", bad)
			}
		})
	}
}

func TestLegacyFallbackIntentionallyIgnoresFilters(t *testing.T) {
	h := setup(t)
	h.write(".aios/context-db/sessions/workspace-memory--default/l2-events.jsonl",
		`{"ts":"2020-01-01T00:00:00.000Z","seq":1,"kind":"memo","role":"user","text":"legacy private-looking text","refs":["old"]}`+"\n"+
			"malformed partial\n"+
			`{"ts":"2020-01-02T00:00:00.000Z","seq":2,"kind":"memo","role":"assistant","text":"assistant omitted"}`+"\n")
	r := h.mustRun("list", "--scope", "private", "--agent", "other", "--as-of", "2000-01-01")
	if !strings.Contains(r.Out, "legacy private-looking text") || strings.Contains(r.Out, "assistant omitted") {
		t.Fatal(r)
	}
	fixtureEvents(h, "file", []map[string]any{fixture("future", "2030-01-01T00:00:00.000Z", "project_shared", "", "future canonical")})
	r2 := h.mustRun("list", "--scope", "private", "--agent", "other", "--as-of", "2000-01-01")
	if !strings.Contains(r2.Out, "legacy private-looking text") {
		t.Fatalf("expected legacy fallback when filtered canonical pool is empty, got %+v", r2)
	}
}

func TestLegacyLargeLimitKeepsOriginalNumberSlice(t *testing.T) {
	h := setup(t)
	h.write(".aios/context-db/sessions/workspace-memory--default/l2-events.jsonl",
		`{"kind":"memo","text":"first","ts":"2020-01-01T00:00:00.000Z"}`+"\n"+
			`{"kind":"memo","text":"second","ts":"2020-01-02T00:00:00.000Z"}`+"\n")
	r := h.mustRun("list", "--limit", "1000000000000000000000")
	if strings.Count(r.Out, "- [") != 2 {
		t.Fatalf("legacy slice unexpectedly used canonical reparse: %+v", r)
	}
}

func TestSpacesUseActualSessionDirectoriesAndPureGoOrder(t *testing.T) {
	h := setup(t)
	h.mustRun("use", "É Space")
	for _, suffix := range []string{"zeta", "ä", "é-space", "Alpha", "中文"} {
		if err := os.MkdirAll(filepath.Join(h.root, ".aios/context-db/sessions/workspace-memory--"+suffix), 0755); err != nil {
			t.Fatal(err)
		}
	}
	h.write(".aios/context-db/sessions/workspace-memory--not-a-directory", "")
	r := h.mustRun("space", "list")
	if strings.Contains(r.Out, "not-a-directory") {
		t.Fatalf("non-directory included in space list: %+v", r)
	}
	wantLines := []string{"  Alpha", "  zeta", "  ä", "* é-space", "  中文"}
	gotLines := strings.Split(strings.TrimRight(r.Out, "\r\n"), "\n")
	requireEqual(t, gotLines, wantLines)

	// Canonical memo events alone do not invent a legacy space.
	h.write(".aios/memo/split/events/not-a-space/000000000001.json", `{"kind":"memo","text":"x"}`)
	r2 := h.mustRun("space", "list")
	if strings.Contains(r2.Out, "not-a-space") {
		t.Fatalf("canonical split dir invented space: %+v", r2)
	}

	q := setup(t)
	q.write("memory/context-db/sessions/workspace-memory--legacy/meta.json", "{}")
	rq := q.mustRun("space", "list")
	if !strings.Contains(rq.Out, "  legacy") {
		t.Fatalf("legacy memory/ root space missing: %+v", rq)
	}
}

func TestHintsThresholdPreviewThreeLimitAndNoFactLinks(t *testing.T) {
	h := setup(t)
	base := "one two three four five six seven eight nine ten"
	events := []map[string]any{}
	for i := 0; i < 5; i++ {
		events = append(events, fixture(fmt.Sprint("hint-", i), fmt.Sprintf("2026-11-%02dT00:00:00.000Z", i+1), "project_shared", "", base))
	}
	events = append(events, fixture("private-hidden", "2026-11-20T00:00:00.000Z", "agent_private", "other", base))
	fixtureEvents(h, "file", events)
	r := h.mustRun("add", base)
	if !strings.Contains(r.Out, "Hint: 3 existing fact(s)") || strings.Contains(r.Out, "private-hidden") {
		t.Fatal(r)
	}
	newRows := rows(t, filepath.Join(h.root, ".aios/memo/file/events.jsonl"))
	if _, ok := newRows[len(newRows)-1]["supersedes"]; ok {
		t.Fatal("hint wrote link")
	}
	if noHint := h.mustRun("add", base, "--no-supersede-hint"); strings.Contains(noHint.Out, "Hint:") {
		t.Fatalf("--no-supersede-hint emitted hint: %+v", noHint)
	}
	t.Setenv("AIOS_MEMO_SUPERSEDE_HINT", "0")
	if envNoHint := h.mustRun("add", base); strings.Contains(envNoHint.Out, "Hint:") {
		t.Fatalf("AIOS_MEMO_SUPERSEDE_HINT=0 emitted hint: %+v", envNoHint)
	}
	t.Setenv("AIOS_MEMO_SUPERSEDE_HINT", "")
	sup := h.mustRun("add", base, "--supersedes", "hint-0,hint-0,unknown")
	if strings.Contains(sup.Out, "Hint:") {
		t.Fatalf("explicit --supersedes emitted hint: %+v", sup)
	}
	listed := h.mustRun("list", "--include-invalid")
	if !strings.Contains(listed.Out, "hint-0") {
		t.Fatalf("expected hint-0 in --include-invalid: %+v", listed)
	}

	q := setup(t)
	q.mustRun("add", "包管理器采用pnpm，默认Node版本固定为24，CI执行统一检查。")
	cjk := q.mustRun("add", "包管理器采用pnpm，默认Node版本固定为25，CI执行统一检查。")
	if !strings.Contains(cjk.Out, "Hint: 1 existing fact(s)") {
		t.Fatalf("expected CJK supersede hint, got %+v", cjk)
	}
	q.mustRun("add", "한글中文🩷。ＡＢＣ𠀀𠀁")
	q.mustRun("add", "한글中文🩷。ＡＢＣ𠀀𠀁")
	q.mustRun("add", strings.Repeat("事实", 35))
	q.mustRun("add", strings.Repeat("事实", 35))
	q.mustRun("add", strings.Repeat("😀", 31))
	q.mustRun("add", strings.Repeat("😀", 31))

	// Isolated UTF-16 units remain distinct in mixed-script token sets.
	rawA := text16.FromUnits(append(append(text16.Units("中文事实持续使用"), 0xd800), text16.Units("尾")...))
	rawB := text16.FromUnits(append(append(text16.Units("中文事实持续使用"), 0xd801), text16.Units("尾")...))
	q.mustRun("add", rawA)
	q.mustRun("add", rawB)

	threshold := setup(t)
	fixtureEvents(threshold, "file", []map[string]any{
		fixture("at-threshold", "2026-01-01T00:00:00.000Z", "project_shared", "", "a b c d e f g h i j"),
		fixture("below-threshold", "2026-01-02T00:00:00.000Z", "project_shared", "", "a b c d e f h i j k"),
	})
	got := threshold.mustRun("add", "a b c d e f g")
	if !strings.Contains(got.Out, "at-threshold (0.70)") || strings.Contains(got.Out, "below-threshold") {
		t.Fatalf("hint threshold changed: %+v", got)
	}
}

func TestHintsScanOnlyNewestFiveHundred(t *testing.T) {
	h := setup(t)
	events := []map[string]any{fixture("outside-scan", "2020-01-01T00:00:00.000Z", "project_shared", "", "unique matching older fact")}
	for i := 0; i < 500; i++ {
		events = append(events, fixture(fmt.Sprintf("recent-%03d", i), "2026-01-01T00:00:00.000Z", "project_shared", "", fmt.Sprint("other ", i)))
	}
	fixtureEvents(h, "file", events)
	r := h.mustRun("add", "unique matching older fact")
	if strings.Contains(r.Out, "Hint:") {
		t.Fatal(r)
	}
}
