## AIOS Native Codex Layer

- Prefer repo-local `.codex/skills` and `.codex/agents`.
- Codex native skill discovery is sufficient; use no SessionStart bootstrap or fixed global skill chain.
- Native sync writes `.codex/hooks.json` with four `aios client-hook codex` entries. Check Project in `/hooks` for loading and user trust before relying on automatic recall, tool checks and Stop verification.
- Let the shared workflow policy choose `direct`, `guarded`, or `planned`, then keep work grounded in the AIOS runtime and verification flow.
