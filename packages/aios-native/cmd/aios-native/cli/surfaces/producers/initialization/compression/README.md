# Native Init compression tools

The service implements the original RTK/Caveman/Headroom sequence and is bound by
`initialization.New` when no explicit compression step is supplied. RTK version
detection, Caveman's eight discovery paths, explicit consent, platform installers,
post-install verification, RTK client initialization, Headroom's pinned Python
package and smoke checks retain separate responsibilities.

`NativeExecutor` starts real owned processes through `internal/process`. Version
checks use five-second deadlines; Headroom smoke checks use fifteen seconds,
RTK client init thirty seconds, community installers three minutes, and the cargo
fallback ten minutes. Child exit failure remains an observable tool status;
cancellation and unproven lifetime cleanup propagate errors. Shell arguments and
PowerShell literals are quoted; AIOS Node business code is never invoked.

The service copies environment state. Adding ~/.local/bin changes only that
service's child environment; Windows persistent user PATH is updated only after
the consented RTK installation path, matching the original installer sequence.
This contribution's tests do not execute downloads, persistent PATH updates or
live user installations. Windows controlled executable fixtures prove actual
version probing, RTK argv and nonzero-exit handling. Original source functions
provide independent command/path and Headroom plan/smoke comparisons.

The original sequence may install Headroom after already-installed RTK/Caveman;
Headroom MCP consent is separate from tool-install consent. An installed Headroom
reaching registration requires the actual native MCP owner. No fake successful
registration is substituted. Main owns terminal consent input and native Browser
configuration composition. Unattended flags avoid interactive consent, not the
registration ownership requirement.

The initial immutable producer delivery excludes this later source epoch. Linux,
macOS and network installer execution remain unqualified until their actual
platform/runtime checks run; no broad platform or full Init success is claimed.
