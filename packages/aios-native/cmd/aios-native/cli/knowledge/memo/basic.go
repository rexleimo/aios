package memo

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/rexleimo/aios/packages/aios-native/cmd/aios-native/cli/knowledge/memo/subcmd"
	"github.com/rexleimo/aios/packages/aios-native/internal/memory/recall"
	"github.com/rexleimo/aios/packages/aios-native/internal/memory/store"
	"github.com/rexleimo/aios/packages/aios-native/internal/memory/store/maintenance"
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
		raw, err := json.MarshalIndent(rows, "", "  ")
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
	action := rootLower(argv[1])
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
		action = rootLower(argv[1])
	}
	rest := []string{}
	if len(argv) > 2 {
		rest = argv[2:]
	}
	if action == "use" {
		target := rootLower(trim(strings.Join(rest, " ")))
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
		c.log("Migrated records: " + strconv.Itoa(result.Migrated.Events))
		c.log("Migrated pinned files: " + strconv.Itoa(result.Migrated.Pinned))
		c.log("Migration source: " + result.Migrated.Source)
		c.log("Rebuilt records: " + strconv.Itoa(result.Manifest.Records))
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
			c.log("- " + entry.name + ": " + state + " records=" + strconv.Itoa(entry.count.Records))
		}
		return nil
	}
	if action == "rebuild" {
		result, err := maintenance.Rebuild(c.ctx, c.s, status.Active)
		if err != nil {
			return err
		}
		c.log("Full rebuild complete: " + status.Active)
		c.log("Records: " + strconv.Itoa(result.Records))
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

func helpText(argv []string) string {
	path := []string{}
	for _, arg := range argv {
		v := rootLower(trim(arg))
		if v != "" && v != "help" && !strings.HasPrefix(v, "-") {
			path = append(path, v)
		}
	}
	if len(path) > 0 && path[0] == "storage" {
		if len(path) > 1 {
			switch path[1] {
			case "status":
				return "Usage:\n  aios memo storage status\n\nShow active memo storage status and supported storage backends.\n"
			case "use":
				return "Usage:\n  aios memo storage use <split|file>\n\nSwitch active memo storage to split or file.\n"
			case "rebuild":
				return "Usage:\n  aios memo storage rebuild\n\nRun a full rebuild of derived memo query files without rewriting canonical memo records.\n"
			case "doctor":
				return "Usage:\n  aios memo storage doctor [--repair-stale-locks]\n\nCheck memo storage health and report repair guidance.\n"
			case "repair-locks":
				return "Usage:\n  aios memo storage repair-locks\n\nQuarantine memo locks whose recorded owners are confirmed dead. Live or malformed locks remain untouched.\n"
			}
		}
		return `Usage:
  aios memo storage <subcommand> [options]

Subcommands:
  status          Show active memo storage status
  use split       Switch active memo storage to split files
  use file        Switch active memo storage to append-only file
  rebuild         Run a full rebuild of derived query files
  doctor          Check memo storage health
  repair-locks    Quarantine stale memo locks after a dead-owner check
`
	}
	return `Usage:
  aios memo [--workspace PATH] <subcommand> [options]

Subcommands:
  use <space>                         Switch active workspace memory space
  space list                          List workspace memory spaces
  add <text> [options]                Append memo event (supports #tag)
      --kind <kind>                   Categorize entry (e.g. decision, note, fact)
      --title <title>                 Optional title prepended to body
      --body <text>                   Explicit entry body text
      --tags <t1,t2,...>              Comma-separated tags (repeatable)
      --source <source>               Optional source label
      --supersedes <id,...>           Retire the facts this entry replaces
      --valid-at <iso>                When the fact became true (defaults to now)
      --no-supersede-hint             Do not report likely earlier revisions
      --json                          Output JSON result
  list [--limit N] [--as-of ISO] [--include-invalid] [--json]
                                      List memo events in active space
  pin show                            Print pinned memory
  pin status                          Pinned usage: chars/limit/remaining
  pin set <text>                      Replace pinned memory
  pin add <text>                      Append to pinned memory
  checkpoint <text>                   Append [checkpoint] milestone entry to pinned memory
  useful <eventId,...>                Mark recalled memo(s) as adopted (recall feedback)
  persona init|show|path              Initialize/read global persona baseline
  persona set <text>                  Replace global persona baseline
  persona add <text>                  Append to global persona baseline
  user init|show|path                 Initialize/read global user profile memory
  user set <text>                     Replace global user profile memory
  user add <text>                     Append to global user profile memory
  search <query> [--limit N] [--semantic] [--level summary|full]
                                      [--as-of ISO] [--include-invalid] [--json]
                                      Search memos; summary keeps ~100 tokens per row
                                      and prints a pack footer; superseded facts are hidden by default
  compact [--apply] [--dry-run] [--scope NAME] [--json]
                                      Preview (default) or apply zero-LLM extractive
                                      compaction to cold non-pinned/non-handoff memories
  restore <eventId> [--json]          Restore the exact original event superseded by
                                      a compaction and verify its SHA-256 digest
  sanitize [--allow-empty] [--json] [--target NAME]
                                      Sanitize text from stdin via the Go ingress policy;
                                      outputs text and redactions metadata
  report [--json]                     Memory-plane report: per-space volume, invalidation,
                                      candidate backlog, feedback adoption, pinned budget
  supersede [--threshold N] [--apply] [--json]
                                      Detect facts a later entry has replaced (dry run by default)
  candidate list [--status name] [--json]
                                      List candidate metadata without body text
  candidate inspect <id> [--json]     Inspect with runtime review authority
  candidate promote <id> --reason x   Publish through authorized append-only promotion
  candidate reject <id> --reason x    Reject without publishing
  candidate expire <id> --reason x    Expire without publishing
  recall [query] [--limit N] [--highlight-limit N] [--as-of ISO] [--json]
                                      Human-readable session recall digest
  hygiene [--json] [--min-age-days N] [--archive-stale-sessions]
                                      [--rotate-events] [--max-events N]
                                      Memory hygiene: read-only survey by default; archive/rotate
                                      only run behind their explicit flags and never delete
  gui [--port N] [--project name] [--no-open] [--smoke] [--json]
                                      Serve project-local ContextDB memory genealogy graph
  storage                             Manage memo storage backend

Storage:
  aios memo storage --help
`
}
