import assert from 'node:assert/strict';
import { spawnSync } from 'node:child_process';
import { access, mkdir, mkdtemp, rm, writeFile } from 'node:fs/promises';
import os from 'node:os';
import path from 'node:path';
import test, { before } from 'node:test';
import { binary, cleanup, connect, root } from '../mcp-client.mjs';
import { shrinkToolOutput } from '../../../../../lib/foundation/interception/transport/shell/output-shrinker.mjs';
import { createInterceptionEngine } from '../../../../../lib/foundation/interception/runtime/core/engine.mjs';

const responseBound = 2000;
const clock = '2026-11-27T00:00:00.000Z';
before(() => access(binary)); // Missing binary is infrastructure failure, never a skip/build.

async function workspace(t) {
  const temporaryRoot = process.platform === 'win32' ? path.join(os.tmpdir(), 'opencode') : os.tmpdir();
  await mkdir(temporaryRoot, { recursive: true });
  const directory = await mkdtemp(path.join(temporaryRoot, 'aios-interception-followup-'));
  cleanup(t, () => rm(directory, { recursive: true, force: true }));
  await writeFile(path.join(directory, 'fixture.cjs'), `
    const mode = process.argv[2] ?? '';
    process.stdout.write('OUT:' + mode + ':中文😀\\n');
    if (mode.startsWith('error')) {
      process.stderr.write('ERR:' + mode + ':中文😀\\n');
      process.exitCode = 7;
    }
  `);
  const quote = value => "'" + value.replaceAll("'", "'\\''") + "'";
  await writeFile(path.join(directory, process.platform === 'win32' ? 'fixture.cmd' : 'fixture.sh'),
    process.platform === 'win32'
      ? `@echo off\r\n"${process.execPath}" "%~dp0fixture.cjs" %*\r\n`
      : `#!/bin/sh\nexec ${quote(process.execPath)} ./fixture.cjs "$@"\n`, { mode: 0o755 });
  return directory;
}

function connection(t, implementation, directory) {
  const env = { ...process.env, AIOS_HOME: directory, AIOS_PROJECT_STATE_DIR: '', AIOS_INTERCEPTION_METRICS: '0' };
  if (implementation === 'JS') return connect(t, { command: process.execPath, cwd: root, env,
    args: [path.join(root, 'scripts/aios-mcp-proxy.mjs'), '--workspace', directory, '--',
      process.execPath, path.join(root, 'scripts/shell-mcp-server.mjs')] });
  return connect(t, { cwd: root, env, args: implementation === 'native-direct' ? ['shell']
    : ['proxy', '--workspace', directory, '--', binary, 'shell'] });
}

async function close(client) {
  await client.close();
  assert.equal(await client.closed, 0, client.stderr);
}

async function commands(t, implementation, values) {
  const directory = await workspace(t);
  const client = connection(t, implementation, directory);
  try {
    assert.equal((await client.request('init', 'initialize')).result.serverInfo.name, 'aios-shell');
    const results = [];
    for (const command of values) {
      const response = await client.request(`command-${results.length}`, 'tools/call', {
        name: 'aios_shell', arguments: { command, cwd: directory, timeout: 2000 },
      });
      results.push({ error: response.error ?? null, content: response.result?.content ?? null });
    }
    return results;
  } finally { await close(client); }
}

const command = mode => `${process.platform === 'win32' ? 'fixture.cmd' : './fixture.sh'} ${mode}`;
const content = mode => [{ type: 'text', text: mode === 'error'
  ? 'Exit code: 7\nERR:error:中文😀\n\nOUT:error:中文😀\n' : 'OUT:normal:中文😀\n' }];
const wraps = [
  { name: 'ordinary ECMAScript spaces', apply: value => ` \t\u00a0${value}\u2003 `, strips: true },
  { name: 'BOM', apply: value => `\ufeff${value}\ufeff`, strips: true },
  { name: 'NEL remains literal', apply: value => `\u0085${value}\u0085`, strips: false },
];

