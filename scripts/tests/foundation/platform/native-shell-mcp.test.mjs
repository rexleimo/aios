import assert from 'node:assert/strict';
import { mkdtemp, readFile, rm, writeFile } from 'node:fs/promises';
import os from 'node:os';
import path from 'node:path';
import test from 'node:test';

import { SHELL_TOOL } from '../../../shell-mcp-server.mjs';
import { binary, cleanup, connect, root, text } from './native/mcp-client.mjs';

const pause = (ms) => new Promise((resolve) => setTimeout(resolve, ms));

function quote(value) {
  return process.platform === 'win32' ? `"${value.replaceAll('"', '""')}"` : `'${value.replaceAll("'", "'\\''")}'`;
}

async function fixture(t) {
  const directory = await mkdtemp(path.join(os.tmpdir(), 'aios-native-mcp-'));
  cleanup(t, () => rm(directory, { recursive: true, force: true }));
  const file = path.join(directory, 'command with spaces.mjs');
  const pidFile = path.join(directory, 'descendant.pid');
  await writeFile(file, `
import { spawn } from 'node:child_process';
import { writeFileSync } from 'node:fs';
if (process.argv[2] === 'parent') {
  const child = spawn(process.execPath, [import.meta.filename, 'hold', process.argv[3]], { stdio: 'inherit', windowsHide: true });
  child.on('error', () => process.exit(2));
} else if (process.argv[2] === 'hold') {
  writeFileSync(process.argv[3], String(process.pid));
  setTimeout(() => {}, 60_000);
} else {
  process.stdout.write(JSON.stringify({ cwd: process.cwd(), value: process.argv[2] }));
}
`);
  return { directory, pidFile, command: (mode) => [process.execPath, file, mode, pidFile].map(quote).join(' ') };
}

async function waitPID(file) {
  for (let i = 0; i < 400; i += 1) {
    try {
      const pid = Number(await readFile(file, 'utf8'));
      if (pid > 0) return pid;
    } catch (error) {
      if (error.code !== 'ENOENT') throw error;
    }
    await pause(10);
  }
  throw new Error('Command descendant did not start');
}

async function gone(pid) {
  for (let i = 0; i < 200; i += 1) {
    try {
      process.kill(pid, 0);
      if (process.platform === 'linux') {
        const status = await readFile(`/proc/${pid}/status`, 'utf8');
        if (/^State:\s+Z/mu.test(status)) return;
      }
    } catch (error) {
      if (['ESRCH', 'ENOENT'].includes(error.code)) return;
      throw error;
    }
    await pause(10);
  }
  try { process.kill(pid, 'SIGKILL'); } catch {}
  assert.fail(`Descendant ${pid} survived native MCP cleanup`);
}

test('native MCP preserves initialize, tool schema, ping and error responses', async (t) => {
  const c = connect(t);
  const initialized = await c.request('init', 'initialize', { protocolVersion: '2024-11-05', capabilities: {}, clientInfo: { name: 'native-test', version: '1' } });
  assert.equal(initialized.result.serverInfo.name, 'aios-shell');
  assert.equal(initialized.result.protocolVersion, '2024-11-05');
  c.send({ jsonrpc: '2.0', method: 'notifications/initialized' });
  assert.deepEqual((await c.request(2, 'tools/list')).result.tools, [SHELL_TOOL]);
  assert.deepEqual((await c.request(0, 'ping')).result, {});
  assert.equal((await c.request(3, 'tools/call', { name: 'aios_shell', arguments: {} })).error.code, -32602);
  assert.equal((await c.request(4, 'tools/call', { name: 'unknown' })).error.code, -32601);
});

test('native MCP runs real commands with quoted paths, UTF-8 arguments and selected cwd', async (t) => {
  const f = await fixture(t);
  const c = connect(t);
  const result = await c.request(1, 'tools/call', { name: 'aios_shell', arguments: { command: f.command('你好 world'), cwd: f.directory } });
  assert.deepEqual(JSON.parse(text(result)), { cwd: f.directory, value: '你好 world' });
});

test('native MCP preserves stderr and nonzero exit codes', async (t) => {
  const c = connect(t);
  const result = text(await c.request(1, 'tools/call', { name: 'aios_shell', arguments: { command: 'echo err >&2 && echo out && exit 42' } }));
  assert.match(result, /Exit code: 42/u);
  assert.match(result, /err/u);
  assert.match(result, /out/u);
});

test('native MCP answers ping while a command runs and cancels its descendants', async (t) => {
  const f = await fixture(t);
  const c = connect(t);
  const running = c.request('command', 'tools/call', { name: 'aios_shell', arguments: { command: f.command('parent') } });
  const pid = await waitPID(f.pidFile);
  assert.deepEqual((await c.request('ping', 'ping')).result, {});
  c.send({ jsonrpc: '2.0', method: 'notifications/cancelled', params: { requestId: 'command' } });
  assert.match(text(await running), /Command cancelled by client interrupt/u);
  await gone(pid);
});

test('native MCP times out commands and cleans their descendant processes', async (t) => {
  const f = await fixture(t);
  const c = connect(t);
  const running = c.request(1, 'tools/call', { name: 'aios_shell', arguments: { command: f.command('parent'), timeout: 1000 } });
  const pid = await waitPID(f.pidFile);
  assert.match(text(await running), /Exit code: -1 \(timed out\)/u);
  await gone(pid);
});

test('native MCP transport EOF cancels commands and leaves no descendants', async (t) => {
  const f = await fixture(t);
  const c = connect(t);
  const running = c.request(1, 'tools/call', { name: 'aios_shell', arguments: { command: f.command('parent') } });
  const pid = await waitPID(f.pidFile);
  c.child.stdin.end();
  assert.match(text(await running), /Command cancelled by client interrupt/u);
  assert.equal(await c.closed, 0);
  await gone(pid);
});

test('native execution works through the existing AIOS compression proxy', async (t) => {
  const f = await fixture(t);
  const c = connect(t, {
    command: process.execPath,
    args: [path.join(root, 'scripts', 'aios-mcp-proxy.mjs'), '--workspace', f.directory, '--host', 'aios-shell', '--', binary, 'shell'],
    cwd: f.directory,
  });
  assert.equal((await c.request(1, 'initialize', { protocolVersion: '2024-11-05', capabilities: {}, clientInfo: { name: 'proxy-test', version: '1' } })).result.serverInfo.name, 'aios-shell');
  c.send({ jsonrpc: '2.0', method: 'notifications/initialized' });
  const result = await c.request(2, 'tools/call', { name: 'aios_shell', arguments: { command: 'echo native-proxy-ok' } });
  assert.match(text(result), /native-proxy-ok/u);
});

test('Windows Job Objects clean descendants when the MCP host is terminated', { skip: process.platform !== 'win32' }, async (t) => {
  const f = await fixture(t);
  const c = connect(t);
  const running = c.request(1, 'tools/call', { name: 'aios_shell', arguments: { command: f.command('parent') } });
  running.catch(() => {});
  const pid = await waitPID(f.pidFile);
  c.child.kill();
  await c.closed;
  await gone(pid);
});
