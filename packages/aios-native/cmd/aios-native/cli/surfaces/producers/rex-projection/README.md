# Independent Rex projection adapter

`Service.Install(ctx, lifecycle.Options)` implements the existing lifecycle
installer port. `Service.Apply(ctx, initialization.Request)` projects the exact
Init-selected agents globally. `InstallSelected` additionally returns the original
`aios.rex-client-projections.v1` aggregate and retains raw public Rex results.

The main owner supplies `Runtime` from authenticated installation composition:
absolute Node executable and SHA-256, absolute independent package root, and a
full package manifest with its externally trusted SHA-256. Manifest rows contain
`relative`, `sha256`, and `bytes`. Every file is authenticated; duplicate/escaping
paths, links/junctions and unmanifested package files fail before execution.
Inherited Node preload/module-path overrides are rejected. No pins come from
public request parameters or a package's own unauthenticated assertions.

The fixed Node helper imports only the independent package's public `src/index.mjs`
and serializes actual `supportedClients()`. Installation calls the unchanged
canonical Go `rex.NewClient` / `Call("projection.install", {client,targetRoot})`.
No invented client-list API, static Rex support list, AIOS Node business import,
replacement planner or alternate projection writer is present.

Client identities come from the admitted Execution registry; project discovery
roots reuse the canonical skills manifest owner. Canonical client homes are
supplied by main Surfaces. Scope, selection order, deduplication and dry-run remain
explicit. Dry-run performs no runtime construction, helper execution or writes.

Rex retains ownership, staging, compensation and recovery. Every result remains
available to the caller. `status: conflicts` or nonempty `errors`/`conflicts`
returns typed `Incomplete`, even when public transport exits zero. User conflict
bytes and interrupted backups are handled by the real independent implementation.

The authenticated 141-file source fixture proves this adapter against the public
package. It is not a shipped release artifact. Default/release wiring still needs
the main owner's authenticated assembly; this contribution does not claim it.
