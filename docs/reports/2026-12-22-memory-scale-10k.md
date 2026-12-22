# Memo derived index 10k latency and dirty-tree evidence (v10.3.0 / v10.4.0)

- CLI latency result: `docs/reports/2026-12-22-memory-scale-10k.json` (measured at `2026-12-22T08:12:35.704Z`, after final native build at `2026-12-22T07:58:17Z`)
- Workspace: `.aios/scale-workspace` with 10,000 synthetic memo events (gitignored under `.aios/`).
- Command per run: `./dist/native/win32-x64/aios-native.exe cli memo --workspace .aios/scale-workspace search project alpha deployment --limit 5 --json`
- 100 runs after one warm search (rebuilt `.derived/index.sqlite` from scratch): p50 28.788 ms, p95 31.808 ms, p99 34.044 ms, mean 29.088 ms, min 27.250 ms, max 35.232 ms (wall time including process start). Gate `< 50ms` p95 passes.
- In-process scale gate: `AIOS_SCALE_TEST=1 GOMAXPROCS=2 go test -p 1 -count=1 -run TestMemoSearchTenThousandLatency -v ./internal/memory/parity/recall` (output `.aios/scale-gate-final.out`) -> `10k warm build=655.11ms p95=16.00ms mean=14.89ms` PASS. Internal recall tests moved to `internal/memory/parity/recall/recall_core_test.go` (external `parity` package) after the final consolidation; `internal/memory/recall` is production-only.
- Performance fix after schema v4 rerun: `store/index/search.go` `SearchIDsFiltered` now ranks top-`limit` FTS rows in a bounded subquery before join/filter, with the original full joined query as exact fallback when the filtered slice is short; `store/index/index.go` uses `synchronous(OFF)` for the rebuildable derived index so best-effort access telemetry does not fsync per search. Both changes preserve default result ordering.
- Derived index auto-rebuild after delete/corruption covered by `TestDerivedIndexRebuildAfterDeleteAndCorruption`; CJK bigram/access tracking covered by `TestDerivedIndexTracksAccessAndCJKCoverage`.
- 100 consecutive `./dist/native/win32-x64/aios-native.exe cli memo search "release checklist" --limit 5 --json` runs in repository workspace (completed `2026-12-22T08:12:49Z`, post final build): `git status --porcelain` before and after are byte-identical (diff exit 0; SHA-256 below).
```
29efdd56e904b1e48a57dbc979d729ef23b7392d31299f2a92b8d5739518b4b5 *.aios/git-before.txt
29efdd56e904b1e48a57dbc979d729ef23b7392d31299f2a92b8d5739518b4b5 *.aios/git-after.txt
```
