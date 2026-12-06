import assert from 'node:assert/strict';
import { spawnSync } from 'node:child_process';
import { EventEmitter } from 'node:events';
import { mkdtempSync, rmSync } from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import test from 'node:test';
import { fileURLToPath } from 'node:url';

import { resolveCliRuntime } from '../../../lib/foundation/platform/native-runtime.mjs';
import {
  DIRECT_NATIVE_CLI_COMMANDS,
  NATIVE_CLI_SUBCOMMANDS,
  NATIVE_ROOT_VERSION_ARGS,
  resolveNativeCliInvocation,
  tryNativeCliPassthrough,
} from '../../../lib/tooling/cli/commander/native-passthrough.mjs';

const here = path.dirname(fileURLToPath(import.meta.url));
const repoRoot = path.resolve(here, '../../../..');
const cliPath = path.join(repoRoot, 'scripts/aios.mjs');

test('native-first routing selects aios-native cli for Go-owned subcommands and version forms', () => {
  const fakeBinary = '/opt/aios/dist/native/aios-native';
  const resolveCliRuntimeImpl = () => ({ binary: fakeBinary, argsPrefix: ['cli'], target: 'linux-x64' });
  const resolveNativeRuntimeImpl = () => fakeBinary;

  for (const flag of NATIVE_ROOT_VERSION_ARGS) {
    assert.deepEqual(
      resolveNativeCliInvocation({ argv: [flag], rootDir: '/opt/aios', env: {}, resolveCliRuntimeImpl, resolveNativeRuntimeImpl }),
      { binary: fakeBinary, args: ['cli', flag], mode: 'cli', command: flag },
    );
    assert.equal(
      resolveNativeCliInvocation({ argv: [flag, '--extra'], rootDir: '/opt/aios', env: {}, resolveCliRuntimeImpl, resolveNativeRuntimeImpl }),
      null,
      `multi-arg ${flag} should fall through to Node parser`,
    );
  }

  for (const cmd of NATIVE_CLI_SUBCOMMANDS) {
    assert.deepEqual(
      resolveNativeCliInvocation({ argv: [cmd, '--help'], rootDir: '/opt/aios', env: {}, resolveCliRuntimeImpl, resolveNativeRuntimeImpl }),
      { binary: fakeBinary, args: ['cli', cmd, '--help'], mode: 'cli', command: cmd },
    );
  }
});

test('native-first routing invokes direct top-level commands without cli prefix', () => {
  const fakeBinary = '/opt/aios/dist/native/aios-native';
  const seen = [];
  const resolveNativeRuntimeImpl = (_rootDir, opts) => {
    seen.push(opts);
    return fakeBinary;
  };
  const resolveCliRuntimeImpl = () => null;

  for (const cmd of DIRECT_NATIVE_CLI_COMMANDS) {
    assert.deepEqual(
      resolveNativeCliInvocation({ argv: [cmd, 'status', '--json'], rootDir: '/opt/aios', env: {}, resolveCliRuntimeImpl, resolveNativeRuntimeImpl }),
      { binary: fakeBinary, args: [cmd, 'status', '--json'], mode: 'direct', command: cmd },
    );
  }
  assert.deepEqual(
    seen.map((entry) => entry.command),
    [...DIRECT_NATIVE_CLI_COMMANDS],
  );
});

test('AIOS_CLI_FORCE_NODE=1 bypasses native passthrough cleanly', async () => {
  const fakeBinary = '/opt/aios/dist/native/aios-native';
  let spawnCalled = false;
  const result = await tryNativeCliPassthrough({
    argv: ['memo', 'list'],
    rootDir: '/opt/aios',
    projectRoot: '/work/proj',
    env: { AIOS_CLI_FORCE_NODE: '1' },
    resolveCliRuntimeImpl: () => ({ binary: fakeBinary, argsPrefix: ['cli'], target: 'linux-x64' }),
    resolveNativeRuntimeImpl: () => fakeBinary,
    spawnImpl: () => {
      spawnCalled = true;
    },
  });
  assert.deepEqual(result, { handled: false });
  assert.equal(spawnCalled, false);
});

test('Node-only commands and root help fall through cleanly to Node Commander', () => {
  const fakeBinary = '/opt/aios/dist/native/aios-native';
  const resolveCliRuntimeImpl = () => ({ binary: fakeBinary, argsPrefix: ['cli'], target: 'linux-x64' });
  const resolveNativeRuntimeImpl = () => fakeBinary;

  const nodeOnlyCommands = [
    'tui', 'model-router', 'refs', 'canvas', 'perception', 'skill', 'session',
    'interception', 'internal', 'rex', 'agents', 'status', 'hud', 'dream',
    'search', 'integration', 'learn-eval',
    'evolution', 'quality-gate', 'release-status', 'snapshot-rollback',
    '--help', '-h',
  ];

  const parityDeferredCommands = ['entropy-gc', 'judgment', 'clients'];

  for (const cmd of [...nodeOnlyCommands, ...parityDeferredCommands]) {
    assert.equal(
      resolveNativeCliInvocation({ argv: [cmd], rootDir: '/opt/aios', env: {}, resolveCliRuntimeImpl, resolveNativeRuntimeImpl }),
      null,
      `${cmd} must remain on Node Commander`,
    );
  }
  assert.equal(
    resolveNativeCliInvocation({ argv: [], rootDir: '/opt/aios', env: {}, resolveCliRuntimeImpl, resolveNativeRuntimeImpl }),
    null,
    'bare aios invocation must remain on Node Commander',
  );
});

test('missing native binary falls back cleanly to Node Commander', async () => {
  const result = await tryNativeCliPassthrough({
    argv: ['version'],
    rootDir: '/opt/missing',
    projectRoot: '/work/proj',
    env: {},
    resolveCliRuntimeImpl: () => null,
    resolveNativeRuntimeImpl: () => null,
  });
  assert.deepEqual(result, { handled: false });
});

