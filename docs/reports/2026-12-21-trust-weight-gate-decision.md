# v10.2 Trust-Weight Gate Decision

- **Date**: 2026-12-21
- **Decision**: Keep `tool_result` retrieval weight **off by default** (`AIOS_TRUST_RESULT_WEIGHT_DEFAULT` unset).
- **Dataset**: `longmemeval_s_cleaned.json`, revision `98d7416c24c778c2fee6e6f3006e7a073259d48f` (470 answerable questions out of 500; 30 `_abs` excluded).
- **Baseline report**: `docs/reports/2026-12-21-longmemeval-s-baseline.json` / `.md`
- **A/B report**: `docs/reports/2026-12-21-longmemeval-s-trust-weighted.json` / `.md`

## Gate thresholds

From requirements `trust-retrieval-weight-gate`:

1. `hit@5` must not fall below baseline.
2. `recall-all@5` must improve strictly and by at least 1 percentage point.
3. Every question-type segment must not regress.
4. p95 latency increase relative to baseline must be at most 10%.

## Measured results

| Metric | Baseline | Trust-weighted (0.85) | Gate |
|---|---:|---:|---|
| hit@5 | 0.9638 (453/470) | 0.9660 (454/470) | pass |
| recall-all@5 | 0.8362 (393/470) | 0.8362 (393/470) | **fail** (no improvement, < +1pp) |
| p95 latency | 66.211 ms | 67.929 ms | pass (+2.6%) |

Per-type segments (`hit@5 / recall-all@5`):

| Type | Baseline | Trust-weighted | Segment |
|---|---|---|---|
| knowledge-update | 72 / 71 | 72 / 71 | unchanged |
| multi-session | 119 / 84 | 118 / 82 | **regressed** |
| single-session-assistant | 56 / 56 | 56 / 56 | unchanged |
| single-session-preference | 25 / 25 | 26 / 26 | improved |
| single-session-user | 63 / 63 | 63 / 63 | unchanged |
| temporal-reasoning | 118 / 94 | 119 / 95 | improved |

## Outcome

The candidate factor was evaluated with tool-tagged haystack sessions (`--tag-tool-stride`) and explicit
`--trust-weight 0.85`. Since recall-all@5 did not improve and multi-session regressed, the gate fails
and v10.2 ships with trust weighting off by default. Trust classes remain stored, immutable, propagated
via `least_trusted`, and available for explicit opt-in experiments through
`AIOS_TRUST_RESULT_WEIGHT` / `AIOS_TRUST_RESULT_WEIGHT_DEFAULT`.
