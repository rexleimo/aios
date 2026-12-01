# ContextDB SQLite adapter decision and evidence

The initial SDK/driver decision and execution records below are historical.
Current selection is published SQLite 1.58.0/libc 1.75.6 with Go 1.25+, as recorded
in ADR 0015 and the current module files. It fixes the subsequently demonstrated
Linux interrupted-sleep busy-timeout defect while retaining `busy_timeout=5000`.
Fresh root-module Windows checks and Linux real-lock/TypeScript differential
results are retained in `.aios/planning/go-native/sqlite-go125-focused.json` and
`sqlite-busy-root-report.md`. Earlier failures and exact historical commands stay
below; they are not claims about the selected dependency pair.

Scope: `internal/contextdb/sqlite` implements every method of the frozen
`contextdb.Index` interface. Parent-owned store/query/CLI integration remains
outside this delivery. Command remains `rex-tdd` GREEN,
activation `f933bcde-2800-42dc-bc39-673b9425640a`.

## Driver decision

Pin `modernc.org/sqlite v1.36.3`: real SQLite, pure Go, FTS5 and JSON1, no Node,
SQLite CLI, C compiler or runtime child process. Its published go.mod requires
Go 1.23.0. Compilation and tests below used actual Go 1.24.0, Windows/amd64,
with `CGO_ENABLED=0`. Initial module resolution and compilation happened in
`C:/Users/Administrator/AppData/Local/Temp/opencode/contextdb-sqlite-hyttpU`
while parent module files were frozen. After explicit release, the actual
module files were updated. No latest-version or automatic toolchain uplift.

Existing `github.com/ebitengine/purego v0.9.0` stays pinned. Required module
delta: `golang.org/x/sys v0.30.0 -> v0.31.0`, add direct SQLite dependency,
and add the following indirect requirements:

| Module | Version |
| --- | --- |
| github.com/dustin/go-humanize | v1.0.1 |
| github.com/google/uuid | v1.6.0 |
| github.com/mattn/go-isatty | v0.0.20 |
| github.com/ncruces/go-strftime | v0.1.9 |
| github.com/remyoudompheng/bigfft | v0.0.0-20230129092748-24d4a6f8daec |
| golang.org/x/exp | v0.0.0-20230315142452-642cacee5cc0 |
| modernc.org/libc | v1.61.13 |
| modernc.org/mathutil | v1.7.1 |
| modernc.org/memory | v1.8.2 |

Notices in `notices/` retain BSD-3-Clause and MIT licenses, SQLite's public
domain dedication, and bundled Go/mmap/netdb/musl notices. Binary distributors
must carry these notices. Building a CGo driver or launching Node would violate
the accepted native runtime boundary; neither was selected.

## Adapter behavior

`Open` is lazy. Each DB owns one serialized SQLite connection with WAL,
synchronous NORMAL, foreign keys ON and busy timeout 5000ms. Existing schema,
nullable turn/telemetry migrations, indexes, FTS missing-document backfills and
JSON1 reference backfill match the TS oracle. Reference fallback is retained.

Upsert conflicts preserve original session/sequence keys; session creation time
is immutable on conflict. FTS documents and trimmed exact references are updated.
Turn/telemetry objects preserve unknown JSON keys. Invalid persisted JSON follows
the oracle's array/object and telemetry fallback projections. Store normalization
and canonical session files remain parent-owned.

Search preserves weighted BM25 ordering, prefix token OR semantics, filter
intersection, OR-based LIKE fallback, descending timestamp order and float64
limit handling. CJK bigrams use UTF-16 length rules; Unicode lowercase handles
dotted I and contextual sigma. JSON serialization preserves JSON.stringify's
HTML and line-separator literals, avoiding false escape-text search matches.

`Recreate` drops owned tables while preserving unrelated tables; unreadable
caches are closed, removed with WAL/SHM and rebuilt.

## Fresh checks

Run from `packages/aios-native`, with:

```text
GOTOOLCHAIN=go1.24.0
CGO_ENABLED=0
CONTEXTDB_TS_ROOT=E:/coding/harness-cli
TMP/TEMP/TMPDIR=C:/Users/Administrator/AppData/Local/Temp/opencode
```

```text
go test -count=1 -v ./internal/contextdb/sqlite/...
--- PASS: TestLazyOpenUpsertConflictsAndRecreate (0.06s)
--- PASS: TestFiniteLimitNormalizationAndJSONPreservation (0.05s)
--- PASS: TestBusyTimeoutUsesRealSQLiteLock (5.05s)
--- PASS: TestTypeScriptDifferentialAndCrossRead (2.66s)
--- PASS: TestLegacyMigrationBackfillAndMalformedRows (1.34s)
--- PASS: TestTelemetryLegacyProjectionAndFTSErrorFallback (1.26s)
--- PASS: TestCorruptCacheRecreationMatchesNode (0.63s)
--- PASS: TestUnicodeSearchAndFilterDifferential (1.46s)
--- PASS: TestJSONSearchUsesJSONStringifyEscaping (1.54s)
PASS
ok github.com/rexleimo/aios/packages/aios-native/internal/contextdb/sqlite/tests 14.077s

go vet ./internal/contextdb/sqlite/...
[exit 0, no diagnostics]

go mod verify
all modules verified

License source comparison: 17 upstream license texts retained
Verdict completeness validator: approved=true, missing_sections=[], empty_sections=[]
Owned budgets: 14 files, maximum 241 lines, all directories <=8 entries
```

