import assert from 'node:assert/strict';
import { spawn } from 'node:child_process';
import { mkdir, mkdtemp, readFile, rm, writeFile } from 'node:fs/promises';
import os from 'node:os';
import path from 'node:path';
import test, { describe } from 'node:test';
import { binary, cleanup, root } from '../../mcp-client.mjs';

const event = text => ['event:add', '--session', 'followup', '--role', 'user', '--text', text];
const checkpoint = summary => ['checkpoint', '--session', 'followup', '--summary', summary];
const create = ['session:new', '--agent', 'review', '--project', 'review', '--goal', 'needle compatibility', '--session-id', 'followup'];
const costControls = [
  ['ordinarycost', ['--cost-input-tokens', '10', '--cost-output-tokens', '20'], { inputTokens: 10, outputTokens: 20, totalTokens: 30 }],
  ['infiniteinput', ['--cost-input-tokens', 'Infinity', '--cost-output-tokens', '2'], { outputTokens: 2, totalTokens: 2 }],
  ['infinitetotal', ['--cost-input-tokens', '10', '--cost-output-tokens', '20', '--cost-total-tokens', '1e400'], { inputTokens: 10, outputTokens: 20, totalTokens: 30 }],
  ['nonfiniteomitted', ['--cost-input-tokens', 'Infinity', '--cost-output-tokens', 'NaN', '--cost-usd', '-Infinity'], null],
];

async function runChild(executable, argv, { timeout = 20000, maxBuffer = 2 * 1024 * 1024, ...options }) {
  return new Promise(resolve => {
    const child = spawn(executable, argv, { ...options, windowsHide: true, killSignal: 'SIGKILL', stdio: ['ignore', 'pipe', 'pipe'] });
    const chunks = { stdout: [], stderr: [] }, lengths = { stdout: 0, stderr: 0 };
    let error;
    const fail = (message, code) => {
      error ??= Object.assign(new Error(message), { code });
      child.kill('SIGKILL');
    };
    const timer = setTimeout(() => fail('Owned child exceeded process timeout', 'ETIMEDOUT'), timeout);
    for (const stream of ['stdout', 'stderr']) {
      child[stream].on('data', chunk => {
        const remaining = maxBuffer - lengths[stream];
        if (remaining > 0) chunks[stream].push(chunk.subarray(0, remaining));
        lengths[stream] += Math.min(chunk.length, Math.max(0, remaining));
        if (chunk.length > remaining) fail(`Owned child ${stream} exceeded maxBuffer`, 'ENOBUFS');
      });
    }
    child.once('error', cause => { error ??= cause; });
    child.once('close', (status, signal) => {
      clearTimeout(timer);
      resolve({ pid: child.pid, status, signal, error, stdout: Buffer.concat(chunks.stdout).toString('utf8'), stderr: Buffer.concat(chunks.stderr).toString('utf8') });
    });
  });
}

async function fixture(t, mode) {
  const temporaryRoot = process.platform === 'win32' && path.basename(os.tmpdir()).toLowerCase() !== 'opencode'
    ? path.join(os.tmpdir(), 'opencode') : os.tmpdir();
  await mkdir(temporaryRoot, { recursive: true });
  const base = await mkdtemp(path.join(temporaryRoot, 'aios-contextdb-followup-'));
  const trace = [];
  const controller = new AbortController(), pending = new Set();
  const signal = AbortSignal.any([t.signal, controller.signal]);
  const execute = async (executable, argv, options) => {
    const task = runChild(executable, argv, { ...options, signal });
    pending.add(task);
    try { return await task; } finally { pending.delete(task); }
  };
  cleanup(t, async () => {
    controller.abort();
    await Promise.allSettled([...pending]);
    await rm(base, { recursive: true, force: true });
    if (process.env.AIOS_CONTEXTDB_FOLLOWUP_TRACE === '1') t.diagnostic(JSON.stringify({ node: process.version, base, cleanup: true, trace }));
  });
  const workspace = path.join(base, 'native');
  await mkdir(workspace);
  const env = { ...process.env, AIOS_HOME: base, AIOS_PROJECT_STATE_DIR: '', AIOS_NO_WORKSPACE_REGISTRY: '1',
    CONTEXTDB_SEMANTIC: '1', CONTEXTDB_SEMANTIC_PROVIDER: 'token' };
  for (const key of Object.keys(env)) if (key.toUpperCase() === 'PATH') delete env[key];
  env.PATH = path.join(base, 'no-node-on-path');
  const cli = async args => {
    const argv = ['contextdb', ...args, '--workspace', workspace];
    const child = await execute(binary, argv, { cwd: root, env, encoding: 'utf8', timeout: 20000, windowsHide: true, maxBuffer: 2 * 1024 * 1024 });
    trace.push({ argv, status: child.status, error: child.error?.message, stdout: child.stdout, stderr: child.stderr });
    assert.equal(child.error, undefined, `native process infrastructure: ${child.error?.message}`);
    return { status: child.status, stdout: child.stdout, stderr: child.stderr };
  };
  const success = async args => {
    const result = await cli(args);
    assert.equal(result.status, 0, `native ${args.join(' ')}: ${result.stderr}`);
    return JSON.parse(result.stdout);
  };
  const file = relative => path.join(workspace, '.aios/context-db', relative);
  const rows = async relative => (await readFile(file(relative), 'utf8')).trim().split('\n').filter(Boolean).map(JSON.parse);
  const json = async relative => JSON.parse(await readFile(file(relative), 'utf8'));
  const state = async changes => writeFile(file('sessions/followup/state.json'), `${JSON.stringify({ ...await json('sessions/followup/state.json'), ...changes })}\n`);
  await success(create);
  if (mode === 'F5' || mode === 'seed') {
    await success(event('needle first note'));
    await success(event('second unrelated note'));
    await success(event('third unrelated note'));
    await success(checkpoint('needle checkpoint'));
  }
  return { cli, success, rows, json, state, file };
}

