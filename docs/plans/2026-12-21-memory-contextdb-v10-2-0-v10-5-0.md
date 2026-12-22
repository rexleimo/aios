# Memory & ContextDB v10.2.0-v10.5.0

> AIOS Planning Contract (schema v3)
> created: 2026-12-21T12:46:52.510Z
> client: claude
> source: aios plan start
> route: implement

## Objective

Deliver the full `docs/plans/2026-12-21-memory-v10.2-v10.5-requirements.md` roadmap: v10.2.0 ingress trust/sanitization, v10.3.0 query-scoped recall and derived index, v10.4.0 tiers/aging/compaction, and v10.5.0 claim-once handoff, transcript projections, hooks, and lossless init configuration. Verify each version's hard gate on the final tree and close all review findings before marking done.

## Route skills

1. `rex-requirements`
2. `rex-planning`
3. `rex-implement`
4. `rex-code-review`
5. `rex-refactor-hardening`

## Tasks

- [x] **t1-baseline-eval**: Deliver LongMemEval-S harness, baseline reports, and offline dataset cache under `.aios/benchmarks/longmemeval/<revision>/`. — _Reports contain hit@5, recall-all@5, p95, and per-question receipts._
- [x] **t2-trust-sanitize**: Implement `SanitizeIngress`, immutable `TrustClass`, least-trusted propagation, redaction receipts, and trust-weight gate evaluation. — _Go sanitizer is sole ingress owner; redaction receipt additive; trust weight remains default off after failed recall gate._
- [x] **t3-query-fts-derived**: Implement query-scoped feedback, FTS5 stopword/phrase hardening, rebuildable `.aios/memo/.derived/index.sqlite` schema v4, and `Embedder`/`Reranker` adapters with opt-in production recall wiring. — _10k search p95 < 50ms; 100 searches leave git status unchanged; default ordering unchanged when reranker env unset; integration test proves `AIOS_MEMO_RERANKER` reorders and is opt-in._
- [x] **t4-tiers-aging-compact**: Implement L0/L1/L2 two-pass tiers, access-weighted aging shadow diagnostic, removal of `AGENT_PRIVATE_TTL_DAYS = 30`, and opt-in cold compaction with lossless restore. — _Aging report contains real derived access stats and warm/cold samples with zero demotions of protected/high-access events; compaction recall loss < 1%._
- [x] **t5-handoff-transcripts-hooks**: Implement claim-once handoff CAS/state machine, four-client local transcript projections, auto-reanchor, explicit `aios context reload`, and lossless `aios init --all` config writers. — _Concurrent claim yields one winner; hooks auto-claim once; transcript losses explicit; two isolated `init --all` runs produce 0-byte diff._
- [x] **t6-review-p0-p1**: Fix the P0/P1 code-review round (secrets redaction, derived index >64 filtering, local projections/scoping/sanitization, file-line budget, compaction/tier/handoff/reanchor/JSONC/report issues) with focused tests. — _Each finding has a regression test and targeted suites pass._
- [x] **t7-reranker-wiring**: Wire `ResolveRerankerWithEnv` into production `Search`/`memoRowsQuery` behind `AIOS_MEMO_RERANKER`, keeping default off and default ordering stable; add integration test. — _Env unset preserves order with zero calls; env set reorders and calls reranker once; invalid config fails validation._
- [x] **t8-final-review**: Close the final acceptance audit: rerun all stale artifacts on final code, record A/B per-segment results, replace hollow aging shadow evidence, audit JS thin shells, update plan/ledger, clean temporary environments, and rerun the full hard gate sequence. — _All reports and final gates postdate the last source change; acceptance report lists exact evidence._
- [x] **t-final-review**: Final t-final-review closure. — _Reviews complete, no unresolved findings, evidence recorded in `docs/reports/2026-12-22-memory-v10.5-acceptance.md`, status done._

## Progress

- status: done
- 9/9 tasks done.

## Decision Log

- Scope covers all 12 roadmap work items (v10.2–v10.5); no scope reduction.
- Final source change (`2026-12-22T07:58:17Z` native build) consolidated small Go source files and test files to satisfy `directoryEntries` without baselines while preserving test discovery; all measured artifacts were regenerated after it.
- Trust weight 0.85 stays default off because recall-all gate did not reach +1pp.
- Derived index schema v4 keeps filtered search exact; bounded FTS top-limit prefilter with full-query fallback restores 10k p95 below 50ms; derived index is rebuildable so `synchronous(OFF)` is safe.
- Reranker is opt-in via `AIOS_MEMO_RERANKER`; unset/off/none preserves legacy ordering.
- `safety.mjs` is a thin fail-closed forwarding shell to native `sanitize --json`. `handoff.mjs` keeps JS schema v2/v3 packet compatibility (rich fields and legacy tests); the canonical hook handoff claim path delegates to native Go `handoff:claim-latest`.
- Aging shadow evidence uses a real isolated workspace with five events, five derived access records, warm/cold mix, and zero demotions of `access_count >= 2`, pinned, and handoff events.

## Review conclusions

