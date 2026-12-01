import assert from 'node:assert/strict';
import { spawn } from 'node:child_process';
import { mkdir, mkdtemp, readFile, rm } from 'node:fs/promises';
import os from 'node:os';
import path from 'node:path';
import test, { describe } from 'node:test';
import { binary, cleanup, root } from '../../mcp-client.mjs';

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
  const workspace = path.join(base, 'native'), home = path.join(base, 'native-home');
  await Promise.all([mkdir(workspace), mkdir(home)]);
  const env = { ...process.env, AIOS_HOME: home, AIOS_PROJECT_STATE_DIR: '', AIOS_NO_WORKSPACE_REGISTRY: '1' };
  for (const key of Object.keys(env)) if (key.toUpperCase() === 'PATH') delete env[key];
  env.PATH = path.join(base, 'no-node-on-path');
  const cli = async args => {
    const argv = ['contextdb', ...args, '--workspace', workspace];
    const task = runChild(binary, argv, { cwd: root, env, signal });
    pending.add(task);
    let child;
    try { child = await task; } finally { pending.delete(task); }
    trace.push({ argv, nativeNodeExcluded: true,
      ...child, error: child.error ? { message: child.error.message, code: child.error.code } : undefined });
    assert.equal(child.error, undefined, `native process infrastructure: ${child.error?.message}`);
    assert.equal(child.signal, null, 'native unexpected process signal');
    assert.equal(child.status, 0, `native public CLI exit: ${child.stderr}`);
    assert.equal(child.stderr, '', 'native public CLI stderr');
    return child.stdout;
  };
  const success = async args => JSON.parse(await cli(args));
  assert.equal((await success(create)).sessionId, 'review', 'native session setup');
  for (const [index, text] of ['needle first', 'another second'].entries()) {
    const row = await success(event(text));
    assert.deepEqual({ seq: row.seq, text: row.text }, { seq: index + 1, text }, 'native event setup');
  }
  const checkpoint = await success(['checkpoint', '--session', 'review', '--summary', 'needle checkpoint']);
  assert.deepEqual({ seq: checkpoint.seq, summary: checkpoint.summary }, { seq: 1, summary: 'needle checkpoint' }, 'native checkpoint setup');
  const header = (await readFile(path.join(workspace, '.aios/context-db/index/context.db'))).subarray(0, 16).toString('utf8');
  assert.equal(header, 'SQLite format 3\u0000', 'native real SQLite fixture');
  return { cli, success };
}

function ids(result) {
  return result.results.map(row => row.eventId ?? row.checkpointId).sort();
}

async function checkScopes(t) {
  const f = await fixture(t, 'scope');
  for (const [label, scope, expected] of [
    ['F9 A ASCII uppercase scope', 'CHECKPOINTS', ['review#C1']],
    ['F9 B/C Unicode U+0130 scope retains event fallback', 'CHECKPO\u0130NTS', eventIds],
    ['F9 C unknown scope retains event fallback', 'not-a-scope', eventIds],
  ]) {
    await t.test(label, async () => {
      assert.deepEqual(ids(await f.success(['search', '--scope', scope])), expected, 'native scope must preserve ASCII enum fallback');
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
  for (const [label, strategy, recallArgs, expected, expectedWindow] of [
    ['F9 A ASCII uppercase strategy', 'AGGRESSIVE', [], { selected: 2, cap: 30, strategy: 'aggressive', eventIds },
      '- Event Window: selected=2 filtered=2 cap=30 tokenBudget=900 tokenUsed=14 strategy=aggressive rawTokenUsed=14 compressed=0 dropped=0 truncated=0'],
    ['F9 B/C Unicode U+0130 strategy retains balanced fallback', 'AGGRESS\u0130VE', [], { selected: 2, cap: 30, strategy: 'balanced', eventIds },
      '- Event Window: selected=2 filtered=2 cap=30 tokenBudget=900 tokenUsed=14 strategy=balanced rawTokenUsed=14 compressed=0 dropped=0 truncated=0'],
    ['F9 A uppercase strategy with tail recall and limit 1', 'AGGRESSIVE', ['--recall', 'tail', '--limit', '1'], { selected: 1, cap: 1, strategy: 'aggressive', eventIds: ['review#2'] },
      '- Event Window: selected=1 filtered=2 cap=1 tokenBudget=900 tokenUsed=7 strategy=aggressive rawTokenUsed=7 compressed=0 dropped=0 truncated=0'],
    ['F9 C unknown strategy and uppercase TAIL retain fallbacks', 'not-a-strategy', ['--recall', 'TAIL', '--limit', '1'], { selected: 2, cap: 1, strategy: 'balanced', eventIds },
      '- Event Window: selected=2 filtered=2 cap=1 tokenBudget=900 tokenUsed=14 strategy=balanced rawTokenUsed=14 compressed=0 dropped=0 truncated=0'],
  ]) {
    await t.test(label, async () => {
      const args = ['context:pack', '--session', 'review', '--stdout', '--token-budget', '900', '--token-strategy', strategy, ...recallArgs];
      const actual = packetObservation(await f.cli(args));
      assert.deepEqual(actual.fields, expected, 'native packet must preserve ASCII enum fallback');
      assert.equal(actual.window, expectedWindow, 'complete public Event Window report');
    });
  }
}

describe('ContextDB Unicode enum public compatibility', { concurrency: 2 }, () => {
  test('scope Unicode and invalid fallback', { timeout: 20000 }, checkScopes);
  test('token strategy Unicode and adjacent recall guards', { timeout: 20000 }, checkStrategies);
});
