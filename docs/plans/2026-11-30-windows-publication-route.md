# Windows-first CLI publication route

Parent: `aios-go-native-runtime`, with release authorization and remaining gates
in `2026-11-29-aios-native-release-readiness.md`. This document describes a
publication channel, not a declaration that product qualification has passed.

Decision: extend `windows-shell-smoke.yml`, keeping the workflow directory at
eight entries. Pushes to `main` retain the existing shell smoke. A new
`windows-vX.Y.Z` tag additionally runs Windows release quality and publication;
publication requires both successful quality and the original shell smoke.
`release.yml` still owns four-target `v*` releases. `desktop-release.yml` still
owns `desktop-v*` installers. Neither workflow nor their gates is weakened.

The Windows channel contains CLI `aios.zip`, `aios.tar.gz`, the existing Bash and
PowerShell installer scripts, `SOURCE.json`, and `SHA256SUMS`. The archive's
declared inventory is exactly `win32-x64`, through existing assemble/prepare
owners. Presence of the Bash installer is inherited packaging compatibility;
this channel is only qualified for Windows. Desktop installers are separate:
this route does not build or publish an NSIS installer or claim Desktop readiness.
Mac work remains deferred; final product requirement still includes Darwin
arm64/x64, Linux x64 and Windows x64, with real runtime/install evidence for each.

Required checks: package-pinned Playwright Chromium is installed and actually
launched/closed before preflight consumers; all 12 original stealth browser tests
run immediately after dependency setup, before native tests and focused publication
contracts as well as full preflight. Thus no browser-dependent consumer runs before
the canonical acquisition/verification step. The original 12 tests
must produce typed successful terminal evidence with zero skips/cancellations.
Missing browser cannot qualify via the original tests' optional skip behavior.
Original assertions and individual deadlines remain unchanged. Other checks:
real Go1.25 effective/compiled Windows amd64, unmodified
`build.mjs --check`, native-runtime tests, full original release preflight (using
`vX.Y.Z` solely as its version-validation argument), RL/unit suites, browser and
debug-hub checks, existing shell smoke, existing PowerShell packager, and actual
execution of both extracted archive binaries. Tag, event commit, VERSION,
changelog, native source payload and binary hash must match. The preflight call
does not create a stable tag or authorize a missing-target universal release.

Clean-CI portable original oracle/fixture preparation remains a separate owner
prerequisite. Missing fixtures must fail the build; do not convert failures to
skips or manufacture expected values from current Go output. This route alone
does not prove SDK-free runtime operation, original domain acceptance, complete
Windows regression, clean installation, upgrade/rollback/recovery, or Desktop.
Parent must independently complete those applicable gates before creating a tag.

After parent review and source integration, parent creates a **new** annotated
`windows-vX.Y.Z` tag on the exact tested commit. CI uses the public repository's
existing `GITHUB_TOKEN` with write permission scoped to publication job. No local
`gh`, new credentials, custom endpoint or external publication helper is needed.
The job requires a real GitHub 404 for release absence, observes the remote tag
before create, and creates a prerelease with `--latest=false` and `--verify-tag`.
After downloading and comparing assets, it checks downloaded SOURCE commit/tag
against the event and re-fetches the remote tag to compare its peeled commit
against both event and SOURCE. Drift fails qualification while preserving any
created release/assets and the externally moved tag. These are bounded remote
observations; they cannot guarantee that another actor never moves the tag later.
No repository permission/security setting is changed. This route refuses to
rewrite existing published assets; it does not claim permanently immutable tags.
No old tag/release/asset is deleted, moved, edited or clobbered.
If a creation/upload fails after a partial release appears, retain it for
diagnosis and choose a new version/tag; reruns refuse an existing release.

`SOURCE.json` records version, tag, source commit/tree, pinned rex gitlink,
target, native binary SHA256 and Actions run identity. `SHA256SUMS` covers every
CLI archive, installer and provenance file. The job then downloads published
assets and compares each against its locally verified bytes; parent still owns
fresh public download and clean-install verification.

Stable default installers remain on `releases/latest`. Opt into this channel
using the existing exact-tag interface, after downloading and verifying assets:

```powershell
./aios-install.ps1 -ReleaseTag windows-vX.Y.Z
```

No installer behavior change is needed. `-AssetUrl` remains the existing
explicit asset override. Do not instruct ordinary stable users to switch channels.

Focused tests are invoked explicitly by this Windows workflow:
`node --test scripts/tests/foundation/release/fixtures/windows-publication/*.test.mjs`.
They exercise real Git tag/version gates, existing target owners, real archive
writing and extracted executable smoke (a clearly marked protocol fixture),
hash manifest generation and negative drift cases. GitHub error responses are
simulated without network publication; remote-tag checks use a real local Git
remote. These controls do not replace a production source build or live CI run.
Review-repair tests additionally execute the actual package-pinned Chromium and
the unchanged original 12 browser tests, requiring successful typed terminal
counts with zero skips. This bounded browser evidence does not qualify the full
workflow, backend, installer or release.