Differential tests invoke actual public TypeScript exports via current tsx
dependency and Node v24.16.0 `node:sqlite`. They create real databases in both
directions, compare full projected records and ordered search results, migrate
legacy tables, remove/rebuild FTS documents, and exercise real SQLite locks.
Explicit expected event FTS order: `e-kind, e-ref, e-text`; checkpoint FTS order:
`c-status, c-summary`; forced event LIKE order: `e-ref, e-text, e-kind`.

Observed TS limitation: on Windows, corrupt-cache initialization can leave an
uncached DatabaseSync connection open after PRAGMA failure. Its recreation then
fails with `EBUSY` on unlink. The test explicitly records this oracle error,
requires native reconstruction to produce zero counts, writes new native rows,
and verifies Node can read the rebuilt database. This intentional recovery
improvement does not affect valid-database schema or query compatibility.

All owned files are below 400 lines; package directory has eight entries,
tests has five and notices has three. Whole-repository regression and complete
ContextDB/backend integration are parent-owned and were not claimed here.

## Initial investigation: required oracle setup and isolated UTF-16 surrogates

`oracleRoot` now discovers the repository by walking ancestors of the test
working directory and requiring both `config/standards.json` and the actual TS
SQLite source. `CONTEXTDB_TS_ROOT` remains an explicit sandbox override. Both
source and tsx launcher must exist, and Node must resolve on PATH; missing
prerequisites fail the test. The discovered root is forwarded to the Node
child. No SQLite oracle test calls `t.Skip`.

Fresh Go 1.24.0, CGO-disabled check with `CONTEXTDB_TS_ROOT` unset:

```text
go test -mod=readonly -count=1 -v ./internal/contextdb/sqlite/...
PASS
ok github.com/rexleimo/aios/packages/aios-native/internal/contextdb/sqlite/tests 16.939s
10 tests passed; zero skips
```

`go vet -mod=readonly ./internal/contextdb/sqlite/...` also exits zero.
Current owned budgets: 14 files, maximum 247 lines, all directories <=8 entries.

The explicit override also passes the focused surrogate test. Negative setup
probes, each with the focused test and readonly module mode, exited nonzero:

```text
required SQLite TypeScript oracle file unavailable: .../mcp-server/src/contextdb/store/sqlite.ts
required SQLite TypeScript oracle needs Node on PATH: exec: "node": executable file not found in %PATH%
```

`TestNodeSQLiteSurrogateBindingBoundary` writes raw JSON to Node so Go's stdlib
decoder cannot destroy the test input. Public TS `upsertEventRow`,
`getEventRowById`, and ref-filtered `searchEventRows` run against real SQLite.
Its assertions establish these Node v24.16.0 boundaries:

| Input/boundary | Actual result |
| --- | --- |
| TEXT scalar lone `\ud800` or `\udc00` | One U+FFFD per isolated code unit; UTF-8 `EF BF BD` |
| Adjacent unpaired `\ud800\ud800` | Two U+FFFDs |
| Valid pair `\ud83d\ude00` | Emoji U+1F600, UTF-8 `F0 9F 98 80` |
| `refs_json` | Escapes retained: `["r\ud800","r\udc00","pair😀"]` |
| Nested `turn_json`, including object keys | Escapes retained recursively; e.g. `{"x\ud800":"v\ud800"}` |
| `refs_flat` and initial explicit `event_refs` inserts | UTF-8 replacement; both lone-surrogate refs collapse to `r�` |
| Later `Ensure` JSON1 backfill | Adds separate ref keys with hex `72EDA080` and `72EDB080` alongside `72EFBFBD` |
| Node direct read of those invalid UTF-8 ref keys | Three U+FFFDs per surrogate encoding: `r���` |

Both high- and low-surrogate ref queries bind the replacement form and find
the event. SQL JSON1 backfill bytes must retain SQLite's native behavior.

**Pre-repair gap, resolved below:** stdlib JSON parsing lost isolated surrogates
when reading escaped JSON columns. Feeding WTF-8 strings into the pre-repair
adapter also left raw WTF-8 scalar bytes in SQLite, while JSON encoding turned
each three-byte surrogate encoding into three U+FFFDs. The initial probe logged
these results diagnostically. The runtime repair below replaces those diagnostics
with gating native/Node equivalence assertions.

