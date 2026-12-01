import assert from 'node:assert/strict';
import { spawn } from 'node:child_process';
import { mkdir, mkdtemp, readFile, rm } from 'node:fs/promises';
import os from 'node:os';
import path from 'node:path';
import test, { describe } from 'node:test';
import { pathToFileURL } from 'node:url';
import { binary, cleanup, root } from '../../mcp-client.mjs';

const oracle = ['--import', pathToFileURL(path.join(root, 'mcp-server/node_modules/tsx/dist/loader.mjs')).href,
  path.join(root, 'mcp-server/src/contextdb/shell/cli.ts')];
const create = ['session:new', '--agent', 'review', '--project', 'p', '--goal', 'needle', '--session-id', 'review'];
const event = text => ['event:add', '--session', 'review', '--role', 'user', '--text', text];
const eventIds = ['review#1', 'review#2'];

async function runChild(executable, argv, options) {
  return new Promise(resolve => {
    const child = spawn(executable, argv, { ...options, windowsHide: true, stdio: ['ignore', 'pipe', 'pipe'] });
    const chunks = { stdout: [], stderr: [] }, lengths = { stdout: 0, stderr: 0 };
    let error;
    const fail = (message, code) => {
      error ??= Object.assign(new Error(message), { code });
      child.kill('SIGKILL');
    };
    const timer = setTimeout(() => fail('Owned process exceeded 10-second timeout', 'ETIMEDOUT'), 10000);
    for (const stream of ['stdout', 'stderr']) {
      child[stream].on('data', chunk => {
        const remaining = 1024 * 1024 - lengths[stream];
        if (remaining > 0) chunks[stream].push(chunk.subarray(0, remaining));
        lengths[stream] += Math.min(chunk.length, Math.max(0, remaining));
        if (chunk.length > remaining) fail(`Owned process ${stream} exceeded 1 MiB`, 'ENOBUFS');
      });
    }
    child.once('error', cause => { error ??= cause; });
    child.once('close', (status, signal) => {
      clearTimeout(timer);
      resolve({ status, signal, error, stdout: Buffer.concat(chunks.stdout).toString('utf8'), stderr: Buffer.concat(chunks.stderr).toString('utf8') });
    });
  });
}

async function fixture(t, group) {
  const temporaryRoot = process.platform === 'win32' && path.basename(os.tmpdir()).toLowerCase() !== 'opencode'
    ? path.join(os.tmpdir(), 'opencode') : os.tmpdir();
  await mkdir(temporaryRoot, { recursive: true });
  const base = await mkdtemp(path.join(temporaryRoot, 'aios-contextdb-unicode-'));
  const trace = [], pending = new Set(), controller = new AbortController();
  const signal = AbortSignal.any([t.signal, controller.signal]);
  cleanup(t, async () => {
    controller.abort();
    await Promise.allSettled([...pending]);
    await rm(base, { recursive: true, force: true });
    t.diagnostic(JSON.stringify({ kind: 'contextdb-unicode-trace', group, node: process.version, base, cleanup: true, pendingChildren: pending.size, trace }));
  });
  const instances = {};
  await Promise.all(['typescript', 'native'].map(async implementation => {
    const workspace = path.join(base, implementation), home = path.join(base, `${implementation}-home`);
    await Promise.all([mkdir(workspace), mkdir(home)]);
    const env = { ...process.env, AIOS_HOME: home, AIOS_PROJECT_STATE_DIR: '', AIOS_NO_WORKSPACE_REGISTRY: '1', NODE_NO_WARNINGS: '1',
      AIOS_ICU_LIBRARY_DIR: path.join(root, 'dist/native/icu', `${process.platform}-${process.arch}`) };
    if (implementation === 'native') {
      for (const key of Object.keys(env)) if (key.toUpperCase() === 'PATH') delete env[key];
      env.PATH = path.join(base, 'no-node-on-path');
    }
    const cli = async args => {
      const executable = implementation === 'native' ? binary : process.execPath;
      const argv = [...(implementation === 'native' ? ['contextdb'] : oracle), ...args, '--workspace', workspace];
      const task = runChild(executable, argv, { cwd: root, env, signal });
      pending.add(task);
      let child;
      try { child = await task; } finally { pending.delete(task); }
      trace.push({ implementation, executable, argv, nativeNodeExcluded: implementation === 'native',
        ...child, error: child.error ? { message: child.error.message, code: child.error.code } : undefined });
      assert.equal(child.error, undefined, `${implementation} process infrastructure: ${child.error?.message}`);
      assert.equal(child.signal, null, `${implementation} unexpected process signal`);
      assert.equal(child.status, 0, `${implementation} public CLI exit: ${child.stderr}`);
      assert.equal(child.stderr, '', `${implementation} public CLI stderr`);
      return child.stdout;
    };
    const success = async args => JSON.parse(await cli(args));
    assert.equal((await success(create)).sessionId, 'review', `${implementation} session setup`);
    for (const [index, text] of ['needle first', 'another second'].entries()) {
      const row = await success(event(text));
      assert.deepEqual({ seq: row.seq, text: row.text }, { seq: index + 1, text }, `${implementation} event setup`);
    }
    const checkpoint = await success(['checkpoint', '--session', 'review', '--summary', 'needle checkpoint']);
    assert.deepEqual({ seq: checkpoint.seq, summary: checkpoint.summary }, { seq: 1, summary: 'needle checkpoint' }, `${implementation} checkpoint setup`);
    const header = (await readFile(path.join(workspace, '.aios/context-db/index/context.db'))).subarray(0, 16).toString('utf8');
    assert.equal(header, 'SQLite format 3\u0000', `${implementation} real SQLite fixture`);
    instances[implementation] = { cli, success };
  }));
  return instances;
}

