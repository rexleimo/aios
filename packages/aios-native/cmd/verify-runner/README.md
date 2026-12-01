# Persistent release verifier

Repository validation tool, built separately from the shipped `aios-native` CLI:

```sh
go build -o /absolute/private/verify-runner ./cmd/verify-runner
/absolute/private/verify-runner --directory /absolute/private/evidence --ready /absolute/private/ready.json
```

The ready file contains an ephemeral loopback endpoint and bearer token. Keep it private. Every request needs `Authorization: Bearer <token>`; browser origins are refused. Stop the host through `POST /shutdown` after collecting results.

`POST /start` accepts an absolute executable `path`, `args`, absolute `cwd`, `timeoutMs` (1–3,600,000), optional safe environment overrides, `openInput`, and `sources` containing absolute paths and SHA-256 digests. It returns a random run `id`. At most four runs are active. Environment inheritance is limited to platform, path (including Windows `PATHEXT`), Go toolchain/cache, ICU and CI settings; environment values are not written into evidence.

`GET /status?id=...` is immediate. `GET /wait?id=...` waits up to 30 seconds, leaving ownership inside the same server across calls. `POST /close-input?id=...` closes streaming stdin. `POST /cancel?id=...` cancels the original owned run and waits for its joined result. Shutdown cancels and joins every active run before closing the HTTP listener.

The host delegates gated creation, Windows Job/process handles, POSIX containment, input and reader joins to `internal/process.StartOwned`. It never discovers cancellation targets by scanning PIDs. Each run writes exclusive `request.json`, raw `stdout`/`stderr`, and a synced terminal `result.json`, with exact exit, typed termination, raw hashes and source drift. Only exit zero with clean joined ownership and unchanged sources is `passed`; failures, cancellation, timeout, source drift and unprovable ownership remain distinct.

Windows results include `termination.jobProof`: original Job authority, observed frozen/final accounting, sealed held-HANDLE inventory, verified/signaled handle counts, Job closure, and historical coverage. `observationPhase` distinguishes ordinary `live` observation from verifier `frozen-current` acquisition (`deferred-unobserved` if freeze was not reached). Deferred mode reports missing historical HANDLE identities as the scalar `unobservedHistorical`; it does not fabricate native lookup errors for lookups never attempted. `unavailableHistorical` retains actual missing-PID/error87 observations from live clients. Real birth notification counts remain separate and do not promise exhaustive historical delivery. Successful resource cleanup still requires stable original Job membership, zero active members, every held identity verified and signaled, successful native operations and joined input/readers. Invalid held handles, false membership and operational failures remain unprovable even after active count reaches zero. POSIX results omit this Windows-only record.

The dedicated Windows verifier acquires current descendant HANDLEs at Join from its frozen original Job's `JobObjectBasicProcessIdList`. It never reopens historical completion-port PID payloads as current process identities. The native query grows a bounded aligned buffer on `ERROR_MORE_DATA`, requires a complete consistent header, and rejects invalid/duplicate IDs or disagreement with frozen accounting; capacity and native query failures remain fatal. Original completion-port notifications are still drained for real birth/coverage facts before inventory sealing. The suspended direct target is retained synchronously, and every acquired HANDLE remains held through identity, original Job membership and termination validation. Original Job containment starts before target execution; no acquired HANDLE is released early. Ordinary process clients retain immediate descendant observation. This is an internal verifier choice, with no HTTP option or environment switch; POSIX verification behavior remains unchanged.

Run the real integration contract with:

```sh
node --test scripts/tests/tooling/suites/native-verification-host.test.mjs
```

The contract is also included in the native-runtime suite. This tool does not approve a release or substitute for full domain and platform acceptance.
