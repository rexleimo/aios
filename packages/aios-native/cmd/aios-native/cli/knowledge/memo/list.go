package memo

import (
	"fmt"
	"strings"

	"github.com/rexleimo/aios/packages/aios-native/internal/contextdb/query/value"
	"github.com/rexleimo/aios/packages/aios-native/internal/memory/recall"
	"github.com/rexleimo/aios/packages/aios-native/internal/memory/store"
)

func (c *command) list(argv []string) error {
	positionals, f, err := c.splitFlags(argv)
	if err != nil {
		return err
	}
	if len(positionals) == 0 || positionals[0] != "list" {
		return usage("Usage: memo list [--limit N] [--as-of ISO] [--include-invalid]")
	}
	storage, err := c.storage()
	if err != nil {
		return err
	}
	rows, err := recall.ListMemoEvents(c.ctx, c.s, storage, recall.Options{Space: c.space, Limit: f.limit, Scope: f.scope, Agent: resolveAgent(f), AsOf: f.asOf, IncludeInvalid: f.includeInvalid})
	if err != nil {
		return err
	}
	if len(rows) == 0 {
		rows, err = c.legacyRows(f.legacyLimit)
		if err != nil {
			return err
		}
	}
	if len(rows) == 0 {
		c.log("(none)")
		return nil
	}
	for _, row := range rows {
		c.log(renderRow(row))
	}
	return nil
}

func renderRow(row store.Event) string {
	ts, id, text := "", "", ""
	if value.Truth(row["ts"]) {
		ts = value.String(row["ts"])
	}
	if value.Truth(row["eventId"]) {
		id = " (" + value.String(row["eventId"]) + ")"
	}
	if value.Truth(row["text"]) {
		text = strings.Join(strings.FieldsFunc(value.String(row["text"]), whitespace), " ")
	}
	refs := []string{}
	if list, ok := row["refs"].([]string); ok {
		for _, ref := range list {
			if trim(ref) != "" {
				refs = append(refs, "#"+trim(ref))
			}
		}
	}
	if list, ok := row["refs"].([]any); ok {
		for _, ref := range list {
			if v := trim(value.String(value.Or(ref, ""))); v != "" {
				refs = append(refs, "#"+v)
			}
		}
	}
	if len(refs) > 12 {
		refs = refs[:12]
	}
	label := ""
	if len(refs) > 0 {
		label = " " + strings.Join(refs, " ")
	}
	return fmt.Sprintf("- [%s]%s%s: %s", ts, id, label, text)
}
