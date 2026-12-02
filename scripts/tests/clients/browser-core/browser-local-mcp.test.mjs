import assert from 'node:assert/strict';
import { spawnSync } from 'node:child_process';
import { copyFile, mkdir, mkdtemp, readFile, writeFile } from 'node:fs/promises';
import os from 'node:os';
import path from 'node:path';
import test from 'node:test';

import {
  buildBrowserMcpServer,
  buildLocalBrowserMcpServer,
  buildPreferredMcpServer,
} from '../../../lib/tooling/components/browser/mcp/mcp-server-builders.mjs';
import { ensurePiBrowserMcpServer, installBrowserMcp } from '../../../lib/tooling/components/browser/lifecycle/install.mjs';
import { doctorBrowserMcp } from '../../../lib/tooling/components/browser/lifecycle/doctor.mjs';
import { isBrowserMcpRuntimeInstalled } from '../../../lib/tooling/components/browser/runtime/runtime-readiness.mjs';
import { resolveLocalBrowserMcpScript } from '../../../lib/tooling/components/browser/runtime/runtime-paths.mjs';
import { isManagedBrowserMcpEntry } from '../../../lib/clients/mcp/entry-classes.mjs';
import { installSelectorArtifact } from '../../foundation/platform/native/compat/auth/fixtures/artifact.mjs';

test('local browser MCP uses the platform-neutral Node entrypoint', async () => {
  const rootDir = await mkdtemp(path.join(os.tmpdir(), 'aios-local-browser-mcp-'));
  const entry = buildLocalBrowserMcpServer(rootDir, {
    env: {
      AIOS_BROWSER_USE_REPO: '/missing/ai-browser-book',
      BROWSER_USE_CDP_URL: 'http://127.0.0.1:9222',
    },
  }, {
    platform: 'linux',
    nodeCommand: '/custom/node',
  });

  assert.equal(entry.type, 'stdio');
  assert.equal(entry.command, '/custom/node');
  assert.deepEqual(entry.args, [resolveLocalBrowserMcpScript(rootDir)]);
  // 中文注释：必须不钉 cwd——注册时把 CWD 指到安装树，等于这个服务一起进程就在给下一次
  // `aios update` 上锁（Windows 上目录改名只被“某进程 CWD 在子树内”拦住）。
  assert.equal('cwd' in entry, false, 'browser MCP 注册不得钉 cwd');
  assert.equal(entry.env.BROWSER_USE_CDP_URL, 'http://127.0.0.1:9222');
  assert.equal('AIOS_BROWSER_USE_REPO' in entry.env, false);
});

test('preferred browser MCP falls back locally on any platform when external repo is absent', async () => {
  const rootDir = await mkdtemp(path.join(os.tmpdir(), 'aios-browser-fallback-'));

  for (const platform of ['win32', 'darwin', 'linux']) {
    const entry = buildPreferredMcpServer(rootDir, {}, {
      platform,
      nodeCommand: `/node/${platform}`,
    });

    assert.equal(entry.command, `/node/${platform}`);
    assert.deepEqual(entry.args, [resolveLocalBrowserMcpScript(rootDir)]);
    assert.equal('cwd' in entry, false, `${platform} 上也不得钉 cwd`);
  }
});

test('preferred browser MCP ignores retired external checkouts', async () => {
  const rootDir = await mkdtemp(path.join(os.tmpdir(), 'aios-browser-retired-external-'));
  const repoDir = path.join(rootDir, 'ai-browser-book');
  await mkdir(path.join(repoDir, 'mcp-browser-use'), { recursive: true });
  await writeFile(path.join(repoDir, 'mcp-browser-use', 'pyproject.toml'), '[project]\nname = "mcp-browser-use"\n');

  const entry = buildPreferredMcpServer(rootDir, {
    env: { AIOS_BROWSER_USE_REPO: repoDir },
  }, {
    platform: 'linux',
  });

  assert.equal(entry.command, 'node');
  assert.deepEqual(entry.args, [resolveLocalBrowserMcpScript(rootDir)]);
  assert.equal(entry.env.AIOS_BROWSER_USE_REPO, undefined);
});

test('browser install uses pure-Go native browser MCP when available without mcp-server/', async () => {
  const rootDir = await mkdtemp(path.join(os.tmpdir(), 'aios-browser-install-local-'));
  const artifact = installSelectorArtifact(rootDir, { services: ['auth', 'browser', 'shell'], commands: ['cred'] });
  const localScript = resolveLocalBrowserMcpScript(rootDir);
  await mkdir(path.dirname(localScript), { recursive: true });
  await mkdir(path.join(rootDir, 'config'), { recursive: true });
  await writeFile(localScript, '#!/usr/bin/env node\n');
  await writeFile(path.join(rootDir, 'config', 'browser-profiles.json'), '{"profiles":{}}\n');

  const logs = [];
  const result = await installBrowserMcp({
    rootDir,
    mode: 'playwright',
    skipPlaywrightInstall: true,
    io: { log: (line) => logs.push(String(line)) },
    clientHomes: { codex: '', claude: '', gemini: '', opencode: '', pi: '' },
  });

  assert.equal(result.piBridge.status, 'skipped', 'injected empty homes must not touch the real Pi config');
  assert.equal(result.browserUseProjectDir, null);
  assert.equal(result.launcherPath, path.resolve(artifact.binary));
  assert.equal(logs.some((line) => line.includes('using native pure-Go browser MCP runtime')), true);
});