for (const wrap of wraps) test(`P4 ${wrap.name}: exact successful and nonzero Shell content`, { timeout: 30000 }, async t => {
  const modes = ['normal', 'error'];
  const wrapped = modes.map(mode => wrap.apply(command(mode)));
  let expected;
  await t.test('JS source controls: ordinary output, exit7 and actual wrapped commands', async oracle => {
    for (const [index, value] of wrapped.entries()) {
      assert.equal(value.trim(), wrap.strips ? command(modes[index]) : value);
    }
    const ordinary = await commands(oracle, 'JS', modes.map(command));
    assert.deepEqual(ordinary, modes.map(mode => ({ error: null, content: content(mode) })));
    const observed = await commands(oracle, 'JS', wrapped);
    if (wrap.strips) assert.deepEqual(observed, ordinary);
    else assert.notDeepEqual(observed, ordinary, 'Literal NEL must not become the stripped command');
    expected = observed;
    oracle.diagnostic(JSON.stringify({ commands: wrapped, expected }));
  });
  for (const [index, mode] of modes.entries()) await t.test(`native ${mode} matches shipped JS`, async native => {
    assert.ok(expected, 'Authentic JS baseline must finish first');
    const actual = await commands(native, 'native-fused', [wrapped[index]]);
    assert.deepEqual(actual[0], expected[index]);
  });
});

test('P4 raw validation precedes trimming: empty, BOM-only and NEL-only', { timeout: 30000 }, async t => {
  const values = ['', '\ufeff', '\u0085'];
  let expected;
  await t.test('JS preserves raw-empty error and executes both nonempty character inputs', async oracle => {
    const observed = await commands(oracle, 'JS', values);
    assert.deepEqual(observed[0], { error: { code: -32602, message: 'Missing or invalid "command" parameter' }, content: null });
    assert.equal(values[1].trim(), '');
    assert.equal(values[2].trim(), values[2]);
    assert.equal(observed[1].error, null);
    assert.equal(observed[2].error, null);
    expected = observed;
    oracle.diagnostic(JSON.stringify({ commands: values, expected }));
  });
  for (const [index, name] of ['raw empty', 'BOM-only', 'NEL-only'].entries()) {
    await t.test(`native ${name} matches actual JS validation/execution`, async native => {
      assert.ok(expected, 'Authentic JS baseline must finish first');
      assert.deepEqual((await commands(native, 'native-fused', [values[index]]))[0], expected[index]);
    });
  }
});

// Reuse the existing connection's response framing/lifecycle; only control input bytes.
function expectResponse(client, id) {
  assert.equal(client.pending.has(id), false);
  return new Promise((resolve, reject) => {
    const timer = setTimeout(() => {
      client.pending.delete(id);
      reject(new Error(`Complete frame ${id} produced no reply within ${responseBound}ms while stdin remained open`));
    }, responseBound);
    client.pending.set(id, {
      resolve: value => { clearTimeout(timer); resolve(value); },
      reject: error => { clearTimeout(timer); reject(error); },
    });
  });
}

async function framing(t, implementation, scenario) {
  const directory = await workspace(t);
  const client = connection(t, implementation, directory);
  let output = '';
  client.child.stdout.on('data', value => { output += value; });
  try {
    assert.deepEqual((await client.request('ready', 'ping')).result, {});
    for (const id of ['first', 'second']) {
      const reply = expectResponse(client, id);
      const frame = JSON.stringify({ jsonrpc: '2.0', id, method: 'ping' });
      if (scenario.final && id === 'second') client.child.stdin.end(frame);
      else client.child.stdin.write(frame + scenario.separator);
      const response = await reply; // CR must complete now, without waiting for EOF or a later LF.
      assert.deepEqual(response, { jsonrpc: '2.0', id, result: {} });
      if (scenario.split) client.child.stdin.write('\n'); // Reply gates the second CRLF write.
    }
  } finally { await close(client); }
  const messages = output.split('\n').filter(Boolean).map(line => JSON.parse(line));
  assert.deepEqual(messages.map(message => message.id), ['ready', 'first', 'second'], 'No duplicate/merged response after split or empty separators');
}

for (const scenario of [
  { name: 'LF', separator: '\n' },
  { name: 'CRLF', separator: '\r\n' },
  { name: 'bare CR emits before EOF', separator: '\r' },
  { name: 'multiple CR separators', separator: '\r\r\r' },
  { name: 'split CRLF across writes', separator: '\r', split: true },
  { name: 'final unterminated message', separator: '\n', final: true },
]) test(`P5 ${scenario.name}`, { timeout: 15000 }, async t => {
  for (const implementation of ['JS', 'native-direct', 'native-fused']) {
    await t.test(`${implementation} real stdio replies with exact IDs`, child => framing(child, implementation, scenario));
  }
});

