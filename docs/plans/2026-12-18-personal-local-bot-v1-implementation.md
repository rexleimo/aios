# Personal Local Bot V1 — First Slice Implementation Record

Date: 2026-12-18
Work item: `personal-local-bot-v1`
Rex activation: `f45d67aa-cf34-4c69-b2b8-94718a5708ad` (TDD GREEN)

## Scope implemented in this bounded change

This slice implements the first verifiable local bot path described by
`docs/plans/2026-12-18-personal-local-bot-v1.md` and the test contract
`docs/plans/2026-12-18-personal-local-bot-test-contract.md`.

### Added files

- `scripts/aios-bot.mjs`
  - Local CLI entry: `start`, `status`, `stop`.
  - Starts the loopback HTTP service only on the requested host (tests use `127.0.0.1`), writes the local PID file, prints the token-protected URL, and supports graceful shutdown.
  - Status checks the PID and local `/health`; stop terminates only the recorded local bot process.
- `scripts/lib/bot/store.mjs`
  - Local JSON state under the configured state directory.
  - Atomic state writes, separation of provider secret material into mode-`0600` `secrets.json`, token file, and redaction of known secret values from persisted state.
  - Conversation append helper and local ID/time helpers.
- `scripts/lib/bot/model.mjs`
  - OpenAI-compatible `/chat/completions` URL normalization and provider verification request.
  - Streaming SSE request and parser for OpenAI-compatible delta chunks.
- `scripts/lib/bot/policy.mjs`
  - Worker config sanitization, dangerous approval/sandbox bypass argument rejection, verified-worker admission checks, workspace-contained path resolution, and action allow/block decisions.
- `scripts/lib/bot/worker.mjs`
  - Verified-only task admission and isolated git worktree preparation via `prepareSoloWorktree`.
  - Subprocess worker NDJSON protocol (`progress`, `checkpoint`, `action`, `result`).
  - Action execution inside the task workspace, blocked outside-workspace actions creating `Needs you` approvals/inbox items, same-workspace approved new turn, git diff capture, journal/event recording, task-scoped memory writeback, and conversation summary writeback.
- `scripts/lib/bot/triggers.mjs`
  - User-created reminder triggers, due-time firing into the persistent inbox, and enable/disable patching.
- `scripts/lib/bot/service.mjs`
  - Loopback HTTP server with token authentication on page and `/api/*` routes.
  - Local onboarding/connectivity verification, streaming chat proxy, memory CRUD/export, task creation/status/approval, inbox listing/read, and trigger endpoints.
  - Best-effort desktop notification seam (disabled during Node test runs and injectable).
- `scripts/lib/bot/ui.mjs`
  - Minimal token-protected local chat page titled `AIOS Bot`.
- `scripts/tests/bot/bot-first-slice.test.mjs`
  - Public-entry integration tests covering auth/onboarding/streaming chat/state persistence and stop/status, verified worker isolation plus `Needs you` approval flow and memory writeback, and user-created reminder trigger/inbox behavior.

## Verification observed

- Focused test command: `node --test scripts/tests/bot/bot-first-slice.test.mjs`
- Execution receipt: `receipt:21c84a53-047d-4292-a728-0f3582047d8a`
- Result: exit code 0; 3 tests passed, 0 failed.

## Known boundaries not implemented in this slice

- Plugin runtime/trust/distribution mechanics from ADR 0017 (Git/npm/tarball/local-dir installation, static catalog, broker/seccomp backend enforcement, LiteBox Linux-only boundary) are not part of this first local slice.
- Real coding-client adapters are not auto-admitted as workers; fixture workers with `verified: true` and a declared host permission seam are used by tests and are not claims of real Claude/Codex admission or OS sandbox isolation.
- Proactive triggers beyond user-created due reminders and desktop-notification failure fallback/persistence are left for the subsequent vertical slices and are not claimed verified here.
