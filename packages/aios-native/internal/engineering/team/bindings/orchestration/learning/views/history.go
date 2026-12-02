package views

import (
	"context"
	"errors"
	"math"

	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/team/application"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/team/operations/reporting/history"
	p "github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow/plan"
	"github.com/rexleimo/aios/packages/aios-native/internal/memory/store/dates"
)

func (o *Operations) History(ctx context.Context, raw p.Value) (application.OperationResult, error) {
	if err := ctx.Err(); err != nil {
		return application.OperationResult{}, err
	}
	provider, agent, err := o.provider(ctx, raw.Get("provider"))
	if err != nil {
		return application.OperationResult{}, err
	}
	if o.Context == nil {
		return application.OperationResult{}, errors.New("canonical ContextDB operations path owner unavailable")
	}
	if err = o.Context.Open(); err != nil {
		return application.OperationResult{}, err
	}
	data := o.Context.Data
	options := history.Normalize(raw)
	maximum := int(^uint(0) >> 1)
	limit := maximum
	if options.Limit < float64(maximum) {
		limit = int(options.Limit)
	}
	scan := limit
	if options.Since != "" || options.Status != "" || options.QualityFilter() || options.Draft != "" {
		if scan > maximum/8 {
			scan = maximum
		} else {
			scan *= 8
		}
	}
	sessions, err := o.Sessions(ctx, data, agent, scan)
	if err != nil {
		return application.OperationResult{}, err
	}
	selected := []p.Value{}
	since, sinceOK := dates.Parse(options.Since)
	for _, meta := range sessions {
		if options.Status != "" && text(meta.Get("status")) != options.Status {
			continue
		}
		if options.Since != "" {
			stamp := text(meta.Get("updatedAt"))
			if stamp == "" {
				stamp = text(meta.Get("createdAt"))
			}
			updated, ok := dates.Parse(stamp)
			if !sinceOK || !ok || updated.Before(since) {
				continue
			}
		}
		selected = append(selected, meta)
	}
	if !options.QualityFilter() {
		selected = selected[:min(len(selected), limit)]
	}
	records := []p.Value{}
	for _, meta := range selected {
		if err := ctx.Err(); err != nil {
			return application.OperationResult{}, err
		}
		state, err := o.dispatchSummary(ctx, data, text(meta.Get("sessionId")), provider, meta, !options.Fast)
		if err != nil {
			return application.OperationResult{}, err
		}
		record := history.Record(meta, state)
		if options.Matches(record) {
			records = append(records, record)
		}
	}
	if options.QualityFilter() || options.Draft != "" {
		records = records[:min(len(records), limit)]
	}
	rows := p.Arr(records...)
	prefixes := p.Null()
	if len(options.Prefixes) > 0 {
		prefixes = p.Arr()
		for _, prefix := range options.Prefixes {
			prefixes.Items = append(prefixes.Items, p.Str(prefix))
		}
	}
	report := p.Obj(p.Field("schemaVersion", p.Num(1)), p.Field("generatedAt", p.Str(o.clock().UTC().Format("2006-01-02T15:04:05.000Z"))), p.Field("provider", p.Str(provider)), p.Field("agent", p.Str(agent)), p.Field("limit", p.Num(math.Max(1, options.Limit))), p.Field("fast", p.Bool(options.Fast)), p.Field("qualityFailedOnly", p.Bool(options.QualityFailedOnly)), p.Field("qualityCategory", nullable(p.Str(options.Category))), p.Field("qualityCategoryPrefix", nullable(p.Str(options.Prefix))), p.Field("qualityCategoryPrefixes", prefixes), p.Field("qualityCategoryPrefixMode", p.Str(options.PrefixMode)), p.Field("draftId", nullable(p.Str(options.Draft))), p.Field("since", nullable(p.Str(options.Since))), p.Field("status", nullable(p.Str(options.Status))), p.Field("summary", history.Summary(rows)), p.Field("records", rows))
	output := ""
	if options.JSON {
		encoded, err := p.Stringify(report, 2)
		if err != nil {
			return application.OperationResult{}, err
		}
		output = string(encoded) + "\n"
	} else {
		output, err = history.Render(report)
		if err != nil {
			return application.OperationResult{}, err
		}
	}
	return application.OperationResult{ExitCode: 0, Result: report, Output: output}, nil
}
