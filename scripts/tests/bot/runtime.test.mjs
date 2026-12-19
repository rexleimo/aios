import assert from 'node:assert/strict';
import { spawnSync } from 'node:child_process';
import test from 'node:test';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { stripWindowsBanner } from '../../lib/bot/runtime/backends/litebox.mjs';
import { autostart } from '../../lib/bot/runtime/autostart.mjs';
import { pluginCommand, runPlugin } from '../../lib/bot/runtime/plugins.mjs';
import { createStore } from '../../lib/bot/store.mjs';
import { createWorkerRunner } from '../../lib/bot/worker.mjs';

test('Worker completion waits for the proposed check and preserves the summary', async t => {
  const root = temporary(t);
  const store = createStore({ stateDir: root });
  const result = { type: 'result', summary: 'created example', command: ['node', '--check', 'example.js'] };
  const worker = { id: 'review', verified: true, permissionSeam: 'fixture', command: process.execPath,
    args: ['-e', 'console.log(JSON.stringify(' + JSON.stringify(result) + '))'] };
  const runner = createWorkerRunner({ store, projectDir: root, workers: [worker] });
  for (const decision of ['deny', 'fail', 'approve']) {
    fs.writeFileSync(path.join(root, 'example.js'), decision === 'fail' ? 'const =' : 'const ok = true');
    const task = { id: decision, title: 'check', prompt: 'check', workspace: root, workerId: worker.id,
      events: [], actions: [], result: null };
    store.state.tasks.push(task);
    await runner.startTaskTurn(task, 1);
    assert.equal(task.status, 'needs_you');
    assert.equal(task.result, null);
    assert.equal(store.state.memories.length, 0);
    await runner.approveTask(task.id, { approvalId: task.check.id, decision: decision === 'deny' ? 'deny' : 'approve' });
    assert.equal(task.status, { deny: 'cancelled', fail: 'failed', approve: 'completed' }[decision]);
    if (decision === 'approve') assert.match(task.result.summary, /created example/);
  }
  assert.equal(store.state.memories.length, 1);
});

function temporary(t) {
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'aios-bot-runtime-'));
  t.after(() => fs.rmSync(dir, { recursive: true, force: true }));
  return dir;
}

function cli(...args) {
  const output = spawnSync(process.execPath, ['scripts/aios.mjs', 'bot', ...args, '--json'], {
    encoding: 'utf8', windowsHide: true, timeout: 15000,
  });
  assert.equal(output.status, 0, output.stderr);
  return JSON.parse(output.stdout);
}

test('Bot exposes client admission, plugin inventory and login state', () => {
  const { workers } = cli('workers');
  for (const id of ['claude', 'codex']) {
    assert.equal(typeof workers.find(w => w.id === id)?.admitted, 'boolean');
  }
  assert.ok(Array.isArray(cli('plugin', 'list').plugins));
  assert.equal(typeof cli('autostart', 'status').enabled, 'boolean');
});

test('Login registration is opt-in, repeatable, and leaves unrelated files alone', t => {
  const root = temporary(t);
  for (const platform of process.platform === 'win32' ? ['darwin', 'win32'] : ['darwin']) {
    const options = {
      platform, home: root, appData: root, projectDir: path.join(root, 'A & B'),
      entry: path.resolve('scripts/aios-bot.mjs'), port: 17890, stateDir: root,
    };
    assert.equal(autostart('enable', { ...options, dryRun: true }).enabled, false);
    const item = autostart('enable', options);
    assert.equal(item.enabled, true);
    assert.equal(autostart('enable', options).change, false);
    assert.equal(autostart('status', options).matches, true);
    if (platform === 'darwin') assert.match(fs.readFileSync(item.path, 'utf8'), /A &amp; B/);
    assert.equal(autostart('disable', options).enabled, false);
    assert.equal(autostart('disable', options).change, false);
    fs.writeFileSync(item.path, 'foreign');
    assert.throws(() => autostart('disable', options));
    assert.equal(fs.readFileSync(item.path, 'utf8'), 'foreign');
  }
});

// Wasm modules export run() and send ASCII "OK" to an imported host function.
const output = 'AGFzbQEAAAABCAJgAX8AYAAAAhQBBGFpb3MLb3V0cHV0X2J5dGUAAAMCAQEHBwEDcnVuAAEKDgEMAEHPABAAQcsAEAAL';
const inbox = 'AGFzbQEAAAABCAJgAX8AYAAAAhMBBGFpb3MKaW5ib3hfYnl0ZQAAAwIBAQcHAQNydW4AAQoOAQwAQc8AEABBywAQAAs=';

