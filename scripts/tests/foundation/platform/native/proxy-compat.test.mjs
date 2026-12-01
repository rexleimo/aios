import assert from 'node:assert/strict';
import { access, mkdir, mkdtemp, rm, writeFile } from 'node:fs/promises';
import os from 'node:os';
import path from 'node:path';
import test from 'node:test';
import { setTimeout as delay } from 'node:timers/promises';
import { binary, cleanup, connect, root } from './mcp-client.mjs';

const responseLimit = 1500;
const stdoutBytes = [0xff, 0xff, 0x4f, 0xe2, 0x82];
const stderrBytes = [0xac, 0xff, 0xff, 0x45];
const outText = Buffer.from(stdoutBytes).toString('utf8');
const errText = Buffer.from(stderrBytes).toString('utf8');
const fixtureSource = `
  const fs = require('node:fs');
  const mode = process.argv[2];
  const out = ['hold', 'stderr'].includes(mode) ? [] : ${JSON.stringify(stdoutBytes)};
  const err = ['hold', 'stdout'].includes(mode) ? [] : ${JSON.stringify(stderrBytes)};
  process.stdout.write(Buffer.from(out), () => process.stderr.write(Buffer.from(err), () => {
    fs.writeFileSync('ready', 'ready');
    if (mode === 'hold' || mode === 'cancel') setInterval(() => {}, 1000);
    else process.exitCode = mode === 'error' ? 7 : 0;
  }));
`;

async function fixture(t, implementation) {
  const temporaryRoot = process.platform === 'win32' ? path.join(os.tmpdir(), 'opencode') : os.tmpdir();
  await mkdir(temporaryRoot, { recursive: true });
  const workspace = await mkdtemp(path.join(temporaryRoot, 'aios-proxy-compat-'));
  cleanup(t, () => rm(workspace, { recursive: true, force: true }));
  await writeFile(path.join(workspace, 'fixture.cjs'), fixtureSource);
  const windows = process.platform === 'win32';
  const wrapper = windows ? 'fixture.cmd' : 'fixture.sh';
  const quote = value => `'${value.replaceAll("'", "'\\''")}'`;
  await writeFile(path.join(workspace, wrapper), windows
    ? `@echo off\r\n"${process.execPath}" "%~dp0fixture.cjs" %*\r\n`
    : `#!/bin/sh\nexec ${quote(process.execPath)} ./fixture.cjs "$@"\n`, { mode: 0o755 });
  const env = { ...process.env, AIOS_HOME: workspace, AIOS_PROJECT_STATE_DIR: '', AIOS_INTERCEPTION_METRICS: '0' };
  const connection = connect(t, implementation === 'native'
    ? { args: ['proxy', '--workspace', workspace, '--', binary, 'shell'], cwd: root, env }
    : { command: process.execPath, args: [path.join(root, 'scripts/aios-mcp-proxy.mjs'), '--workspace', workspace,
      '--', process.execPath, path.join(root, 'scripts/shell-mcp-server.mjs')], cwd: root, env });
  const initialized = await connection.request('initialize', 'initialize');
  assert.equal(initialized.result.serverInfo.name, 'aios-shell');
  return { connection, workspace, command: mode => `${windows ? '' : './'}${wrapper} ${mode}` };
}

// Preserve raw ID spellings without changing the existing helper's lifecycle.
function requestWire(connection, wireID, params) {
  const id = JSON.parse(wireID);
  assert.equal(connection.pending.has(id), false);
  return new Promise((resolve, reject) => {
    const timer = setTimeout(() => {
      connection.pending.delete(id);
      reject(new Error('Raw-ID tools/call timed out'));
    }, 10000);
    connection.pending.set(id, {
      resolve: value => { clearTimeout(timer); resolve(value); },
      reject: error => { clearTimeout(timer); reject(error); },
    });
    connection.child.stdin.write(`{"jsonrpc":"2.0","id":${wireID},"method":"tools/call","params":${JSON.stringify(params)}}\n`);
  });
}

function cancelWire(connection, wireID) {
  connection.child.stdin.write(`{"jsonrpc":"2.0","method":"notifications/cancelled","params":{"requestId":${wireID}}}\n`);
}

async function within(promise, milliseconds = responseLimit) {
  let timer;
  try {
    return await Promise.race([promise, new Promise(resolve => { timer = setTimeout(() => resolve(null), milliseconds); })]);
  } finally {
    clearTimeout(timer);
  }
}

async function ready(workspace) {
  const deadline = Date.now() + 5000;
  while (Date.now() < deadline) {
    try { await access(path.join(workspace, 'ready')); return; } catch (error) {
      if (error.code !== 'ENOENT') throw error;
    }
    await delay(10);
  }
  assert.fail('Real command did not reach readiness within 5000ms');
}

async function close(connection) {
  await connection.close();
  assert.equal(await connection.closed, 0, connection.stderr);
}

const identities = [
  { name: 'numeric spelling', call: '1e0', equivalent: '1', wrong: '"1"' },
  { name: 'UTF16 escaped spelling', call: '"\\u0061\\ud800"', equivalent: '"a\\uD800"', wrong: 'null' },
  { name: 'string versus numeric control', call: '"1"', equivalent: '"1"', wrong: '1' },
];