Shared-codec capabilities identified by investigation and now integrated:

- Lossless JSON Decode and Marshal over WTF-8 strings, recursively preserving
  object keys and values, arrays, unknown fields and isolated-surrogate escapes.
- `Units(string)` and `FromUnits([]uint16)` for lossless code-unit conversion.
- Plain SQL-bound strings use `text16.UTF8(s)`. Apply this after serializing JSON
  columns, so their ASCII surrogate escapes survive.
- SQLite-returned TEXT bytes use `text16.DecodeUTF8([]byte(s))`; this differs
  from lossless JSON escape decoding. Decode
  JSON escapes losslessly only after crossing the database string boundary.

## Runtime repair and current verification

All SQL parameter strings, including IDs, timestamps, hashes, filters, refs and
FTS inserts, now pass through `text16.UTF8`. JSON columns first use
`text16.Marshal`, preserving escaped isolated units and unknown nested object
keys. This applies to tags, refs, turn, next-actions, artifacts, telemetry and
cost. JSON projections use `text16.Unmarshal`, retaining JavaScript-like float64
number values along with lossless UTF-16 strings.

SQL-returned string bytes pass through `text16.DecodeUTF8` before JSON escape
decoding. The legacy ref-backfill fallback uses the same read/bind boundaries.
The canonical JSON1 `INSERT ... SELECT json_each(...)` remains direct SQL, so
its raw `ED A0 80` / `ED B0 80` reference keys remain intact.

The TypeScript oracle input, output, search options and native-result test
normalization now use lossless JSON. Expected and actual values cannot pass by
both losing their isolated surrogates. Raw Node escape assertions remain.

Retained pre-fix failure, actual Go 1.24.0 with CGO disabled and no oracle override:

```text
go test -timeout=20s -mod=readonly -count=1 -run '^TestNodeSQLiteSurrogateBindingBoundary$' -v ./internal/contextdb/sqlite/tests
--- FAIL: TestNodeSQLiteSurrogateBindingBoundary (0.57s)
Go/TS mismatch
got refs:  ["r�", "r�", "pair😀"]
want refs: ["r\ud800", "r\udc00", "pair😀"]
got nested key/value:  {"x�":"v�"}
want nested key/value: {"x\ud800":"v\ud800"}
```

Fresh verification, `GOTOOLCHAIN=go1.24.0`, `CGO_ENABLED=0`,
`CONTEXTDB_TS_ROOT` unset, approved temporary directory:

```text
go test -timeout=40s -mod=readonly -count=1 -v ./internal/contextdb/sqlite/...
--- PASS: TestNodeSQLiteSurrogateBindingBoundary (0.70s)
--- PASS: TestSurrogateAllColumnsAndFiltersDifferential (2.72s)
--- PASS: TestRawSQLiteTextUTF8DecodingDifferential (9.22s)
PASS
ok github.com/rexleimo/aios/packages/aios-native/internal/contextdb/sqlite/tests 26.574s
12 top-level tests plus 11 raw-byte subtests passed; zero skips

go vet -mod=readonly ./internal/contextdb/sqlite/...
[exit 0, no diagnostics]
gofmt -l [owned Go files]
[empty output]
```

Raw-byte cases cover isolated surrogates, consecutive surrogate encodings,
incomplete sequences, invalid continuations, overlong/out-of-range encodings,
BOM and NUL. Both scalar TEXT and invalid literal UTF-8 inside JSON columns are
compared against the public Node API. All-column tests cross-read both databases,
exercise surrogate IDs and filters, telemetry fallback, FTS backfill, and compare
raw JSON1 ref-key hex values. No contract, module, shared-codec or workflow files
were changed by this repair; no Node process was added to native runtime.

VERDICT:
FILES_REVIEWED:
  - sqlite/{connection,schema,rows,serde,search}.go: complete new files
  - sqlite/tests/{adapter,differential,legacy,unicode}_test.go and oracle.mjs: complete new files
  - sqlite/notices/{dependencies,modernc,musl}.txt: complete notices
  - packages/aios-native/go.mod and go.sum: initial released dependency delta; untouched by Unicode repair
CHECKS:
  - Go 1.24.0 CGO_ENABLED=0 scoped tests without oracle environment override: PASS (12/12 plus 11 subtests, no skips)
  - Explicit oracle override: PASS; missing-oracle and missing-Node probes: expected FAIL, no skips
  - Go vet scoped adapter/tests: PASS
  - Initial driver module checksum verification: PASS (prior delivery)
  - gofmt and owned file/directory budgets: PASS
CODE:
  > b, err := text16.Marshal(v)
  > value = text16.UTF8(s)
  > value = text16.DecodeUTF8([]byte(s))
VALIDATION:
  APPROVED — score: 1.0, complete: true, missing: []
  Scope: SQLite adapter including UTF-16/UTF-8 boundary repair. Whole-backend verification remains parent-owned. retry_budget: 3 remaining: 3