test('tryNativeCliPassthrough passes windowsHide, AIOS_ROOT_DIR, AIOS_PROJECT_ROOT, and preserves exit code', async () => {
  const fakeBinary = '/opt/aios/dist/native/aios-native';
  let captured = null;
  const result = await tryNativeCliPassthrough({
    argv: ['standards', 'check', '--json'],
    rootDir: '/opt/aios',
    projectRoot: '/work/proj',
    env: { CUSTOM_VAR: 'ok' },
    resolveCliRuntimeImpl: () => ({ binary: fakeBinary, argsPrefix: ['cli'], target: 'linux-x64' }),
    spawnImpl: (binary, args, options) => {
      captured = { binary, args, options };
      const child = new EventEmitter();
      queueMicrotask(() => child.emit('close', 2, null));
      return child;
    },
  });
  assert.equal(result.handled, true);
  assert.equal(result.exitCode, 2);
  assert.equal(captured.binary, fakeBinary);
  assert.deepEqual(captured.args, ['cli', 'standards', 'check', '--json']);
  assert.equal(captured.options.windowsHide, true);
  assert.equal(captured.options.stdio, 'inherit');
  assert.equal(captured.options.env.AIOS_ROOT_DIR, '/opt/aios');
  assert.equal(captured.options.env.AIOS_PROJECT_ROOT, '/work/proj');
  assert.equal(captured.options.env.CUSTOM_VAR, 'ok');
});

test('tryNativeCliPassthrough forwards buffered hook stdin to the native child', async () => {
  const fakeBinary = '/opt/aios/dist/native/aios-native';
  let captured = null;
  let written = '';
  const result = await tryNativeCliPassthrough({
    argv: ['plan', 'hook-user-prompt'],
    rootDir: '/opt/aios',
    projectRoot: '/work/proj',
    env: {},
    stdinText: '{"cwd":"/work/proj"}',
    resolveCliRuntimeImpl: () => ({ binary: fakeBinary, argsPrefix: ['cli'], target: 'linux-x64' }),
    spawnImpl: (binary, args, options) => {
      captured = { binary, args, options };
      const child = new EventEmitter();
      child.stdin = {
        on() {},
        end(value) {
          written = value;
          queueMicrotask(() => child.emit('close', 0, null));
        },
      };
      return child;
    },
  });
  assert.equal(result.handled, true);
  assert.equal(result.exitCode, 0);
  assert.deepEqual(captured.options.stdio, ['pipe', 'inherit', 'inherit']);
  assert.equal(written, '{"cwd":"/work/proj"}');
});

test('end-to-end scripts/aios.mjs handles version with AIOS_CLI_FORCE_NODE=1 and without built native binary', () => {
  const sandbox = mkdtempSync(path.join(os.tmpdir(), 'aios-cli-passthrough-e2e-'));
  try {
    const forced = spawnSync(process.execPath, [cliPath, 'version'], {
      cwd: repoRoot,
      encoding: 'utf8',
      windowsHide: true,
      timeout: 30_000,
      env: {
        ...process.env,
        AIOS_PROJECT_ROOT: sandbox,
        AIOS_CLI_FORCE_NODE: '1',
      },
    });
    assert.equal(forced.error, undefined, forced.error?.message);
    assert.equal(forced.status, 0, forced.stderr);
    assert.match(forced.stdout, /^AIOS \d+/u);

    const normal = spawnSync(process.execPath, [cliPath, '--version'], {
      cwd: repoRoot,
      encoding: 'utf8',
      windowsHide: true,
      timeout: 30_000,
      env: {
        ...process.env,
        AIOS_PROJECT_ROOT: sandbox,
      },
    });
    assert.equal(normal.error, undefined, normal.error?.message);
    assert.equal(normal.status, 0, normal.stderr);
    assert.equal(normal.stdout.trim(), forced.stdout.trim());
  } finally {
    rmSync(sandbox, { recursive: true, force: true });
  }
});

test('end-to-end scripts/aios.mjs matches built aios-native output for Go-owned commands', {
  skip: !resolveCliRuntime(repoRoot) && 'requires built native aios-native binary',
}, () => {
  const runtime = resolveCliRuntime(repoRoot);
  const sandbox = mkdtempSync(path.join(os.tmpdir(), 'aios-cli-passthrough-native-'));
  try {
    for (const [args, nativeArgs] of [
      [['version'], [...runtime.argsPrefix, 'version']],
      [['memo', '--help'], [...runtime.argsPrefix, 'memo', '--help']],
      [['standards', '--help'], [...runtime.argsPrefix, 'standards', '--help']],
    ]) {
      const env = { ...process.env, AIOS_ROOT_DIR: repoRoot, AIOS_PROJECT_ROOT: sandbox };
      const viaNode = spawnSync(process.execPath, [cliPath, ...args], {
        cwd: repoRoot,
        encoding: 'utf8',
        windowsHide: true,
        timeout: 30_000,
        env,
      });
      const viaNative = spawnSync(runtime.binary, nativeArgs, {
        cwd: repoRoot,
        encoding: 'utf8',
        windowsHide: true,
        timeout: 30_000,
        env,
      });
      assert.equal(viaNode.error, undefined, viaNode.error?.message);
      assert.equal(viaNative.error, undefined, viaNative.error?.message);
      assert.equal(viaNode.status, viaNative.status, `exit code mismatch for ${args.join(' ')}`);
      assert.equal(viaNode.stdout, viaNative.stdout, `stdout mismatch for ${args.join(' ')}`);
    }
  } finally {
    rmSync(sandbox, { recursive: true, force: true });
  }
});