async function cancellationCase(t, implementation, identity) {
  const { connection, workspace, command } = await fixture(t, implementation);
  try {
    let settled = false;
    const held = requestWire(connection, identity.call, {
      name: 'aios_shell', arguments: { command: command('hold'), cwd: workspace, timeout: 15000 },
    }).then(value => { settled = true; return value; });
    held.catch(() => {});
    await ready(workspace);
    assert.deepEqual((await connection.request('control', 'ping')).result, {});
    cancelWire(connection, identity.wrong);
    assert.equal((await connection.request(null, 'ping')).id, null);
    await delay(100);
    assert.equal(settled, false, 'Different typed/null ID cancelled the held command');
    cancelWire(connection, identity.equivalent);
    const equivalent = await within(held);
    if (!equivalent) cancelWire(connection, identity.call);
    const completed = equivalent || await within(held);
    assert.ok(completed, 'Original-spelling cancellation must settle the real command');
    assert.equal(completed.id, JSON.parse(identity.call));
    assert.match(completed.result.content[0].text, /^Command cancelled by client interrupt\n/u);
    return { name: identity.name, equivalentCancelled: equivalent !== null, typedControl: true, exactSpellingControl: true };
  } finally {
    await close(connection);
  }
}

test('P1 fused Shell cancellation uses typed JSON identity, independent of wire spelling', { timeout: 45000 }, async t => {
  const expected = [];
  await t.test('shipped JS public counterpart passes every identity and type control', async legacy => {
    for (const identity of identities) {
      const observation = await cancellationCase(legacy, 'legacy', identity);
      assert.equal(observation.equivalentCancelled, true, identity.name);
      expected.push(observation);
      legacy.diagnostic(JSON.stringify(observation));
    }
  });
  assert.equal(expected.length, identities.length, 'Legacy identity baseline must complete');
  const actual = [];
  for (const identity of identities) actual.push(await cancellationCase(t, 'native', identity));
  t.diagnostic(JSON.stringify({ native: actual }));
  assert.deepEqual(actual, expected, 'P1 native cancellation must match the shipped JS identity baseline');
});

async function largeFrame(t, implementation) {
  const { connection } = await fixture(t, implementation);
  const params = { padding: 'x'.repeat(4 * 1024 * 1024 + 32) };
  assert.ok(Buffer.byteLength(JSON.stringify({ jsonrpc: '2.0', id: 'large', method: 'tools/list', params })) > 4 * 1024 * 1024);
  let response;
  let transportError = null;
  try {
    response = await connection.request('large', 'tools/list', params);
  } catch (error) {
    transportError = error.message;
  } finally {
    await connection.close();
  }
  return { tools: response?.result?.tools ?? null, rpcError: response?.error ?? null, transportError, exitCode: await connection.closed };
}

test('P2 fused Shell tools/list accepts a newline frame above four MiB', { timeout: 45000 }, async t => {
  let expected;
  await t.test('shipped JS public counterpart accepts the same large frame', async legacy => {
    expected = await largeFrame(legacy, 'legacy');
    assert.equal(expected.tools?.[0]?.name, 'aios_shell');
    assert.equal(expected.rpcError, null);
    assert.equal(expected.transportError, null);
    assert.equal(expected.exitCode, 0);
  });
  assert.ok(expected?.tools, 'Legacy large-frame baseline must complete');
  const actual = await largeFrame(t, 'native');
  t.diagnostic(JSON.stringify({ native: { ...actual, tools: actual.tools?.map(tool => tool.name) ?? null } }));
  assert.deepEqual(actual, expected, 'P2 native built-in Shell must preserve the JS large-frame catalog and clean EOF');
});

const modes = ['stdout', 'stderr', 'normal', 'error', 'cancel'];
function expectedContent(mode) {
  if (mode === 'stdout') return [{ type: 'text', text: outText }];
  if (mode === 'error') return [{ type: 'text', text: `Exit code: 7\n${errText}\n${outText}` }];
  if (mode === 'cancel') return [{ type: 'text', text: `Command cancelled by client interrupt\n${outText}${errText}` }];
  return [{ type: 'text', text: mode === 'stderr' ? '' : outText }, { type: 'text', text: `[stderr] ${errText}` }];
}

async function emittedContent(t, implementation, mode) {
  const { connection, workspace, command } = await fixture(t, implementation);
  try {
    const result = connection.request('emission', 'tools/call', {
      name: 'aios_shell', arguments: { command: command(mode), cwd: workspace, timeout: 15000 },
    });
    result.catch(() => {});
    if (mode === 'cancel') {
      await ready(workspace);
      assert.deepEqual((await connection.request('control', 'ping')).result, {});
      await delay(200);
      cancelWire(connection, '"emission"');
    }
    const response = await result;
    assert.equal(response.error, undefined);
    return { mode, content: response.result.content };
  } finally {
    await close(connection);
  }
}

test('P3 fused Shell preserves Node UTF8 decoding on each stream before composition', { timeout: 45000 }, async t => {
  const expected = modes.map(mode => ({ mode, content: expectedContent(mode) }));
  await t.test('shipped JS public counterpart matches exact Node Buffer bytes in all five paths', async legacy => {
    for (const expectation of expected) {
      const observation = await emittedContent(legacy, 'legacy', expectation.mode);
      assert.deepEqual(observation, expectation);
      legacy.diagnostic(JSON.stringify({ mode: observation.mode, content: observation.content }));
    }
  });
  const actual = [];
  for (const mode of modes) actual.push(await emittedContent(t, 'native', mode));
  t.diagnostic(JSON.stringify({ native: actual }));
  assert.deepEqual(actual, expected, 'P3 native stdout/stderr normal, error and cancellation content must match Node Buffer decoding');
});