function transform(operation, input, directory) {
  const result = spawnSync(binary, ['interception', operation, '--workspace', directory], {
    cwd: root, env: { ...process.env, AIOS_PROJECT_STATE_DIR: '' }, input: JSON.stringify(input),
    encoding: 'utf8', windowsHide: true, timeout: 5000, maxBuffer: 1024 * 1024,
  });
  assert.equal(result.error, undefined, result.error?.message);
  assert.equal(result.signal, null);
  return result;
}

function commandError(actual, expectedError) {
  assert.equal(actual.status, 1, 'The public command must fail, without a usage/transport error');
  assert.equal(actual.stdout, '', 'No successful JSON on the error path');
  // main.go:52 reports propagated domain errors once through its existing JSON logger.
  const diagnostic = JSON.parse(actual.stderr);
  assert.equal(diagnostic.error, expectedError);
  assert.equal(diagnostic.msg, 'native command stopped');
}

test('P6 nonempty shrink rejects explicit null thresholds', async t => {
  const input = { raw: 'one\ntwo\nthree', exitCode: 0, thresholds: null };
  let expectedError;
  await t.test('authentic JS export throws at the null threshold object', () => {
    assert.throws(() => shrinkToolOutput(input.raw, input), error => {
      expectedError = error.message;
      return error instanceof TypeError && expectedError === "Cannot read properties of null (reading 'maxErrorLines')";
    });
  });
  await t.test('native public interception command fails instead of returning a successful shrink', async native => {
    assert.ok(expectedError);
    const actual = transform('shrink', input, await workspace(native));
    native.diagnostic(JSON.stringify({ input, expectedError, exit: actual.status, stdout: actual.stdout, stderr: actual.stderr }));
    commandError(actual, expectedError);
  });
});

for (const input of [{ raw: '', thresholds: null }, { raw: 'one\ntwo\nthree' },
  { raw: 'one\ntwo\nthree', thresholds: { maxSummaryLines: null } }]) {
  test(`P6 existing shrink control ${JSON.stringify(input)}`, async t => {
    const expected = shrinkToolOutput(input.raw, input);
    const actual = transform('shrink', input, await workspace(t));
    assert.equal(actual.status, 0, actual.stderr);
    assert.deepEqual(JSON.parse(actual.stdout), expected);
  });
}

test('P6 engine threshold overlay preserves null and omitted defaults separately from shrink', async t => {
  const directory = await workspace(t);
  const request = { kind: 'shell', payload: { stdout: 'one\ntwo\nthree', exitCode: 0 } };
  for (const options of [{}, { thresholds: null }, { thresholds: { maxSummaryLines: 1 } }]) {
    const expected = await createInterceptionEngine({ workspaceRoot: directory, now: () => new Date(clock), ...options }).interceptToolResult(request);
    const actual = transform('tool-result', { request, now: clock, ...options }, directory);
    assert.equal(actual.status, 0, actual.stderr);
    assert.deepEqual(JSON.parse(actual.stdout), expected);
  }
});

test('S2 supplemental lexical/coercion parity through public shrink limits', async t => {
  const directory = await workspace(t);
  const values = ['2', ' 2 ', '\ufeff2\ufeff', '\u00852\u0085', '\u00a02\u00a0', '\u20032\u2029',
    '0b10', '0o2', '0x2', '+0x2', '-0b10', '0b2', '0o8', '0x', '2e0', '2.8', '.2e1',
    'Infinity', '+Infinity', '-Infinity', 'infinity', 'Inf', '1e400', '-1e400', '1_0', 'NaN',
    '', '-0', '0', '-1', null, false, true, [], ['2'], {}, { toString: null }];
  let comparisons = 0;
  for (const value of values) {
    const input = { raw: 'first\nsecond\nthird', exitCode: 0, thresholds: { maxSummaryLines: value } };
    let expected;
    let expectedError;
    try { expected = shrinkToolOutput(input.raw, input); } catch (error) { expectedError = error.message; }
    const actual = transform('shrink', input, directory);
    if (expectedError) {
      commandError(actual, expectedError);
    } else {
      assert.equal(actual.status, 0, actual.stderr);
      assert.deepEqual(JSON.parse(actual.stdout), expected, JSON.stringify(value));
    }
    comparisons++;
  }
  t.diagnostic(JSON.stringify({ publicLexicalComparisons: comparisons, node: process.version }));
});
