# AIOS native runtime

The AIOS Go runtime provides Shell/memory/Auth MCP, credential commands, ContextDB, public Rex transport,
and interception/proxy entrypoints. Existing wire and stored-data contracts remain
the acceptance boundary. These are incremental parts of the entire-backend
migration; remaining domains are listed at the end.

## Build and validate

Requires Go 1.25+ and Node 24.16.0 for the existing repository tooling and pinned
comparison oracle. Install root
and `mcp-server` development dependencies for the real TypeScript comparison
tests (`npm ci` and `npm ci --prefix mcp-server`). From the repository root:

```sh
npm run build:native
npm run test:native
```

The build writes `dist/native/<platform>-<arch>/aios-native` (`.exe` on Windows)
and a SHA-256-bound `capabilities.json` with the native host's platform and
architecture. The host-only producer checks effective Go `GOOS`/`GOARCH`, including
`GOENV` overrides, before preparing dependencies. It verifies the binary's compiled
build settings again before publishing metadata; mismatched targets fail explicitly.
It also prepares the official ICU 78.3 bundle inside that target's
`icu/<platform>-<arch>` directory, authenticating archive, payload and license
hashes. The first preparation downloads the pinned archive; verified cached
outputs work offline, while corrupted outputs fail explicitly. Current prepared
targets are Windows x64 and Linux x64. Existing shell MCP
configuration generators select this artifact when it exists and is executable.
Regenerate the client's AIOS-managed configuration through its normal install/sync
flow to use it. Running clients and third-party settings are not modified by a build.
Unmarked older installations may retain their existing flat `dist/native` layout.
An exact target directory takes precedence; an invalid present target never falls
back to a flat executable. A universal distribution declares its target keys and
capability-file hashes in `dist/native/distribution.json`; a missing host target
in that declared distribution is unavailable. Building does not itself assemble
or approve a universal release. Installations without a native artifact retain
their existing Node shell entry where that compatibility path is supported.

Command examples below use the Linux x64 target path. Other hosts use their
corresponding target directory, such as `win32-x64/aios-native.exe` on Windows.

Before packaging a universal CLI archive, build every required target on its
matching native host and materialize the target directories in `dist/native`.
Declare the release's explicit target set with repeated
`node scripts/prepare-native-release.mjs --target <platform-arch>` arguments.
Declaration verifies every binary, capability file and declared dependency;
it does not infer support from other directories or approve a platform matrix.
Both release packagers stage that declared closure plus this Go module's sources,
then use the shared archive writer to preserve payload bytes and Unix executable
modes even when packaging on Windows. Missing or corrupt targets fail before
ready archives are emitted. Final supported-platform qualification remains a
separate release gate.

`test:native` checks ICU preparation and formatting without editing source, runs
`go vet`, builds the executable, and runs the Go tests plus real MCP/CLI
integration tests against the produced binary. CI runs Windows/Linux with Go
1.25 and 1.26.

The release gate runs the hermetic tier: packages listed in
`harness-only-packages.txt` need external completion-harness fixtures,
independent interpreters, or host permission semantics and are therefore
reported as `unexecuted` in the `native-go-test-selection` event instead of
being silently skipped. The gate fails if a listed package no longer resolves.
With those fixture hosts mounted, run the full tier with
`AIOS_NATIVE_FULL_TIER=1 node packages/aios-native/build.mjs --check`; the
unexecuted list and its fixture requirements are documented in that file.

To enable the optional module hook, run
`chmod +x packages/aios-native/.githooks/pre-commit` in a POSIX shell, followed by
`git config core.hooksPath packages/aios-native/.githooks`; it checks this module.

## Protocol and resource contract

- Newline-delimited JSON-RPC on stdin/stdout; diagnostics use structured stderr.
- Existing `aios_shell` name and schema, initialize version `2024-11-05`, tools/list,
  ping, command results, cancellation notifications, cwd and environment inheritance.
- Commands are concurrent with control messages; stdin EOF or process signals cancel
  pending commands before the server exits.
