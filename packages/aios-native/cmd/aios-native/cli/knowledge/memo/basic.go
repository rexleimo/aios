package memo

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/rexleimo/aios/packages/aios-native/cmd/aios-native/cli/knowledge/memo/subcmd"
	"github.com/rexleimo/aios/packages/aios-native/internal/memory/recall"
	"github.com/rexleimo/aios/packages/aios-native/internal/memory/store"
	"github.com/rexleimo/aios/packages/aios-native/internal/memory/store/maintenance"
	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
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
	rows, err := recall.ListMemoEvents(c.ctx, c.s, storage, recall.Options{
		Space:          c.space,
		Limit:          f.limit,
		Scope:          f.scope,
		Agent:          resolveAgent(f),
		AsOf:           f.asOf,
		IncludeInvalid: f.includeInvalid,
	})
	if err != nil {
		return err
	}
	if len(rows) == 0 {
		rows, err = c.legacyRows(f.legacyLimit)
		if err != nil {
			return err
		}
	}
	if f.json {
		raw, err := text16.MarshalIndent(rows, "", "  ")
		if err != nil {
			return err
		}
		c.log(string(raw))
		return nil
	}
	if len(rows) == 0 {
		c.log("(none)")
		return nil
	}
	for _, row := range rows {
		c.log(subcmd.RenderMemoRow(row, "full"))
	}
	return nil
}

func (c *command) pin(argv []string) error {
	if len(argv) < 2 || argv[1] == "" {
		return usage("Usage: memo pin <show|set|add|status> ...")
	}
	action := text16.RootLower(argv[1])
	if action == "show" || action == "status" {
		storage, err := c.storage()
		if err != nil {
			return err
		}
		content, err := c.s.ReadPinned(storage, c.space)
		if err != nil {
			return err
		}
		if trim(content) == "" {
			content, err = readText(filepath.Join(c.legacyDir(c.space), "pinned.md"))
			if err != nil {
				return err
			}
		}
		if action == "show" {
			if trim(content) == "" {
				c.log("(none)")
				return nil
			}
			if store.LengthUTF16(content) > 12000 {
				content = store.SliceUTF16(content, 0, 12000) + "\n[truncated]"
			}
			c.log(trimEnd(content))
			return nil
		}
		r := store.RenderPinned(content, c.pinnedMax)
		line := fmt.Sprintf("pinned %s: %d/%d chars, remaining %d", c.space, r.Chars, r.MaxChars, r.Remaining)
		if r.Truncated {
			line += ", truncated"
		}
		c.log(line)
		if r.EntriesDropped > 0 {
			c.log(fmt.Sprintf("  lane holds %d chars / %d entries; %d are outside the served window", store.LengthUTF16(store.NormalizePinnedContent(content)), r.EntriesTotal, r.EntriesDropped))
			c.log(`  to trim the lane: memo pin set "<curated text>" (replaces the lane) or raise WORKSPACE_MEMORY_PINNED_MAX_CHARS`)
		}
		return nil
	}
	text := trim(strings.Join(argv[2:], " "))
	if text == "" {
		return usage("pin set/add requires text")
	}
	if err := safe(text, "pinned workspace memory"); err != nil {
		return err
	}
	storage, err := c.storage()
	if err != nil {
		return err
	}
	if action != "set" && action != "add" {
		return usage("Unknown pin action: " + argv[1])
	}
	if action == "add" {
		existing, err := c.s.ReadPinned(storage, c.space)
		if err != nil {
			return err
		}
		if existing = trimEnd(existing); existing != "" {
			text = existing + "\n\n" + text
		}
	}
	if err := capacity(text, c.pinnedMax, "pinned workspace memory"); err != nil {
		return err
	}
	if _, err := c.s.WritePinned(c.ctx, store.PinnedOptions{Storage: storage, Space: c.space, Content: text}); err != nil {
		return err
	}
	if err := c.mirrorPinned(text); err != nil {
		return err
	}
	if action == "set" {
		c.log("Pinned memory updated.")
	} else {
		c.log("Pinned memory appended.")
	}
	return nil
}

