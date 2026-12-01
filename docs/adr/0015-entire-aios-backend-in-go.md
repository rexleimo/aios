# ADR 0015: Entire AIOS-owned backend migrates to Go

Status: accepted by the user, 2026-11-27.

## Context

The user explicitly selected Go for AIOS. The first implementation delivered only
Shell MCP and supporting build/configuration work. That slice did not satisfy the
overall objective. After reviewing the incomplete delivery, the user selected
"the entire AIOS backend", rather than only the resident processes previously
measured on Windows.

## Decision

Migrate all AIOS-owned backend responsibilities to Go: the CLI, workflow hosting,
scheduling/process control, memory, storage, proxy/gateway behavior, MCP services,
and HTTP/API services. Preserve existing command and protocol interfaces, stored
data, access-control decisions, configuration ownership and recovery behavior.

Frontend pages and external products such as OpenCode, Vite and TypeScript language
services are outside the language rewrite. Frontend integration may be adapted to
the Go backend while preserving its existing interface and visual behavior. The
independently usable Rex product remains the semantic authority described in the
existing architecture; a Go host must not copy its transition rules into AIOS.

## Consequences

The same migration work item is reopened. Shell is a completed slice; browser,
memory, proxy, client/process management and other backend domains require explicit
coverage and verification. No broad completion claim is valid while required
surfaces remain implemented only by AIOS-owned Node code or delegated back to it.

Compatibility must be established using public interfaces, synthetic fixtures,
cross-language data reads/writes, concurrency/recovery cases and real process
lifecycle checks. Existing failing tests require baseline attribution or fixes;
platform exclusions and optional live-model checks remain distinct from passes.

Operational cutover preserves user configuration, credentials and running work.
Building a Go executable alone is not proof that deployed clients use it.

## Build dependency correction

Implementation decision, 2026-11-27: the native module's build minimum moves from
Go 1.24 to Go 1.25 so it can use the published SQLite 1.58.0/libc 1.75.6 correction.
The language requirement comes from the user; the earlier SDK floor was an
implementation choice for this unreleased module.

Real Linux lock contention showed the earlier translated libc returning from
interrupted sleeps before their requested duration. SQLite consumed those
requested delays and exhausted a configured five-second busy budget in roughly
60 milliseconds under controlled Go preemption signals. Upstream libc fixes this
by restarting interrupted sleep for its remaining duration; see
[upstream correction f4e070f](https://gitlab.com/cznic/libc/-/commit/f4e070f67594be56f29655f63ab2c1862345a8be).

Use the released dependency pair and verify its real SQLite behavior against the
existing TypeScript readers/writers. Keep `busy_timeout=5000`, original timing
assertions, error codes, transaction integrity and recovery checks. This changes
the compiler prerequisite; installed native executables require no Go SDK.
