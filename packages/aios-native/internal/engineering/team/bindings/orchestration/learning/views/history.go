package views

import (
	"context"
	"errors"
	"math"

	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/team/application"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/team/operations/reporting/history"
	j "github.com/rexleimo/aios/packages/aios-native/internal/interception/jsonvalue"
	"github.com/rexleimo/aios/packages/aios-native/internal/memory/store/dates"
)

func (o *Operations) History(ctx context.Context, raw j.Value) (application.OperationResult, error) {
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
	selected := []j.Value{}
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
	records := []j.Value{}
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
	rows := j.Arr(records...)
	prefixes := j.Value{Kind: j.Null}
	if len(options.Prefixes) > 0 {
		prefixes = j.Arr()
		for _, prefix := range options.Prefixes {
			prefixes.Items = append(prefixes.Items, j.Str(prefix))
		}
	}
	report := j.Obj(j.Field("schemaVersion", j.Num(1)), j.Field("generatedAt", j.Str(o.clock().UTC().Format("2006-01-02T15:04:05.000Z"))), j.Field("provider", j.Str(provider)), j.Field("agent", j.Str(agent)), j.Field("limit", j.Num(math.Max(1, options.Limit))), j.Field("fast", j.Bool(options.Fast)), j.Field("qualityFailedOnly", j.Bool(options.QualityFailedOnly)), j.Field("qualityCategory", nullable(j.Str(options.Category))), j.Field("qualityCategoryPrefix", nullable(j.Str(options.Prefix))), j.Field("qualityCategoryPrefixes", prefixes), j.Field("qualityCategoryPrefixMode", j.Str(options.PrefixMode)), j.Field("draftId", nullable(j.Str(options.Draft))), j.Field("since", nullable(j.Str(options.Since))), j.Field("status", nullable(j.Str(options.Status))), j.Field("summary", history.Summary(rows)), j.Field("records", rows))
	output := ""
	if options.JSON {
		encoded, err := j.Stringify(report, 2)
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