func (c *command) checkpoint(argv []string) error {
	text := trim(strings.Join(argv[1:], " "))
	if text == "" {
		return usage(`Usage: memo checkpoint "<durable takeaway>"`)
	}
	entry := "[checkpoint] " + text
	if _, err := c.s.AppendPinned(c.ctx, store.PinnedOptions{Content: entry}); err != nil {
		return err
	}
	content, err := c.s.ReadPinned("", "")
	if err != nil {
		return err
	}
	r := store.PinnedServeReceipt(content, c.pinnedMax)
	status := "written but NOT served"
	if r.Served {
		status = "pinned and served"
	}
	c.log("Checkpoint " + status + ": " + store.SliceUTF16(entry, 0, 60))
	line := fmt.Sprintf("  pinned window %d/%d chars | %d/%d entries served", r.Chars, r.MaxChars, r.EntriesIncluded, r.EntriesTotal)
	if r.EntriesDropped > 0 {
		line += fmt.Sprintf(" | %d older entries not injected", r.EntriesDropped)
	}
	c.log(line)
	if !r.Served {
		c.log("  WARN: this checkpoint does not fit the served window, so it will not be injected. Shorten it, raise WORKSPACE_MEMORY_PINNED_MAX_CHARS, or trim the lane.")
	}
	return nil
}

func (c *command) storageCommand(argv []string) error {
	action := "status"
	if len(argv) > 1 && argv[1] != "" {
		action = text16.RootLower(argv[1])
	}
	rest := []string{}
	if len(argv) > 2 {
		rest = argv[2:]
	}
	if action == "use" {
		target := text16.RootLower(trim(strings.Join(rest, " ")))
		if target == "" {
			return usage("Usage: memo storage use <split|file>")
		}
		result, err := maintenance.Use(c.ctx, c.s, target)
		if err != nil {
			return err
		}
		status, err := maintenance.Status(c.ctx, c.s)
		if err != nil {
			return err
		}
		c.log("Active memo storage: " + status.Active)
		c.log("Migrated records: " + text16.FiniteNumberString(float64(result.Migrated.Events)))
		c.log("Migrated pinned files: " + text16.FiniteNumberString(float64(result.Migrated.Pinned)))
		c.log("Migration source: " + result.Migrated.Source)
		c.log("Rebuilt records: " + text16.FiniteNumberString(float64(result.Manifest.Records)))
		return nil
	}
	if action != "status" && action != "rebuild" && action != "doctor" && action != "repair-locks" {
		secondary := ""
		if len(argv) > 1 {
			secondary = argv[1]
		}
		return usage("Unknown memo storage action: " + secondary)
	}
	status, err := maintenance.Status(c.ctx, c.s)
	if err != nil {
		return err
	}
	if action == "status" {
		c.log("Memo storage status")
		c.log("Active: " + status.Active)
		c.log("Supported: " + strings.Join(status.Supported, ", "))
		for _, entry := range []struct {
			name  string
			count maintenance.Count
		}{{"split", status.Available.Split}, {"file", status.Available.File}} {
			state := "missing"
			if entry.count.Exists {
				state = "exists"
			}
			c.log("- " + entry.name + ": " + state + " records=" + text16.FiniteNumberString(float64(entry.count.Records)))
		}
		return nil
	}
	if action == "rebuild" {
		result, err := maintenance.Rebuild(c.ctx, c.s, status.Active)
		if err != nil {
			return err
		}
		c.log("Full rebuild complete: " + status.Active)
		c.log("Records: " + text16.FiniteNumberString(float64(result.Records)))
		return nil
	}
	report, err := maintenance.Doctor(c.ctx, c.s, maintenance.DoctorOptions{
		Storage:          status.Active,
		RepairStaleLocks: action == "repair-locks" || contains(rest, "--repair-stale-locks"),
	})
	if err != nil {
		return err
	}
	state := "ok"
	if !report.OK {
		state = "error"
	}
	c.log("Memo storage doctor: " + state)
	for _, check := range report.Checks {
		line := "- " + check.ID + ": " + check.Status
		if check.Detail != "" {
			line += " - " + check.Detail
		}
		c.log(line)
	}
	if !report.OK {
		return &Error{}
	}
	return nil
}