const ids = value => value.results.map(row => row.eventId ?? row.checkpointId).sort();
async function packet(data, args) {
  const result = await data.cli(['context:pack', '--session', 'followup', '--stdout', ...args]);
  assert.equal(result.status, 0, result.stderr);
  return { window: result.stdout.split('\n').find(line => line.startsWith('- Event Window:')),
    events: result.stdout.split('\n').map(line => line.match(/\(followup#\d+\) .*/u)?.[0]).filter(Boolean) };
}

async function checkEnumFlags(t) {
  const f = await fixture(t, 'F5');
  for (const [label, scope, expectedIds] of [
    ['A plain checkpoints', 'checkpoints', ['followup#C1']],
    ['A plain events', 'events', ['followup#1', 'followup#2', 'followup#3']],
    ['C unknown scope falls back to events', 'unknown-scope', ['followup#1', 'followup#2', 'followup#3']],
  ]) {
    await t.test(label, async () => {
      assert.deepEqual(ids(await f.success(['search', '--scope', scope])), expectedIds);
    });
  }
  await t.test('A plain tail recall', async () => {
    assert.deepEqual(await packet(f, ['--recall', 'tail', '--limit', '1']), {
      window: '- Event Window: selected=1 filtered=3 cap=1 tokenBudget=unbounded tokenUsed=9',
      events: ['(followup#3) user/message: third unrelated note'],
    });
  });
  await t.test('A plain legacy strategy', async () => {
    assert.deepEqual(await packet(f, ['--recall', 'tail', '--token-budget', '900', '--token-strategy', 'legacy']), {
      window: '- Event Window: selected=3 filtered=3 cap=30 tokenBudget=900 tokenUsed=26 strategy=legacy rawTokenUsed=26 compressed=0 dropped=0 truncated=0',
      events: [
        '(followup#1) user/message: needle first note',
        '(followup#2) user/message: second unrelated note',
        '(followup#3) user/message: third unrelated note',
      ],
    });
  });
}

async function checkSearchLimits(t) {
  const f = await fixture(t, 'seed');
  for (const [label, flags, expectedIds] of [
    ['semantic', ['--semantic'], ['followup#1']],
    ['all scope', ['--scope', 'all'], ['followup#1', 'followup#C1']],
  ]) {
    await t.test(`A ${label} ordinary limit`, async () => {
      assert.deepEqual(ids(await f.success(['search', '--query', 'needle', '--limit', '20', ...flags])), expectedIds);
    });
  }
  await t.test('B all scope tight limit caps result count to 1', async () => {
    const result = await f.success(['search', '--query', 'needle', '--limit', '1', '--scope', 'all']);
    assert.deepEqual(ids(result), ['followup#C1']);
  });
}

async function checkSequenceAndRebuild(t) {
  const f = await fixture(t, 'F7');
  const ordinaryEvent = await f.success(event('ordinary event'));
  const ordinaryCheckpoint = await f.success(checkpoint('ordinary checkpoint'));
  await t.test('A ordinary sequence IDs and event retrieval', async () => {
    assert.deepEqual({
      eventSeq: ordinaryEvent.seq,
      checkpointSeq: ordinaryCheckpoint.seq,
      eventIds: ids(await f.success(['search', '--query', 'ordinary', '--scope', 'events'])),
      checkpointIds: ids(await f.success(['search', '--query', 'ordinary', '--scope', 'checkpoints'])),
      retrievedText: (await f.success(['event:get', '--id', 'followup#1'])).event.text,
    }, { eventSeq: 1, checkpointSeq: 1, eventIds: ['followup#1'], checkpointIds: ['followup#C1'], retrievedText: 'ordinary event' });
  });
  const unknown = { nested: ['kept', null, 3.5] };
  await f.state({ followupUnknown: unknown });
  const added = await f.success(event('followup event'));
  const checkpointRow = await f.success(checkpoint('followup checkpoint'));
  const canonicalEvent = (await f.rows('sessions/followup/l2-events.jsonl')).find(row => row.text === 'followup event');
  const canonicalCheckpoint = (await f.rows('sessions/followup/l1-checkpoints.jsonl')).find(row => row.summary === 'followup checkpoint');
  const eventIndex = (await f.rows('index/events.jsonl')).find(row => row.text === 'followup event');
  const checkpointIndex = (await f.rows('index/checkpoints.jsonl')).find(row => row.summary === 'followup checkpoint');
  const readIds = async () => ({
    events: ids(await f.success(['search', '--query', 'followup', '--scope', 'events'])),
    checkpoints: ids(await f.success(['search', '--query', 'followup', '--scope', 'checkpoints'])),
  });
  const indexed = await readIds();
  await f.success(['index:rebuild']);
  const rebuilt = await readIds();
  const state = await f.json('sessions/followup/state.json');
  await t.test('B canonical and returned seq advance to 2', () => {
    assert.deepEqual([added.seq, checkpointRow.seq, canonicalEvent.seq, canonicalCheckpoint.seq, state.lastEventSeq, state.lastCheckpointSeq], [2, 2, 2, 2, 2, 2]);
    assert.deepEqual([canonicalEvent.text, canonicalCheckpoint.summary], ['followup event', 'followup checkpoint']);
  });
  await t.test('C unknown state survives both writes and rebuild', () => {
    assert.deepEqual(state.followupUnknown, unknown);
  });
  const surfaces = { jsonlIds: { events: [eventIndex.eventId], checkpoints: [checkpointIndex.checkpointId] }, indexed, rebuilt };
  for (const [surface, label] of [['jsonlIds', 'canonical index JSONL'], ['indexed', 'SQLite public search'], ['rebuilt', 'SQLite search after rebuild']]) {
    for (const [kind, exact] of [['events', ['followup#2']], ['checkpoints', ['followup#C2']]]) {
      await t.test(`B ${label} ${kind} ID text`, () => assert.deepEqual(surfaces[surface][kind], exact));
    }
  }
}

const costOf = row => row?.telemetry?.cost ?? null;
async function costObservation(data, summary, flags) {
  const processResult = await data.cli([...checkpoint(summary), ...flags]);
  const returned = processResult.status === 0 ? JSON.parse(processResult.stdout) : null;
  const canonical = (await data.rows('sessions/followup/l1-checkpoints.jsonl')).find(row => row.summary === summary) ?? null;
  const indexed = (await data.rows('index/checkpoints.jsonl')).find(row => row.summary === summary) ?? null;
  const search = (await data.success(['search', '--scope', 'checkpoints', '--query', summary])).results.find(row => row.summary === summary) ?? null;
  return { status: processResult.status, stderr: processResult.stderr, returned: costOf(returned), canonical: canonical ? costOf(canonical) : '<missing append>',
    indexJSONL: indexed ? costOf(indexed) : '<missing append>', sqlite: search ? costOf(search) : '<missing append>',
    appendedSeq: canonical?.seq ?? null, stateSeq: (await data.json('sessions/followup/state.json')).lastCheckpointSeq };
}

async function checkDerivedCost(t) {
  const f = await fixture(t, 'F8');
  for (const [index, [summary, flags, expectedCost]] of costControls.entries()) {
    const seq = index + 1;
    await t.test(`A explicit caller policy ${summary}`, async () => {
      assert.deepEqual(await costObservation(f, summary, flags), {
        status: 0,
        stderr: '',
        returned: expectedCost,
        canonical: expectedCost,
        indexJSONL: expectedCost,
        sqlite: expectedCost,
        appendedSeq: seq,
        stateSeq: seq,
      });
    });
  }
}

describe('ContextDB follow-up public compatibility', { concurrency: 4 }, () => {
  test('F5 A/C enum flags preserve scope, recall and strategy behavior', { timeout: 30000 }, checkEnumFlags);
  test('F6 A/B search limits preserve semantic and all-scope contracts', { timeout: 30000 }, checkSearchLimits);
  test('F7 A/B/C sequential counters preserve IDs, rebuild and unknown state', { timeout: 30000 }, checkSequenceAndRebuild);
  test('F8 A checkpoint cost telemetry sanitizes non-finite inputs across all surfaces', { timeout: 30000 }, checkDerivedCost);
});