- Timeout defaults to 120 seconds and clamps to 1–300 seconds, matching the existing server.
- Retained stdout and stderr share an 8 MiB limit per command. Pipes continue draining
  after the limit and results explicitly report truncation. Newline input frames have
  no fixed size cap and are decoded as UTF-8 after complete frame assembly.
- POSIX commands have a private process group. Windows commands use a kill-on-close
  Job Object. A short-lived Go worker waits until job assignment before launching
  `cmd.exe`, preventing children escaping the job during startup. No worker remains
  resident between commands. Closing the job also removes background descendants
  after their original parent exits.
- stdout/stderr are interpreted as UTF-8, matching the existing Node server. The
  runtime does not change the user's console code page.

The module uses `golang.org/x/sys/windows` for Job Objects, pure Go
`modernc.org/sqlite` for SQLite/FTS5, and `github.com/ebitengine/purego` for ICU's
public C APIs. Shared UTF-16/UTF-8 compatibility and generated Unicode 17 casing
and classification tables preserve JavaScript boundaries independently of the Go
toolchain. Browser semantics and the client runner remain pending.

SQLite 1.58.0 and libc 1.75.6 provide the upstream interrupted-sleep correction
required to preserve `busy_timeout=5000` during Go runtime preemption on Linux.
The Go version requirement applies to building; native executables need no Go SDK.

## Memory MCP

`aios-native memory` serves `memory_recall`, `memory_write`, and
`memory_checkpoint` over the same stdio protocol. It reads and writes existing
file/split memo stores, uses the canonical exclusive-create locks, preserves
authority and temporal filtering, and reads ContextDB indexes and reference files.
Pinned windows and tool excerpts retain JavaScript UTF-16 lengths, including lone
surrogate escapes when a clipping boundary splits an emoji. Search requires no
Node process.

Workspace selection uses `AIOS_WORKSPACE_ROOT` or cwd. Existing state-root,
`AIOS_HOME`, and workspace-registry settings retain their meanings. Codex and Pi
configuration select memory only when the capability manifest declares `memory`
and its binary digest matches. Other installations retain the existing entry.

ICU loads on the first recall operation; initialize, tools/list, ping, and writes
do not load it. The loader selects an explicit absolute `AIOS_ICU_LIBRARY_DIR` or
the prepared distribution beside the executable. It verifies manifest/payload
hashes and actual ICU/data 78.3, Unicode 17 and CLDR 48 versions before using public
word-break/collation APIs. Service startup performs no downloads or Node calls.
Missing or incompatible libraries produce a tool error. Build tooling supplies
the prepared directory to temporary Go test executables.

The Windows official DLLs require the compatible Microsoft VC++ runtime already
present on tested hosts. Clean-host CRT verification, macOS/ARM64 and source-build
execution remain packaging acceptance work. Linux's official x64 artifact requires
glibc 2.34 and GLIBCXX 3.4.30; it is not a musl artifact. Source-build tooling is
available at `cmd/prepare-icu/build-source.mjs`; a recipe is not runtime evidence.

## ContextDB CLI

`aios-native contextdb` implements the existing 17 ContextDB verbs, including
session/event/checkpoint storage, SQLite/FTS indexing and recovery, search,
recall, context packets, timeline, genealogy, hygiene, and local genealogy serving.
Use `aios-native contextdb --help` for existing flags. For example:

```sh
dist/native/linux-x64/aios-native contextdb init --workspace /path/to/project
dist/native/linux-x64/aios-native contextdb session:new --workspace /path/to/project \
  --agent codex --project example --goal "Continue deployment"
```

The CLI directly uses Go filesystem and SQLite code; Node is only the test oracle.
Existing `.aios/context-db`, legacy `memory/context-db`, state-root overrides,
canonical JSONL/Markdown, SQLite tables and rebuild behavior are retained. Shared
UTF-16 JSON and UTF-8 text boundaries preserve the existing stored data semantics.
Hygiene prune/compact retain the existing `--dry-run` restriction.

`genealogy:serve` retains static assets and local API contracts. Pass `--no-open`
when browser launch is not wanted, or `--smoke` for one-shot verification. The
service retains origin/workspace/file checks and closes its listener on shutdown.
General CLI/client install switching remains part of the overall integration work.