test('Plugin pins the reviewed bytes and enforces grants in a separate process', async t => {
  const root = temporary(t);
  const file = path.join(root, 'plugin.json');
  const store = createStore({ stateDir: root });
  function write(id, module, permissions = []) {
    fs.writeFileSync(file, JSON.stringify({ id, module, permissions, runtime: 'wasm-v1' }));
    return cli('plugin', 'inspect', '--file', file);
  }
  const first = write('sample', output);
  write('sample', inbox);
  await assert.rejects(pluginCommand('install', { file, trust: first.sha256 }, root), /trust-required/);
  for (const [id, module, permissions] of [['sample', output], ['blocked', inbox], ['allowed', inbox, ['inbox.write']]]) {
    const { sha256 } = write(id, module, permissions);
    cli('plugin', 'install', '--file', file, '--trust', sha256, '--state-dir', root);
  }
  await assert.rejects(runPlugin(root, 'blocked', '', store), /permission-denied/);
  assert.equal(store.state.inbox.length, 0);
  await runPlugin(root, 'allowed', '', store);
  assert.equal(store.state.inbox[0].body, 'OK');
  const loop = Buffer.from('0061736d01000000010401600000030201000707010372756e00000a0901070003400c000b0b', 'hex');
  const pin = write('loop', loop.toString('base64'));
  await pluginCommand('install', { file, trust: pin.sha256 }, root);
  await assert.rejects(runPlugin(root, 'loop', '', store), /plugin-timeout/);
  assert.equal(await runPlugin(root, 'sample', '', store), 'OK');
  fs.appendFileSync(path.join(root, 'trusted-wasm', first.sha256 + '.json'), ' ');
  await assert.rejects(runPlugin(root, 'sample', '', store), /integrity-failed/);
  cli('plugin', 'remove', '--id', 'sample', '--state-dir', root);
  await assert.rejects(runPlugin(root, 'sample', '', store), /unavailable/);
});

test('Bot reports the Node and LiteBox plugin backends without running a guest', () => {
  const { runtimes } = cli('plugin', 'runtimes');
  assert.equal(runtimes['node-v1'].available, true);
  assert.equal(typeof runtimes['litebox-v1'].available, 'boolean');
  assert.equal(runtimes['wasm-v1'].available, true);
});

test('Node ESM runs as a separate unprivileged plugin with a bounded inbox', async t => {
  const root = temporary(t);
  const file = path.join(root, 'node.json');
  const store = createStore({ stateDir: root });
  async function install(id, source, permissions = []) {
    const module = Buffer.from(source).toString('base64');
    fs.writeFileSync(file, JSON.stringify({ id, module, runtime: 'node-v1', permissions }));
    const pin = await pluginCommand('inspect', { file }, root);
    await pluginCommand('install', { file, trust: pin.sha256 }, root);
  }
  await install('native', "export default (input, host) => { host.notify(input); return input.toUpperCase(); }", ['inbox.write']);
  assert.equal(await runPlugin(root, 'native', 'ok', store), 'OK');
  assert.equal(store.state.inbox.at(-1).body, 'ok');
  await install('nogrant', "export default (s, host) => host.notify(s)");
  await assert.rejects(runPlugin(root, 'nogrant', 'no', store), /plugin-permission-denied/);
  await install('limits', "export default () => [process.permission.has('fs.write'), process.permission.has('child'), Boolean(process.env.HOME)].join(',')");
  assert.equal(await runPlugin(root, 'limits'), 'false,false,false');
  await install('broken', 'export default () => { throw Error("internal"); }');
  await assert.rejects(runPlugin(root, 'broken'), /plugin-execution-failed/);
});

test('LiteBox strips only the Windows runner banner and preserves extra guest output', () => {
  const banner = 'System information.\r\n=> Max user address: 0x7ffffffeffff\r\n=> Min user address: 0x10000\r\n';
  assert.equal(stripWindowsBanner(banner + '{}'), '{}');
  assert.equal(stripWindowsBanner('other\n{}'), 'other\n{}');
  assert.equal(stripWindowsBanner(banner + '{}\n{}'), '{}\n{}');
});

test('LiteBox rejects malformed images and never runs an ELF without its runner', async t => {
  const root = temporary(t);
  const file = path.join(root, 'guest.json');
  const old = process.env.AIOS_LITEBOX_RUNNER;
  process.env.AIOS_LITEBOX_RUNNER = path.join(root, 'missing');
  t.after(() => {
    if (old !== undefined) process.env.AIOS_LITEBOX_RUNNER = old;
    else delete process.env.AIOS_LITEBOX_RUNNER;
  });
  const elf = Buffer.alloc(64);
  const write = () => fs.writeFileSync(file, JSON.stringify({
    id: 'guest', module: elf.toString('base64'), runtime: 'litebox-v1', permissions: [],
  }));
  write();
  await assert.rejects(pluginCommand('inspect', { file }, root), /invalid-litebox-image/);
  Buffer.from('7f454c460201', 'hex').copy(elf);
  elf.writeUInt16LE(2, 16);
  elf.writeUInt16LE(62, 18);
  write();
  const pin = await pluginCommand('inspect', { file }, root);
  await pluginCommand('install', { file, trust: pin.sha256 }, root);
  await assert.rejects(runPlugin(root, 'guest', ''), /plugin-litebox-(runner-not-configured|unsupported-platform)/);
});

test('Node syntax validation reports status without running the file', async t => {
  const { executeCheck } = await import('../../lib/bot/runtime/backends/checks.mjs');
  const root = temporary(t);
  const file = path.join(root, 'check.js');
  fs.writeFileSync(file, 'throw new Error("must not execute");');
  assert.equal((await executeCheck(['node', '--check', 'check.js'], root)).ok, true);
  fs.writeFileSync(file, 'const invalid = ;');
  assert.equal((await executeCheck(['node', '--check', 'check.js'], root)).ok, false);
  await assert.rejects(executeCheck(['git', 'status', '--short; echo no'], root), /not allowed/);
});
