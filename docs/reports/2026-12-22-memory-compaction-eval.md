# Cold-memory compaction evaluation (v10.4.0)

- Date: 2026-12-22 (fresh rerun after final native build `2026-12-22T07:58:17Z`, reports generated `08:02:09Z` / `08:07:02Z` / `08:10:36Z`)
- Harness: `packages/aios-native/cmd/memory-longmemeval` (`--compact-cold --compact-scope <scope>`) using `aging.ConfigFor` + `aging.Score` relative to each question's date; cold unprotected sessions are replaced with `aging.Compact(text).Text`.
- Base comparator: `docs/reports/2026-12-22-longmemeval-s-v10.3-stopword-damping.json` (generated `2026-12-22T08:02:09.888Z`; hit@5 96.60%, recall-all@5 84.04%, p95 61.713ms).

## Results

| Run | Generated at | Compacted sessions | hit@5 | recall-all@5 | Delta hit | Delta recall-all |
|---|---|---:|---:|---:|---:|---:|
| No compaction (v10.3 base) | `2026-12-22T08:02:09.888Z` | 0 | 96.60% (454/470) | 84.04% (395/470) | — | — |
| Cold compaction, `project_shared` | `2026-12-22T08:07:02.308Z` | 0 | 96.60% (454/470) | 84.04% (395/470) | 0.00pp | 0.00pp |
| Cold compaction, `agent_ephemeral` | `2026-12-22T08:10:36.803Z` | 49 | 96.60% (454/470) | 83.83% (394/470) | 0.00pp | -0.21pp |

- `project_shared` half-life is 180 days; oldest LongMemEval-S haystack session is 312 days old relative to question date, cold threshold requires >~778 days, so no session is cold and recall loss is 0.00pp.
- Under aggressive `agent_ephemeral` (60-day half-life), 49 sessions are cold and compacted. hit@5 is unchanged; recall-all@5 loses 1 of 470 questions (`50635ada`), loss 0.21pp < 1pp gate.
- Reports: `docs/reports/2026-12-22-longmemeval-s-v10.4-compact-cold.{json,md}`, `docs/reports/2026-12-22-longmemeval-s-v10.4-compact-cold-ephemeral.{json,md}`.
- Restore parity covered by `TestCompactDryRunApplyScopeAndRestoreDigest` in `packages/aios-native/cmd/aios-native/cli/knowledge/tests/memo/compact_test.go` (CLI `memo compact` / `memo restore`: restored event SHA-256 matches original; pinned/handoff protected; dry-run default).
