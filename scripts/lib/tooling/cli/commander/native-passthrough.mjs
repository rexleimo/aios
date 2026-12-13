import { spawn } from 'node:child_process';

import { resolveCliRuntime, resolveNativeRuntime } from '../../../foundation/platform/native-runtime.mjs';

/**
 * Top-level `aios-native <cmd> ...` commands that live directly on the native
 * binary command registry without the `cli` subcommand prefix.
 */
export const DIRECT_NATIVE_CLI_COMMANDS = Object.freeze(new Set([
  'contextdb',
  'cred',
  'gateway',
  'debug-hub',
]));

/**
 * Root version forms served by `aios-native cli <flag>` when passed as the sole
 * argument (`surfaces.Root` handles single-arg version display).
 */
export const NATIVE_ROOT_VERSION_ARGS = Object.freeze(new Set([
  'version',
  '--version',
  '-V',
]));

/**
 * Verified Go-owned CLI command families routed through `aios-native cli <argv...>`
 * whose flags, stdout, and exit contracts match the Node CLI 100%.
 *
 * Deferred until Go/Node CLI contract parity lands:
 * - `team`, `orchestrate` (Go currently accepts unknown flags with exit 0)
 * - `init`, `setup`, `update` (Go help / boolean-value usage errors differ from Node)
 * - `workflow`, `harness` (still in Node's `UNKNOWN_OPTION_STRICTNESS_DEFERRED` ledger,
 *   whose shrink-only ratchet requires consistent behavior with and without a built binary)
 * - `entropy-gc` (Go lacks `--format <text|json>`, prints help on bare invocation instead of
 *   requiring `--session`, and emits a different text summary than Node's `ENTROPY GC` block)
 * - `judgment` (Go lacks `ask` subcommand, `--probe`/`--act-floor`/`--confirm-floor`/`--model`/
 *   `--max-calls`/`--max-input-chars`/`--format`, prints help on bare invocation instead of
 *   defaulting to `status`, and uses a different JSON envelope)
 * - `clients` (Go serves `inventory`/`preview-update`/`update`, whereas Node serves
 *   `doctor`/`smoke`/`trigger-smoke`)
 *
 * Node-only commands (tui, model-router, refs, canvas, perception, skill, session,
 * interception, internal, rex, agents, status, hud, dream, search,
 * integration, learn-eval, evolution, quality-gate,
 * release-status, snapshot-rollback) intentionally remain outside this set.
 */
export const NATIVE_CLI_SUBCOMMANDS = Object.freeze(new Set([
  'memo',
  'standards',
  'plan',
  'work',
  'mcp',
  'plugin',
  'doctor',
  'uninstall',
  'verify',
]));

export function isForceNodeEnabled(env = process.env) {
  const raw = String(env?.AIOS_CLI_FORCE_NODE ?? '').trim().toLowerCase();
  return raw === '1' || raw === 'true';
}

/**
 * Resolve whether an `aios` CLI invocation should fast-path directly to the
 * verified native Go binary before loading Commander or Node dispatch modules.
 *
 * Returns `{ binary, args, mode, command }` when native passthrough applies, or
 * `null` when the invocation should fall through to the Node CLI.
 */
export function resolveNativeCliInvocation({
  argv = [],
  rootDir,
  env = process.env,
  resolveCliRuntimeImpl = resolveCliRuntime,
  resolveNativeRuntimeImpl = resolveNativeRuntime,
} = {}) {
  if (isForceNodeEnabled(env)) return null;
  if (!Array.isArray(argv) || argv.length === 0) return null;

  const command = String(argv[0] ?? '').trim();
  if (!command) return null;

  if (DIRECT_NATIVE_CLI_COMMANDS.has(command)) {
    const binary = resolveNativeRuntimeImpl(rootDir, { service: 'shell', command });
    if (!binary) return null;
    return { binary, args: [command, ...argv.slice(1)], mode: 'direct', command };
  }

  const isSingleVersion = argv.length === 1 && NATIVE_ROOT_VERSION_ARGS.has(command);
  if (!isSingleVersion && !NATIVE_CLI_SUBCOMMANDS.has(command)) return null;

  const runtime = resolveCliRuntimeImpl(rootDir);
  if (!runtime?.binary) return null;

  const prefix = Array.isArray(runtime.argsPrefix) ? runtime.argsPrefix : ['cli'];
  return {
    binary: runtime.binary,
    args: [...prefix, ...argv],
    mode: 'cli',
    command,
  };
}

/**
 * Attempt to execute a Go-owned `aios` command directly through `aios-native`.
 * Returns `{ handled: false }` when Node Commander should handle the command,
 * or `{ handled: true, exitCode, binary, args, mode, command }` when executed.
 */
export async function tryNativeCliPassthrough({
  argv = [],
  rootDir,
  projectRoot,
  env = process.env,
  stdinText,
  spawnImpl = spawn,
  resolveCliRuntimeImpl = resolveCliRuntime,
  resolveNativeRuntimeImpl = resolveNativeRuntime,
} = {}) {
  const invocation = resolveNativeCliInvocation({
    argv,
    rootDir,
    env,
    resolveCliRuntimeImpl,
    resolveNativeRuntimeImpl,
  });
  if (!invocation) return { handled: false };

  const childEnv = {
    ...env,
    AIOS_ROOT_DIR: rootDir,
    AIOS_PROJECT_ROOT: projectRoot,
  };

  if (['doctor', 'verify'].includes(invocation.command)) {
    delete childEnv.AIOS_CODEX_DELIVERY_CHECK;
    const { nativeDeliveryCheck } = await import('../../../environment/doctor/codex-delivery.mjs');
    const check = await nativeDeliveryCheck(argv, { rootDir, projectRoot, env });
    if (check) childEnv.AIOS_CODEX_DELIVERY_CHECK = check;
  }

  const result = await new Promise((resolve) => {
    const child = spawnImpl(invocation.binary, invocation.args, {
      stdio: stdinText === undefined ? 'inherit' : ['pipe', 'inherit', 'inherit'],
      env: childEnv,
      windowsHide: true,
    });
    if (stdinText !== undefined) {
      child.stdin?.on('error', () => {});
      child.stdin?.end(stdinText);
    }
    // The Node entry point can receive a signal on its own, for example when
    // an editor closes a memo GUI it started. Forward it before exiting.
    const interrupt = () => child.kill('SIGINT');
    const terminate = () => child.kill('SIGTERM');
    process.on('SIGINT', interrupt);
    process.on('SIGTERM', terminate);
    const finish = (outcome) => {
      process.off('SIGINT', interrupt);
      process.off('SIGTERM', terminate);
      resolve(outcome);
    };
    child.once('error', (error) => finish({ error }));
    child.once('close', (status, signal) => finish({ status, signal }));
  });

  if (result?.error) return { handled: false, error: result.error };

  const exitCode = typeof result?.status === 'number'
    ? result.status
    : (result?.signal ? 1 : 0);

  return {
    handled: true,
    exitCode,
    binary: invocation.binary,
    args: invocation.args,
    mode: invocation.mode,
    command: invocation.command,
  };
}
