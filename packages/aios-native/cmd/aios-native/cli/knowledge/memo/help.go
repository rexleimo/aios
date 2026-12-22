package memo

import "strings"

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
