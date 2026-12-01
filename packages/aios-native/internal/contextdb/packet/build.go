package packet

import (
	"context"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/rexleimo/aios/packages/aios-native/internal/contextdb"
	"github.com/rexleimo/aios/packages/aios-native/internal/contextdb/query/value"
	"github.com/rexleimo/aios/packages/aios-native/internal/contextdb/store"
	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
)

type Output struct {
	Markdown   string `json:"markdown"`
	OutputPath string `json:"outputPath,omitempty"`
	// MarkdownUTF16 is authoritative for JSON/CLI adapters needing exact JS units.
	MarkdownUTF16 []uint16 `json:"-"`
}

func (o Output) MarshalJSON() ([]byte, error) {
	row := R{"markdown": o.Markdown}
	if o.MarkdownUTF16 != nil {
		row["markdown"] = value.Text(o.MarkdownUTF16)
	}
	if o.OutputPath != "" {
		row["outputPath"] = o.OutputPath
	}
	return text16.Marshal(row)
}
func Build(ctx context.Context, s *store.Store, input R) (Output, error) {
	if _, err := s.Ensure(ctx); err != nil {
		return Output{}, err
	}
	session, _ := input["sessionId"].(string)
	paths := s.SessionPaths(session)
	meta, err := store.ReadJSON(paths.Meta)
	if err != nil {
		return Output{}, err
	}
	summary, err := os.ReadFile(paths.Summary)
	if err != nil {
		return Output{}, err
	}
	checkpoints, err := s.ReadSessionCheckpoints(ctx, session)
	if err != nil {
		return Output{}, err
	}
	events, err := s.ReadSessionEvents(ctx, session)
	if err != nil {
		return Output{}, err
	}
	cp := value.Last(checkpoints)
	l, err := value.NewLanguage(s.LookupEnv("AIOS_ICU_LIBRARY_DIR"))
	if err != nil {
		return Output{}, err
	}
	defer l.Close()
	selected, filtered, kinds, refs := selectEvents(events, input, meta, cp, l)
	eventLimit := any(30)
	if !value.Nullish(value.Field(input, "eventLimit")) {
		eventLimit = input["eventLimit"]
	}
	strategy := tokenStrategy(input["tokenStrategy"])
	budget := float64(0)
	bounded := value.Numeric(input["tokenBudget"]) && value.Finite(value.Number(input["tokenBudget"])) && value.Number(input["tokenBudget"]) > 0
	if bounded {
		budget = math.Floor(value.Number(input["tokenBudget"]))
	}
	selection := selection{events: selected}
	if bounded {
		selection = budgetEvents(selected, budget, strategy, l)
		selected = selection.events
	}
	tokens := 0
	for _, e := range selected {
		tokens += eventTokens(e, value.Units(e["text"]))
	}
	if !bounded {
		selection.rawTokens = tokens
	}
	focusParts := []string{value.String(value.Coalesce(meta["goal"], "")), value.String(value.Coalesce(cp["summary"], "")), value.Join(cp["nextActions"], " ")}
	eventFocus := []string{}
	for _, e := range selected {
		eventFocus = append(eventFocus, value.String(value.Field(e, "kind"))+" "+value.Inline(e["text"]).String())
	}
	focusParts = append(focusParts, strings.Join(eventFocus, " "))
	focus := value.TrimString(strings.Join(focusParts, " "))
	related := []R{}
	if input["recallStrategy"] != "tail" && focus != "" {
		err = s.WithSidecarRead(ctx, func(index contextdb.Index) error {
			var e error
			project, _ := meta["project"].(string)
			related, e = index.SearchCheckpoints(ctx, contextdb.SearchOptions{Project: project, SessionID: session, Query: focus, Limit: 5})
			return e
		})
		if err != nil {
			return Output{}, err
		}
	}
	relatedLines := []value.Text{}
	for _, row := range related {
		if value.Numeric(cp["seq"]) && value.Numeric(row["seq"]) && value.Number(cp["seq"]) == value.Number(row["seq"]) {
			continue
		}
		if len(relatedLines) >= 3 {
			break
		}
		next := value.Join(row["nextActions"], "; ")
		if len(value.List(row["nextActions"])) == 0 {
			next = "(none)"
		}
		failure := ""
		if v := value.Object(row["telemetry"])["failureCategory"]; value.Truth(v) {
			failure = " failure=" + value.String(v)
		}
		relatedLines = append(relatedLines, value.Concat(fmt.Sprintf("%d. [%s] (%s) checkpoint/%s%s: ", len(relatedLines)+1, value.String(value.Field(row, "ts")), value.String(value.Field(row, "checkpointId")), value.String(value.Field(row, "status")), failure), value.Inline(row["summary"]), " | next=", next))
	}
	relatedBlock := value.Units("1. (none)")
	if len(relatedLines) > 0 {
		relatedBlock = value.Lines(relatedLines)
	}
	kindLabel, refLabel := "(all)", "(all)"
	if len(kinds) > 0 {
		kindLabel = strings.Join(kinds, ",")
	}
	if len(refs) > 0 {
		refLabel = strings.Join(refs, ",")
	}
	window := fmt.Sprintf("- Event Window: selected=%d filtered=%d cap=%s tokenBudget=unbounded tokenUsed=%d", len(selected), len(filtered), value.String(eventLimit), tokens)
	if bounded {
		window = fmt.Sprintf("- Event Window: selected=%d filtered=%d cap=%s tokenBudget=%s tokenUsed=%d strategy=%s rawTokenUsed=%d compressed=%d dropped=%d truncated=%d", len(selected), len(filtered), value.String(eventLimit), text16.FiniteNumberString(budget), tokens, strategy, selection.rawTokens, selection.compressed, selection.dropped, selection.truncated)
	}
	offload, err := offloadBlock(s, session)
	if err != nil {
		return Output{}, err
	}
	lines := []value.Text{}
	add := func(parts ...any) {
		for _, part := range parts {
			lines = append(lines, value.Units(part))
		}
	}
	add("# ContextDB Report", "", "- Generated: "+s.Now().UTC().Format("2006-01-02T15:04:05.000Z"))
	for _, pair := range [][2]string{{"sessionId", "Session"}, {"agent", "Agent"}, {"project", "Project"}, {"goal", "Goal"}, {"status", "Status"}} {
		add("- " + pair[1] + ": " + value.String(value.Field(meta, pair[0])))
	}
	add("- Event Filters: kinds="+kindLabel+" refs="+refLabel, window, "", "## Session Summary", value.Units(text16.DecodeUTF8(summary)).Trim(), "", "## Continuity", continuityBlock(s, paths.ContinuityJSON), "", "## Latest Checkpoint", checkpointBlock(cp, l), "", "## Related Checkpoints", relatedBlock, "", "## Event Log", eventBlock(selected, session), "", "## Offload References", offload, "")
	markdown := value.Lines(lines)
	output := Output{Markdown: markdown.String(), MarkdownUTF16: markdown}
	if l.Err() != nil {
		return Output{}, l.Err()
	}
	if err := ctx.Err(); err != nil {
		return Output{}, err
	}
	if value.Truth(input["outputPath"]) {
		path := value.String(input["outputPath"])
		if !filepath.IsAbs(path) {
			path = filepath.Join(s.WorkspaceRoot, path)
		}
		output.OutputPath = path
		if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
			return Output{}, err
		}
		file, err := os.CreateTemp(filepath.Dir(path), ".context-packet-*.tmp")
		if err != nil {
			return Output{}, err
		}
		defer os.Remove(file.Name())
		_, writeErr := file.WriteString(text16.UTF8(output.Markdown))
		closeErr := file.Close()
		if writeErr != nil {
			return Output{}, writeErr
		}
		if closeErr != nil {
			return Output{}, closeErr
		}
		if err := os.Rename(file.Name(), path); err != nil {
			return Output{}, err
		}
	}
	return output, nil
}
