# Memory aging shadow diagnostic (v10.4.0)

- Date: 2026-12-22
- Command: `./.aios/bin/memory-aging-report.exe --workspace .aios/aging-shadow-workspace` (built from `packages/aios-native/cmd/memory-aging-report`; rerun at 16:13 local after final 15:58 native build)
- Workspace: isolated sample workspace `.aios/aging-shadow-workspace` (temporary; gitignored under `.aios/`)
- JSON artifact: `docs/reports/2026-12-22-memory-aging-shadow.json`
- Evaluated at: `2026-12-22T08:13:04Z`

## Sample construction (real canonical events + real derived access stats)

Five canonical events were added through the production CLI (`aios-native cli memo add --scope ... --json`), then queries were run through `aios-native cli memo search --json` so the derived index `.aios/memo/.derived/index.sqlite` recorded real `access_count` / `last_accessed_at` values:

| Event | Scope/tier | Age | Search hits (`access_count`) | Derived stats | Expected class |
|---|---|---:|---:|---|---|
| cold ephemeral orphan | `agent_ephemeral` | 2024-01-01 | 0 | `0` | cold (the only demotion) |
| hot needle accessed ephemeral | `agent_ephemeral` | 2024-01-01 | 3 (with `--scope agent_ephemeral --agent ephemeral-a`) | `3`, last accessed `2026-12-22T08:13:04.716Z` | warm via access boost |
| pinned protection anchor | `agent_ephemeral`, refs `["pinned"]` | 2024-01-01 | 0 | `0` | warm (immortal, protected) |
| handoff protection anchor | `agent_ephemeral`, refs `["handoff"]` | 2024-01-01 | 0 | `0` | warm (immortal, protected) |
| fresh project note | `project_shared` | 2026-12-20 | 1 | `1` | warm |

Direct SQLite check of `.derived/index.sqlite` confirmed `access_count` values `0, 3, 0, 0, 1` before generating the report.

## Result

| Field | Value |
|---|---:|
| Canonical source events | 5 |
| Events with derived access stats | 5 |
| `access_count >= 2` events / warm | 1 / 1 |
| pinned events / warm | 1 / 1 |
| handoff events / warm | 1 / 1 |
| Shadow total | 5 |
| Warm | 4 |
| Cold | 1 |
| `access_count >= 2` demoted | 0 |
| pinned demoted | 0 |
| handoff demoted | 0 |
| gatePassed | true |

Demoted IDs: `memo:default:20261222081304546-cffaa1ec` (the unaccessed old ephemeral event only).

## Interpretation

- Non-hollow evidence: the workspace has derived access statistics for all 5 events and both warm and cold samples. The old unaccessed ephemeral event is cold; the old ephemeral event with `access_count = 3` stays warm; pinned and handoff old events stay warm via immortal protection.
- Formula implemented: `salience * exp(-ln2/half_life * age_days) + sigma * log(1+access_count) * exp(-ln2/access_half_life * days_since_access)`; sigma `0.5`, cold threshold `0.05`, half-lives `180d` (`project_shared`), `120d` (`agent_private`), `60d` (`agent_ephemeral`).
- Pinned and handoff tiers resolve to immortal config in `aging.ConfigFor`; `evidence` counts were added to the `memory-aging-report` JSON so the gate can assert real samples.
- Legacy `AGENT_PRIVATE_TTL_DAYS = 30` production TTL cliff removed; remaining references are only test/env cleanup.
- The temporary sample workspace was removed during final cleanup after this report was generated.
