package cli

const usage = `Filesystem Context DB CLI

Usage:
  contextdb init [--workspace <path>]
  contextdb session:new --agent <name> --project <name> --goal <text> [--tags a,b]
  contextdb session:latest --agent <name> [--project <name>]
  contextdb event:add --session <id> --role <user|assistant|tool|system> (--text <text> | --text-file <path>) [--kind <kind>] [--refs a,b] [--turn-id <id>] [--parent-turn-id <id>] [--turn-type main|side|system-maintenance|verification] [--environment <label>] [--work-item-refs a,b] [--next-state-refs a,b] [--hindsight-status pending|evaluated|na|failed] [--outcome success|correction|retry-needed|ambiguous|unknown]
  contextdb checkpoint --session <id> --summary <text> [--status running|blocked|done] [--next a|b] [--artifacts a|b] [--verify-result unknown|passed|failed|partial] [--retry-count n] [--failure-category <label>] [--elapsed-ms n] [--cost-usd n]
  contextdb context:pack --session <id> [--limit 30] [--token-budget 1200] [--token-strategy legacy|balanced|aggressive] [--recall smart|tail] [--kinds prompt,response,error] [--refs a,b] [--no-dedupe] [--out .aios/context-db/exports/<id>.md] [--include-transcripts] [--stdout]
  contextdb search [--query <text>] [--project <name>] [--session <id>] [--scope events|checkpoints|all] [--role <role>] [--kinds a,b] [--refs a,b] [--statuses running,blocked,done] [--limit 20] [--semantic] [--explain]
  contextdb recall:sessions [--query <text>] [--project <name>] [--session <id>] [--exclude-session <id>] [--limit 3] [--highlight-limit 3] [--explain-score]
  contextdb genealogy [--project <name>] [--session <id>] [--limit 40] [--include-events] [--events-per-session 20] [--json]
  contextdb genealogy:serve [--project <name>] [--workspace <path>] [--assets-root <path>] [--port 3210] [--no-open] [--smoke]
  contextdb hygiene:status [--workspace <path>]
  contextdb hygiene:prune-noise [--workspace <path>] [--dry-run]
  contextdb hygiene:compact [--workspace <path>] [--dry-run]
  contextdb timeline [--project <name> | --session <id>] [--limit 50]
  contextdb event:get --id <sessionId>#<seq>
  contextdb index:sync [--workspace <path>] [--force] [--stats] [--jsonl-out <path>]
  contextdb index:rebuild [--workspace <path>]
  contextdb handoff:write --session <id> [--from-session <id>] [--agent-type <type>] [--role <role>] [--intent <text>] [--progress <text>] [--next a,b] [--blockers a,b] [--touched-files a,b] [--receiving-cwd <path>] [--schema-version 3] [--base-revision <rev>] [--context-revision <rev>] [--packet-ref <ref>] [--receipt-ref <ref>] [--verification-refs a,b]
  contextdb handoff:read --session <id>
  contextdb handoff:claim --session <handoffId> --receiving-session <id> [--receiving-cwd <path>]
  contextdb handoff:claim-latest --receiving-session <id> [--receiving-cwd <path>]
  contextdb handoff:supersede --session <id> [--by <sessionId>]
  contextdb transcripts:sync [--workspace <path>] [--source <client>=<path>,...] [--rebuild] [--max-bytes n]
  contextdb transcripts:query [--workspace <path>] [--client <client>] [--session <id>] [--query <text>] [--limit n]
  contextdb transcripts:losses [--workspace <path>]
  contextdb context:reload --session <id> [--workspace <path>]
`
