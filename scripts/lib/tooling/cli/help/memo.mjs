function normalizeMemoHelpPath(argv = []) {
  const path = [];
  for (const raw of argv) {
    const token = String(raw || '').trim().toLowerCase();
    if (!token || token === '--' || token === '-h' || token === '--help' || token === 'help') {
      continue;
    }
    if (token.startsWith('-')) {
      continue;
    }
    path.push(token);
  }
  return path;
}

function getMemoStorageHelpText(path = []) {
  const subcommand = path[1] || '';

  switch (subcommand) {
    case 'status':
      return `Usage:
  aios memo storage status

Show active memo storage status and supported storage backends.
`;
    case 'use':
      return `Usage:
  aios memo storage use <split|file>

Switch active memo storage to split or file.
`;
    case 'rebuild':
      return `Usage:
  aios memo storage rebuild

Run a full rebuild of derived memo query files without rewriting canonical memo records.
`;
    case 'doctor':
      return `Usage:
  aios memo storage doctor [--repair-stale-locks]

Check memo storage health and report repair guidance.
`;
    case 'repair-locks':
      return `Usage:
  aios memo storage repair-locks

Quarantine memo locks whose recorded owners are confirmed dead. Live or malformed locks remain untouched.
`;
    default:
      return `Usage:
  aios memo storage <subcommand> [options]

Subcommands:
  status          Show active memo storage status
  use split       Switch active memo storage to split files
  use file        Switch active memo storage to append-only file
  rebuild         Run a full rebuild of derived query files
  doctor          Check memo storage health
  repair-locks    Quarantine stale memo locks after a dead-owner check
`;
  }
}

export function getMemoHelpText(argv = []) {
  const path = normalizeMemoHelpPath(argv);
  if (path[0] === 'storage') {
    return getMemoStorageHelpText(path);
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
`;
}