## Auth MCP and credentials

`aios-native auth` serves `browser_login`, `browser_check_auth`, and
`browser_configure_credentials` using protocol `2025-03-26`. The shared transport
preserves typed request IDs, CR/LF/CRLF frames, cancellation and bounded cleanup.
The Auth domain uses `github.com/coder/websocket v1.8.15` (ISC; notice in
`licenses/coder-websocket.txt`) for its Go CDP client.

`aios-native cred <set|get|list|delete|set-username>` owns all five credential
operations. The existing `node scripts/aios-cred.mjs` entry only forwards to that
Go command. Credentials remain in the current user's default macOS Keychain;
Windows/Linux report unavailability. No platform override or alternate vault is
introduced. The operator's `get` command prints the requested password; Auth MCP
and diagnostics never return it.

Auth retains `BROWSER_USE_CDP_URL`, configured local/remote HTTP(S)/WS(S) routes,
redirects, proxies and TLS validation. Each browser operation owns a temporary
background target/session in the connected default profile. Cookie checks work
without an existing website page. Cleanup only closes owned resources.

Both Auth configuration builders and the credential frontend require a matching
binary digest plus declared `auth` service and `cred` command. Missing, stale or
incomplete artifacts fail with `Native Auth runtime unavailable; build or update
the native runtime.` Configuration generation fails before replacing the target
file. Existing Auth environment entries and explicit CDP destinations survive
normal configuration regeneration. Building does not modify live configuration.

Synthetic process tests exercise the real Go implementation with owned stores,
loopback CDP servers and injected constructor dependencies. They do not establish
real Darwin Keychain or deployed Chrome/remote proxy acceptance; those platform
checks remain open.

## Interception and MCP proxy

`aios-native interception <tool-result|tools-list|observe-tool-call|shrink|mcp-response>` consumes one
JSON input on stdin and emits the corresponding JSON result. `--workspace PATH`
selects storage context. These operations retain raw refs, metadata, metrics,
UTF-16 clipping and the existing compact-packet contract.

`aios-native proxy [--workspace PATH] [--session ID] [--host HOST] -- COMMAND ARGS`
relays newline JSON-RPC and attaches interception evidence to supported MCP
results. Complete original tool schemas and multimodal payloads remain on the
wire; observation refs omit binary bodies. Workspace selection does not change
upstream cwd. External upstreams use native process ownership; the same binary's
built-in Shell runs in the proxy process to avoid another resident worker/server.

The relay preserves concurrent requests and forwards cancellation, notifications,
server requests and unmatched responses. Duplicate pending client IDs fail
explicitly. EOF allows a bounded grace period; broken pipes and upstream death
close pending work. Configuration selects this proxy only when its capability is
declared by the binary-bound manifest. Existing installations retain their prior
proxy until normal configuration regeneration.

## Go host for the external Rex product

The native host can invoke Rex's public JSON API without copying its workflow
logic. Supply an explicit operation and executable; stdin contains its JSON
parameters and stdout contains the canonical result. For example, after building:

```sh
printf '%s' '{"request":{"explicitIntent":"read-only"}}' | \
  dist/native/linux-x64/aios-native rex-api --operation request.evaluate \
  --executable node --entry /absolute/install/rex-harness/bin/rex-harness.mjs \
  --root /absolute/workspace
```

On Windows use `dist/native/win32-x64/aios-native.exe` and a shell-appropriate stdin pipe.
The external product currently uses Node. The Go host supplies exact arguments,
bounded input/output, cancellation, process-tree cleanup and a 30-second default
deadline. The reusable `internal/engineering/rex` client preserves result records as raw JSON;
Rex alone evaluates requests, validates evidence and advances workflows. See
`rex-harness/docs/public-json-api.md` for available operations and state semantics.

Overall migration scope is the entire AIOS-owned backend (ADR 0015). The current
Shell, memory, Auth/credentials, ContextDB, interception/proxy, and Rex transport are incremental results; the remaining
backend domains are not yet implemented in Go.