function ids(result) {
  return result.results.map(row => row.eventId ?? row.checkpointId).sort();
}

async function checkScopes(t) {
  const f = await fixture(t, 'scope');
  for (const [label, scope, expected] of [
    ['F9 A ASCII uppercase scope', 'CHECKPOINTS', ['review#C1']],
    ['F9 B/C Unicode U+0130 scope retains event fallback', 'CHECKPO\u0130NTS', eventIds],
    ['F9 B BOM trims before uppercase scope', '\ufeffCHECKPOINTS\ufeff', ['review#C1']],
    ['F9 C NEL remains invalid scope', '\u0085CHECKPOINTS\u0085', eventIds],
    ['F9 C unknown scope retains event fallback', 'not-a-scope', eventIds],
  ]) {
    await t.test(label, async () => {
      const args = ['search', '--scope', scope];
      const [reference, actual] = await Promise.all([f.typescript.success(args), f.native.success(args)]);
      assert.deepEqual(ids(reference), expected, 'unchanged public TS scope contract');
      assert.deepEqual(ids(actual), expected, 'native scope must preserve JS enum fallback');
    });
  }
}

function packetObservation(stdout) {
  const window = stdout.split('\n').find(line => line.startsWith('- Event Window:'));
  assert.ok(window, 'public packet Event Window line');
  const selected = window.match(/selected=(\d+) /u), cap = window.match(/ cap=(\d+) /u), strategy = window.match(/ strategy=(\w+) /u);
  assert.ok(selected && cap && strategy, 'public packet selection and strategy fields');
  const events = stdout.split('\n').map(line => line.match(/\((review#\d+)\) user\/message: (.*)$/u)).filter(Boolean);
  for (const row of events) assert.equal(row[2], row[1] === 'review#1' ? 'needle first' : 'another second');
  return { window, fields: { selected: Number(selected[1]), cap: Number(cap[1]), strategy: strategy[1], eventIds: events.map(row => row[1]) } };
}

async function checkStrategies(t) {
  const f = await fixture(t, 'token-strategy');
  for (const [label, strategy, recallArgs, expected] of [
    ['F9 A ASCII uppercase strategy', 'AGGRESSIVE', [], { selected: 2, cap: 30, strategy: 'aggressive', eventIds }],
    ['F9 B/C Unicode U+0130 strategy retains balanced fallback', 'AGGRESS\u0130VE', [], { selected: 2, cap: 30, strategy: 'balanced', eventIds }],
    ['F9 B BOM trims strategy and case-sensitive tail recall', '\ufeffAGGRESSIVE\ufeff', ['--recall', '\ufefftail\ufeff', '--limit', '1'], { selected: 1, cap: 1, strategy: 'aggressive', eventIds: ['review#2'] }],
    ['F9 C NEL remains invalid strategy', '\u0085AGGRESSIVE\u0085', [], { selected: 2, cap: 30, strategy: 'balanced', eventIds }],
    ['F9 C unknown strategy and uppercase TAIL retain fallbacks', 'not-a-strategy', ['--recall', 'TAIL', '--limit', '1'], { selected: 2, cap: 1, strategy: 'balanced', eventIds }],
  ]) {
    await t.test(label, async () => {
      const args = ['context:pack', '--session', 'review', '--stdout', '--token-budget', '900', '--token-strategy', strategy, ...recallArgs];
      const outputs = await Promise.all([f.typescript.cli(args), f.native.cli(args)]);
      const [reference, actual] = outputs.map(packetObservation);
      assert.deepEqual(reference.fields, expected, 'unchanged public TS strategy/recall contract');
      assert.deepEqual(actual.fields, expected, 'native packet must preserve JS enum fallback');
      assert.equal(actual.window, reference.window, 'complete public Event Window report');
    });
  }
}

describe('ContextDB Unicode enum public compatibility', { concurrency: 2 }, () => {
  test('scope Unicode, whitespace and invalid fallback', { timeout: 20000 }, checkScopes);
  test('token strategy Unicode and adjacent recall guards', { timeout: 20000 }, checkStrategies);
});