- Nine review findings from the first review round were fixed with focused tests (see `docs/reports/2026-12-22-memory-v10.5-acceptance.md#code-review-fixes`).
- The final audit found no remaining open correctness blockers; the previously hollow aging evidence and stale artifacts were regenerated after the last source change.
- Residual risk documented: JS `handoff.mjs` is retained for schema v2/v3 compatibility and legacy tests; native hook claim remains the production claim boundary.

## Acceptance

- `docs/reports/2026-12-22-longmemeval-s-v10.3-stopword-damping.{json,md}` fresh on final code (generatedAt `2026-12-22T08:02:09.888Z`, scope disclaimer retained): hit@5 96.60% (454/470), recall-all@5 84.04% (395/470), p95 61.713ms.
- `docs/reports/2026-12-22-longmemeval-s-v10.4-compact-cold*.{json,md}` fresh: project_shared (`08:07:02.308Z`) 0 compaction / 0.00pp loss; agent_ephemeral (`08:10:36.803Z`) 49 compacted / recall-all 83.83% / 0.21pp recall loss (< 1%).
- `docs/reports/2026-12-22-memory-scale-10k.json` fresh (measuredAt `2026-12-22T08:12:35.704Z`): CLI p95 31.808ms (< 50ms), in-process (`./internal/memory/parity/recall`) p95 16.00ms; 100 repo searches completed `2026-12-22T08:12:49Z` leave `git status --porcelain` byte-identical (diff exit 0, SHA-256 `29efdd56e904b1e48a57dbc979d729ef23b7392d31299f2a92b8d5739518b4b5`).
- `docs/reports/2026-12-22-memory-aging-shadow.{md,json}` fresh real sample (evaluatedAt `2026-12-22T08:13:04Z`): 5 events, 5 access stats (`access_count` 0/3/0/0/1), warm 4 / cold 1, access>=2/pinned/handoff demoted 0, only cold orphan demoted, gatePassed true.
- `docs/reports/2026-12-22-memory-v10.5-acceptance.md`: full evidence list including init isolation, A/B segments, reranker integration, thin-shell boundaries, consolidation/test-discovery note, and final gate outputs.

## Verification evidence

- command: `.aios/init-final6-run1.log` / `init-final6-run2.log` / `init-final6-diff.txt` / `init-final6-manifest{1,2}.json` — two isolated `aios init --all` runs (completed `2026-12-22T08:16:41Z` / `08:16:54Z`), workspace + fake home 1169 files each, 0 added/removed/changed bytes, mcp-migrate 13 created+2 updated then 15 unchanged, errors=0.
- test: `node scripts/benchmarks/memory-longmemeval/run.mjs --mode v10.3-stopword-damping` — generated `2026-12-22T08:02:09.888Z`, total 470, hit@5 0.966, recall-all@5 0.8404, p95 61.713ms.
- test: `memory-longmemeval.exe --compact-cold --compact-scope agent_ephemeral` — generated `2026-12-22T08:10:36.803Z`, 49 compacted, hit@5 0.966, recall-all@5 0.8383 (loss 0.21pp < 1%); `project_shared` `08:07:02.308Z`, 0 compacted, 0.00pp loss.
- test: `AIOS_SCALE_TEST=1 GOMAXPROCS=2 go test -p 1 -count=1 -run TestMemoSearchTenThousandLatency -v ./internal/memory/parity/recall` — `10k warm build=655.11ms p95=16.00ms mean=14.89ms`; CLI p95 31.808ms; 100 searches dirty-tree diff exit 0, SHA-256 equal (`29efdd56...`).
- test: `node scripts/memo-ab-eval.mjs --json` (regenerated `2026-12-22T08:12:12Z`, `.aios/memo-ab-eval-final.json`) — temporal-auto no segment top1 regression vs baseline; reword/cjk stale improved, flip/ranked-stale equal; autoProposals 3.
- test: ordered final gates after last code change (`2026-12-22T08:27:44Z`–`09:50:48Z`): `npm run build:native` exit 0 (binary SHA-256 `7508189b56f8d3ce96680820a243d3955a85da596e79a6397ca9b48c7a2ce6ae`); `npm run test:native` 345/345 pass, elapsed 139306ms; `npm run test:contextdb` 59/59 pass; `node scripts/aios-standards.mjs --root . --rule directoryEntries` exit 0 (`measured=1301 overBudget=45 exempt=27 baseline=18 blocking=0 budget=8`); `npm run test:scripts` exit 0 (`tests 4443`, `pass 4430`, `fail 0`, `skipped 13`, `files=396`, `concurrency=1` temporary with manifest restored to 4, `elapsed_ms=1726222`, `temp_sandbox=removed`). Stable Go env was `GOCACHE=E:/coding/harness-cli/.aios/final-go-build-cache` + `GOMODCACHE=C:/Users/Administrator/go/pkg/mod` + `GOPROXY=off`; failed attempts and transient browser contention are recorded in the acceptance report.
- path: `docs/reports/2026-12-22-memory-v10.5-acceptance.md` — final acceptance evidence report.

## Status

- status: done — all roadmap work items, review fixes, final audit, cleanup, and fresh hard-gate reruns completed on 2026-12-22. No push performed.
