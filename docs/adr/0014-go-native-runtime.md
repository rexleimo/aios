# ADR 0014: Go native tool runtime

Status: accepted, 2026-11-27.

The user selected Go for AIOS native runtime work. Existing client integrations
can keep several Node processes resident for shell execution, launch wrappers and
MCP connections. Runtime language and process ownership must be explicit migration
boundaries so lowering startup cost does not remove managed execution guarantees.

The first migrated service is Shell MCP. `packages/aios-native` builds a Go
executable implementing the existing public shell protocol, cancellation, timeout,
cwd, output formatting and complete command-tree cleanup. One shared configuration
owner selects that executable when available. The existing output compression proxy
is retained, and unbuilt installations keep their existing shell implementation.
This delivers a native execution path without changing memory or browser contracts.

Windows process ownership uses Job Objects. A transient worker is assigned to its
job before receiving the command, eliminating the process-creation/assignment race.
POSIX uses process groups. Retained command output is capped at 8 MiB with explicit
truncation so moving to Go does not preserve unbounded output accumulation.

Directly bypassing the compression proxy was rejected because its current output
contract remains active. Rewriting browser behavior or memory storage in the same
batch was rejected as coupling independent compatibility surfaces. They remain
separate Go migration boundaries. No live client configuration is changed by build.

Verification: Go format/vet/tests and real compiled-binary MCP tests on Windows and
Linux, native/fallback configuration tests, repository regression, and an isolated
resource measurement. This ADR makes no unmeasured total-machine memory claim.