test('browser runtime readiness checks native browser binary or injected launcher probe', () => {
  const probed = [];
  const exists = (target) => {
    probed.push(target);
    return true;
  };
  assert.equal(isBrowserMcpRuntimeInstalled({ rootDir: '/aios', existsSync: exists }), true);
  assert.deepEqual(probed, [
    resolveLocalBrowserMcpScript('/aios'),
  ]);
  assert.equal(isBrowserMcpRuntimeInstalled({ rootDir: '/aios', existsSync: () => false }), false);
  assert.equal(isBrowserMcpRuntimeInstalled({ rootDir: '', existsSync: () => true }), false);
});

test('run-local-browser-mcp fails fast with build instructions when native browser binary is absent', async () => {
  const repoRoot = path.resolve(import.meta.dirname, '..', '..', '..', '..');
  const tempRoot = await mkdtemp(path.join(os.tmpdir(), 'aios-browser-launcher-failfast-'));
  await mkdir(path.join(tempRoot, 'scripts', 'lib', 'foundation', 'platform'), { recursive: true });
  await copyFile(
    path.join(repoRoot, 'scripts', 'run-local-browser-mcp.mjs'),
    path.join(tempRoot, 'scripts', 'run-local-browser-mcp.mjs'),
  );
  await copyFile(
    path.join(repoRoot, 'scripts', 'lib', 'foundation', 'platform', 'aios-runtime-root.mjs'),
    path.join(tempRoot, 'scripts', 'lib', 'foundation', 'platform', 'aios-runtime-root.mjs'),
  );
  await copyFile(
    path.join(repoRoot, 'scripts', 'lib', 'foundation', 'platform', 'native-runtime.mjs'),
    path.join(tempRoot, 'scripts', 'lib', 'foundation', 'platform', 'native-runtime.mjs'),
  );

  const result = spawnSync(process.execPath, [path.join(tempRoot, 'scripts', 'run-local-browser-mcp.mjs')], {
    cwd: tempRoot,
    encoding: 'utf8',
    windowsHide: true,
  });
  assert.notEqual(result.status, 0);
  assert.match(result.stderr, /node packages\/aios-native\/build\.mjs/u);
});

test('browser install advertises the browser server in the Pi-global mcp.json', async () => {
  const rootDir = await mkdtemp(path.join(os.tmpdir(), 'aios-pi-bridge-root-'));
  const piHome = await mkdtemp(path.join(os.tmpdir(), 'aios-pi-bridge-home-'));
  const logs = [];
  const result = await ensurePiBrowserMcpServer({ rootDir, piHome, io: { log: (line) => logs.push(String(line)) } });
  assert.equal(result.status, 'updated');
  assert.deepEqual(result.added, ['mcp-browser-use']);

  const saved = JSON.parse(await readFile(path.join(piHome, 'mcp.json'), 'utf8'));
  assert.deepEqual(Object.keys(saved.mcpServers), ['mcp-browser-use']);
  assert.deepEqual(saved.mcpServers['mcp-browser-use'], {
    command: 'node',
    args: [resolveLocalBrowserMcpScript(rootDir)],
    lifecycle: 'lazy',
  });

  const again = await ensurePiBrowserMcpServer({ rootDir, piHome, io: { log: () => {} } });
  assert.equal(again.status, 'present', 'idempotent on a second run');
});

test('missing Pi home skips the bridge instead of writing user config', async () => {
  const rootDir = await mkdtemp(path.join(os.tmpdir(), 'aios-pi-bridge-skip-'));
  const result = await ensurePiBrowserMcpServer({ rootDir, piHome: '', io: { log: () => {} } });
  assert.equal(result.status, 'skipped');
});

test('buildBrowserMcpServer, readiness, doctor, and entry classifier prefer aios-native browser while recognizing legacy fallback', async () => {
  const rootDir = await mkdtemp(path.join(os.tmpdir(), 'aios-native-browser-builder-'));
  const artifact = installSelectorArtifact(rootDir, { services: ['auth', 'browser', 'shell'], commands: ['cred'] });
  await mkdir(path.join(rootDir, 'config'), { recursive: true });
  await writeFile(path.join(rootDir, 'config', 'browser-profiles.json'), JSON.stringify({ profiles: { default: { cdpPort: 9222 } } }));

  const built = buildBrowserMcpServer(rootDir, {}, { nodeCommand: '/ignored/node' });
  assert.equal(built.command, artifact.binary);
  assert.deepEqual(built.args, ['browser']);
  assert.equal('cwd' in built, false);
  assert.equal(built.env.BROWSER_USE_CDP_URL, 'http://127.0.0.1:9222');
  assert.equal(isBrowserMcpRuntimeInstalled({ rootDir }), true);

  assert.equal(isManagedBrowserMcpEntry(built), true);
  assert.equal(isManagedBrowserMcpEntry({ type: 'local', command: [artifact.binary, 'browser'] }), true);
  assert.equal(isManagedBrowserMcpEntry({ command: 'node', args: [resolveLocalBrowserMcpScript(rootDir)] }), true);
  assert.equal(isManagedBrowserMcpEntry({ command: artifact.binary, args: ['shell'] }), false);
  assert.equal(isManagedBrowserMcpEntry({ command: 'node', args: ['/other/tool.mjs'] }), false);

  const logs = [];
  const report = await doctorBrowserMcp({
    rootDir,
    io: { log: (line) => logs.push(String(line)) },
    runtime: {
      platform: 'linux',
      commandExists: () => true,
      captureCommand: () => ({ status: 0, stdout: '24.0.0\n', stderr: '', error: null }),
      testPortOpen: async () => true,
    },
  });
  assert.equal(report.errors, 0, logs.join('\n'));
  assert.equal(report.effectiveWarnings, 0, logs.join('\n'));
  assert.match(logs.join('\n'), /native browser MCP binary found/u);
});
