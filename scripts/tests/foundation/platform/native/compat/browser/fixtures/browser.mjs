import assert from 'node:assert/strict';
import fs from 'node:fs/promises';
import path from 'node:path';
import { Channel } from './channel.mjs';
import { identity, sameIdentity } from './owned.mjs';

// Supplied context comes only from the fresh-source checker, not a binary CLI/env override.
export async function peer(context, implementation, profiles, extraEnv = {}) {
  const { owned, root, binary, env } = context;
  const workspace = path.join(owned.directory, `workspace-${implementation}-${owned.children.length}`);
  const profileRoot = path.join(workspace, 'profiles');
  await fs.mkdir(path.join(workspace, 'config'), { recursive: true });
  await fs.writeFile(path.join(workspace, 'config/browser-profiles.json'), JSON.stringify({ profiles }));
  const executable = implementation === 'native' ? binary : process.execPath;
  const argv = implementation === 'native' ? ['browser'] : [path.join(root, 'mcp-server/node_modules/tsx/dist/cli.mjs'), path.join(root, 'mcp-server/src/index.ts')];
  const child = await owned.spawn(executable, argv, {
    cwd: workspace,
    env: { ...env, AIOS_WORKSPACE_ROOT: workspace, AIOS_BROWSER_PROFILE_ROOT: profileRoot, REXCIL_HOME: path.join(workspace, 'rexcil'),
      BROWSER_ACTION_PACING: '0', BROWSER_HEADLESS: '1', BROWSER_REQUIRE_CDP: '0', MCP_HTTP: '0', ...extraEnv },
  });
  child.stderr.resume();
  const channel = new Channel(child);
  if (extraEnv.MCP_HTTP === '1') {
    owned.own({ async close() {
      const row = owned.children.find(value => value.child === child);
      if (!row.joined && sameIdentity(row.original, await identity(row.pid))) child.kill('SIGTERM');
      await row.closed;
      // Fixture teardown only. Windows TerminateProcess is not evidence of SIGTERM handling.
    } });
  } else owned.own(channel);
  await channel.initialize();
  let nextID = 0;
  return {
    child, channel, workspace, profileRoot,
    async call(name, args = {}, timeout = 40000) {
      const row = await channel.tool(`fixture-${++nextID}`, name, args, timeout);
      assert.equal(row.isError, undefined, `${implementation} ${name}: ${JSON.stringify(row.value)}`);
      return row.value;
    },
    async error(name, args = {}) {
      const row = await channel.tool(`fixture-${++nextID}`, name, args);
      assert.equal(row.isError, true);
      assert.deepEqual(Object.keys(row.value), ['error']);
      return row.value.error;
    },
  };
}

export async function installedChromium(context) {
  const { root } = context;
  const { createRequire } = await import('node:module');
  const require = createRequire(path.join(root, 'mcp-server/package.json'));
  const candidates = [process.env.BROWSER_EXECUTABLE_PATH];
  if (process.platform === 'win32') candidates.push(
    path.join(process.env.PROGRAMFILES ?? 'C:/Program Files', 'Google/Chrome/Application/chrome.exe'),
    path.join(process.env.PROGRAMFILES ?? 'C:/Program Files', 'Microsoft/Edge/Application/msedge.exe'));
  if (process.platform === 'linux') candidates.push('/usr/bin/google-chrome', '/usr/bin/chromium', '/usr/bin/chromium-browser');
  candidates.push(require('playwright').chromium.executablePath());
  for (const candidate of candidates.filter(Boolean)) {
    try { const stat = await fs.stat(candidate); if (stat.isFile()) return candidate; } catch {}
  }
  throw Object.assign(new Error('installed Chromium unavailable; no download or skip permitted'), { code: 'BROWSER_PREREQUISITE' });
}
