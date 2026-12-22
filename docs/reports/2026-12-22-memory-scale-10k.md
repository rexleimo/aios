# Memo derived index 10k latency and dirty-tree evidence (v10.3.0 / v10.4.0)

- CLI latency result: `docs/reports/2026-12-22-memory-scale-10k.json`
- Workspace: `.aios/scale-workspace` with 10,000 synthetic memo events (gitignored under `.aios/`).
- Command per run: `./dist/native/win32-x64/aios-native.exe cli memo --workspace .aios/scale-workspace search project alpha deployment --limit 5 --json`
- 100 runs after one warm search (builds `.derived/index.sqlite`): p50 37.761 ms, p95 46.777 ms, mean 39.667 ms, max 132.341 ms (wall time including process start). Gate `< 50ms` p95 passes.
- In-process scale gate: `AIOS_SCALE_TEST=1 GOMAXPROCS=2 go test -p 1 -count=1 -run TestMemoSearchTenThousandLatency -v ./internal/memory/recall` -> `10k warm build=796.41ms p95=35.45ms mean=27.36ms` PASS.
- Derived index auto-rebuild after delete/corruption covered by `TestDerivedIndexRebuildAfterDeleteAndCorruption`; CJK bigram/access tracking covered by `TestDerivedIndexTracksAccessAndCJKCoverage`.
- 100 consecutive `aios-native.exe cli memo search "release checklist" --limit 5 --json` runs in repository workspace: `git status --porcelain` before and after are byte-identical (diff exit 0; SHA-256 below).
ccb4647b8a91044e5b3b1ff7000f903310c36250ad826e3bb66e3e0de9f4c173 *.aios/git-before.txt
ccb4647b8a91044e5b3b1ff7000f903310c36250ad826e3bb66e3e0de9f4c173 *.aios/git-after.txt
