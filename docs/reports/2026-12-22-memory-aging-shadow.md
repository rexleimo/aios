# Memory aging shadow diagnostic (v10.4.0)

- Date: 2026-12-22
- Command: `./.aios/bin/memory-aging-report.exe --workspace .` (built from `packages/aios-native/cmd/memory-aging-report`)
- Workspace: repository root (read-only; no memory mutations)
- JSON artifact: `docs/reports/2026-12-22-memory-aging-shadow.json`

## Result

| Field | Value |
|---|---:|
| Canonical source events | 1028 |
| Events with derived access stats | 0 |
| Shadow total | 1028 |
| Warm | 1028 |
| Cold | 0 |
| `access_count >= 2` demoted | 0 |
| pinned demoted | 0 |
| handoff demoted | 0 |
| gatePassed | true |

## Interpretation

- Real repository memo ledger has no recorded `access_count` yet (queries were not run through the new derived-index access recorder in this workspace), so every canonical event scores warm under access-weighted decay. Gate passes without demoting any event.
- Pinned and handoff tiers resolve to immortal config in `aging.ConfigFor` and are explicitly protected in `Compact`/shadow evaluation; tests cover both protection paths and the `access_count >= 2` no-demotion invariant.
- Formula implemented: `salience * exp(-ln2/half_life * age_days) + sigma * log(1+access_count) * exp(-ln2/access_half_life * days_since_access)`; threshold `0.05`.
- Legacy `AGENT_PRIVATE_TTL_DAYS = 30` production TTL cliff removed; remaining references are only test/env cleanup.
