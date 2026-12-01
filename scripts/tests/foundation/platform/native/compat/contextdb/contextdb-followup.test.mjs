import assert from 'node:assert/strict';
import { spawn } from 'node:child_process';
import { mkdir, mkdtemp, readFile, rm, writeFile } from 'node:fs/promises';
import os from 'node:os';
import path from 'node:path';
import test, { describe } from 'node:test';
import { pathToFileURL } from 'node:url';
import { binary, cleanup, root } from '../../mcp-client.mjs';

const oracle = ['--import', pathToFileURL(path.join(root, 'mcp-server/node_modules/tsx/dist/loader.mjs')).href,
  path.join(root, 'mcp-server/src/contextdb/shell/cli.ts')];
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

async function referenceScenario(data, mode) {
  await data.success(create);
  if (mode === 'F7') return sequenceObservation(data);
  if (mode === 'F8') {
    const controls = {};
    for (const [summary, flags] of costControls) controls[summary] = await costObservation(data, summary, flags);
    return { controls, overflow: await costObservation(data, 'overflowtotal', ['--cost-input-tokens', '1e308', '--cost-output-tokens', '1e308']) };
  }
  for (const text of ['needle first note', 'second unrelated note', 'third unrelated note']) await data.success(event(text));
  await data.success(checkpoint('needle checkpoint'));
  const outputs = {};
  if (mode === 'seed') return outputs;
  for (const scope of ['checkpoints', 'events', '\ufeffcheckpoints\ufeff', '\u0085checkpoints\u0085']) outputs[scope] = ids(await data.success(['search', '--scope', scope]));
  for (const recall of ['tail', '\ufefftail\ufeff']) outputs[recall] = await packet(data, ['--recall', recall, '--limit', '1']);
  for (const strategy of ['legacy', '\ufefflegacy\ufeff']) outputs[strategy] = await packet(data, ['--recall', 'tail', '--token-budget', '900', '--token-strategy', strategy]);
  return outputs;
}

async function reference(workspace, env, mode, trace, execute) {
  // Reuse the unchanged public argv parser/handler in one real Node process.
  // F6's expected nonzero exit still runs the actual one-shot CLI separately.
  const source = `import assert from 'node:assert/strict';
import {readFile,writeFile} from 'node:fs/promises';import path from 'node:path';
import {parseArgs} from ${JSON.stringify(pathToFileURL(path.join(root, 'mcp-server/src/contextdb/shell/cli/args.ts')).href)};
import {runContextDbCommand} from ${JSON.stringify(pathToFileURL(path.join(root, 'mcp-server/src/contextdb/shell/cli/handlers.ts')).href)};
const workspace=${JSON.stringify(workspace)},root=${JSON.stringify(root)},mode=${JSON.stringify(mode)},trace=[];
const create=${JSON.stringify(create)},costControls=${JSON.stringify(costControls)};
const event=${event.toString()},checkpoint=${checkpoint.toString()},ids=${ids.toString()},costOf=${costOf.toString()};
${packet.toString()}
${sequenceObservation.toString()}
${costObservation.toString()}
${referenceScenario.toString()}
const file=relative=>path.join(workspace,'.aios/context-db',relative);
const json=async relative=>JSON.parse(await readFile(file(relative),'utf8'));
const cli=async args=>{const parsed=parseArgs(args);let stdout='';const log=console.log,write=process.stdout.write;
console.log=(...values)=>{stdout+=values.join(' ')+'\\n';};process.stdout.write=chunk=>{stdout+=chunk;return true;};
try{await runContextDbCommand({...parsed,workspaceRoot:workspace,defaultAiosRootDir:root});}
finally{console.log=log;process.stdout.write=write;}
const result={status:0,stdout,stderr:''};trace.push({args,...result});return result;};
const data={cli,success:async args=>JSON.parse((await cli(args)).stdout),json,
rows:async relative=>(await readFile(file(relative),'utf8')).trim().split('\\n').filter(Boolean).map(JSON.parse),
state:async changes=>writeFile(file('sessions/followup/state.json'),JSON.stringify({...await json('sessions/followup/state.json'),...changes})+'\\n')};
try{console.log(JSON.stringify({value:await referenceScenario(data,mode),trace}));}
catch(error){console.error(error.stack);process.exitCode=1;}`;
  const child = await execute(process.execPath, [...oracle.slice(0, 2), '--input-type=module', '-e', source],
    { cwd: root, env, encoding: 'utf8', timeout: 20000, windowsHide: true, maxBuffer: 2 * 1024 * 1024 });
  trace.push({ implementation: 'typescript-public-handler-batch', mode, status: child.status, error: child.error?.message, stdout: child.stdout, stderr: child.stderr });
  assert.equal(child.error, undefined, child.error?.message);
  assert.equal(child.status, 0, `unchanged public TS handler ${mode}: ${child.stderr}`);
  return JSON.parse(child.stdout).value;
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
  const instances = {};
  for (const implementation of ['typescript', 'native']) {
    const workspace = path.join(base, implementation);
    await mkdir(workspace);
    const env = { ...process.env, AIOS_HOME: base, AIOS_PROJECT_STATE_DIR: '', AIOS_NO_WORKSPACE_REGISTRY: '1', NODE_NO_WARNINGS: '1',
      CONTEXTDB_SEMANTIC: '1', CONTEXTDB_SEMANTIC_PROVIDER: 'token', AIOS_ICU_LIBRARY_DIR: path.join(root, 'dist/native/icu', `${process.platform}-${process.arch}`) };
    if (implementation === 'native') {
      for (const key of Object.keys(env)) if (key.toUpperCase() === 'PATH') delete env[key];
      env.PATH = path.join(base, 'no-node-on-path');
    }
    const cli = async args => {
      const executable = implementation === 'native' ? binary : process.execPath;
      const argv = [...(implementation === 'native' ? ['contextdb'] : oracle), ...args, '--workspace', workspace];
      const child = await execute(executable, argv, { cwd: root, env, encoding: 'utf8', timeout: 20000, windowsHide: true, maxBuffer: 2 * 1024 * 1024 });
      trace.push({ implementation, executable, argv, status: child.status, error: child.error?.message, stdout: child.stdout, stderr: child.stderr });
      assert.equal(child.error, undefined, `${implementation} process infrastructure: ${child.error?.message}`);
      return { status: child.status, stdout: child.stdout, stderr: child.stderr };
    };
    const success = async args => {
      const result = await cli(args);
      assert.equal(result.status, 0, `${implementation} ${args.join(' ')}: ${result.stderr}`);
      return JSON.parse(result.stdout);
    };
    const file = relative => path.join(workspace, '.aios/context-db', relative);
    const rows = async relative => (await readFile(file(relative), 'utf8')).trim().split('\n').filter(Boolean).map(JSON.parse);
    const json = async relative => JSON.parse(await readFile(file(relative), 'utf8'));
    const state = async changes => writeFile(file('sessions/followup/state.json'), `${JSON.stringify({ ...await json('sessions/followup/state.json'), ...changes })}\n`);
    const data = { cli, success, rows, json, state, file };
    if (implementation === 'typescript') data.reference = await reference(workspace, env, mode, trace, execute);
    else await success(create);
    if (implementation === 'native' && (mode === 'F5' || mode === 'seed')) {
      await success(event('needle first note'));
      await success(event('second unrelated note'));
      await success(event('third unrelated note'));
      await success(checkpoint('needle checkpoint'));
    }
    instances[implementation] = data;
  }
  return instances;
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
    ['B BOM checkpoints', '\ufeffcheckpoints\ufeff', ['followup#C1']],
    ['C NEL is retained, scope falls back to events', '\u0085checkpoints\u0085', ['followup#1', 'followup#2', 'followup#3']],
  ]) {
    await t.test(label, async () => {
      const args = ['search', '--scope', scope];
      const expected = f.typescript.reference[scope];
      assert.deepEqual(expected, expectedIds, 'unchanged public TS scope baseline');
      assert.deepEqual(ids(await f.native.success(args)), expected);
    });
  }
  for (const [label, recall] of [['A plain tail', 'tail'], ['B BOM tail', '\ufefftail\ufeff']]) {
    await t.test(label, async () => {
      const args = ['--recall', recall, '--limit', '1'];
      const expected = f.typescript.reference[recall];
      assert.match(expected.window, /selected=1 filtered=3 cap=1 /u);
      assert.deepEqual(expected.events, ['(followup#3) user/message: third unrelated note']);
      assert.deepEqual(await packet(f.native, args), expected);
    });
  }
  for (const [label, strategy] of [['A plain legacy', 'legacy'], ['B BOM legacy', '\ufefflegacy\ufeff']]) {
    await t.test(label, async () => {
      const args = ['--recall', 'tail', '--token-budget', '900', '--token-strategy', strategy];
      const expected = f.typescript.reference[strategy];
      assert.match(expected.window, /selected=3 .* strategy=legacy .* dropped=0 truncated=0$/u);
      assert.deepEqual(await packet(f.native, args), expected);
    });
  }
}

async function checkSearchLimits(t) {
  const f = await fixture(t, 'seed');
  for (const [label, flags, expectedIds] of [
    ['semantic', ['--semantic'], ['followup#1']],
    ['all scope', ['--scope', 'all'], ['followup#1', 'followup#C1']],
  ]) {
    await t.test(`A ${label} ordinary limit`, async () => {
      const args = ['search', '--query', 'needle', '--limit', '20', ...flags];
      const expected = ids(await f.typescript.success(args));
      assert.deepEqual(expected, expectedIds, 'unchanged public TS ordinary limit');
      assert.deepEqual(ids(await f.native.success(args)), expected);
    });
    await t.test(`B/C ${label} finite 1e30 retains datatype mismatch`, async () => {
      const args = ['search', '--query', 'needle', '--limit', '1e30', ...flags];
      const expected = await f.typescript.cli(args);
      assert.deepEqual(expected, { status: 1, stdout: '', stderr: 'datatype mismatch\n' }, 'unchanged TS large finite REAL bind');
      const actual = await f.native.cli(args);
      assert.deepEqual(actual, expected, 'native process outcome is test data, not an infrastructure exception');
    });
  }
}

async function sequenceObservation(data) {
  const ordinaryEvent = await data.success(event('ordinary event'));
  const ordinaryCheckpoint = await data.success(checkpoint('ordinary checkpoint'));
  const ordinary = { eventSeq: ordinaryEvent.seq, checkpointSeq: ordinaryCheckpoint.seq,
    eventIds: ids(await data.success(['search', '--query', 'ordinary', '--scope', 'events'])),
    checkpointIds: ids(await data.success(['search', '--query', 'ordinary', '--scope', 'checkpoints'])),
    retrievedText: (await data.success(['event:get', '--id', 'followup#1'])).event.text };
  const unknown = { nested: ['kept', null, 3.5] };
  await data.state({ lastEventSeq: '1e21', lastCheckpointSeq: '1e21', followupUnknown: unknown });
  const added = await data.success(event('exponent event'));
  const checkpointRow = await data.success(checkpoint('exponent checkpoint'));
  const canonicalEvent = (await data.rows('sessions/followup/l2-events.jsonl')).find(row => row.text === 'exponent event');
  const canonicalCheckpoint = (await data.rows('sessions/followup/l1-checkpoints.jsonl')).find(row => row.summary === 'exponent checkpoint');
  const eventIndex = (await data.rows('index/events.jsonl')).find(row => row.text === 'exponent event');
  const checkpointIndex = (await data.rows('index/checkpoints.jsonl')).find(row => row.summary === 'exponent checkpoint');
  const readIds = async () => ({ events: ids(await data.success(['search', '--query', 'exponent', '--scope', 'events'])),
    checkpoints: ids(await data.success(['search', '--query', 'exponent', '--scope', 'checkpoints'])) });
  const indexed = await readIds();
  await data.success(['index:rebuild']);
  const rebuilt = await readIds();
  const state = await data.json('sessions/followup/state.json');
  return { ordinary, numericSeqs: [added.seq, checkpointRow.seq, canonicalEvent.seq, canonicalCheckpoint.seq, state.lastEventSeq, state.lastCheckpointSeq],
    canonicalTexts: [canonicalEvent.text, canonicalCheckpoint.summary], unknown: state.followupUnknown,
    jsonlIds: { events: [eventIndex.eventId], checkpoints: [checkpointIndex.checkpointId] }, indexed, rebuilt };
}

async function checkExponentIds(t) {
  const f = await fixture(t, 'F7');
  const expected = f.typescript.reference;
  const actual = await sequenceObservation(f.native);
  await t.test('A ordinary sequence IDs and event retrieval', () => {
    assert.deepEqual(expected.ordinary, { eventSeq: 1, checkpointSeq: 1, eventIds: ['followup#1'], checkpointIds: ['followup#C1'], retrievedText: 'ordinary event' });
    assert.deepEqual(actual.ordinary, expected.ordinary);
  });
  await t.test('B canonical and returned seq retain IEEE754 numeric value', () => {
    assert.deepEqual(expected.numericSeqs, Array(6).fill(1e21));
    assert.deepEqual(actual.numericSeqs, expected.numericSeqs);
    assert.deepEqual(expected.canonicalTexts, ['exponent event', 'exponent checkpoint']);
    assert.deepEqual(actual.canonicalTexts, expected.canonicalTexts);
  });
  await t.test('C unknown state survives both writes and rebuild', () => {
    assert.deepEqual(expected.unknown, { nested: ['kept', null, 3.5] });
    assert.deepEqual(actual.unknown, expected.unknown);
  });
  for (const [surface, label] of [['jsonlIds', 'canonical index JSONL'], ['indexed', 'SQLite public search'], ['rebuilt', 'SQLite search after rebuild']]) {
    for (const [kind, exact] of [['events', ['followup#1e+21']], ['checkpoints', ['followup#C1e+21']]]) {
      await t.test(`B ${label} ${kind} exponent ID text`, () => {
        assert.deepEqual(expected[surface][kind], exact, 'public TS ID spelling, never decimal-normalized');
        assert.deepEqual(actual[surface][kind], expected[surface][kind]);
      });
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
  for (const [summary, flags, expectedCost] of costControls) {
    await t.test(`A explicit caller policy ${summary}`, async () => {
      const expected = f.typescript.reference.controls[summary];
      assert.equal(expected.status, 0);
      for (const surface of ['returned', 'canonical', 'indexJSONL', 'sqlite']) assert.deepEqual(expected[surface], expectedCost, `public TS ${surface}`);
      assert.deepEqual(await costObservation(f.native, summary, flags), expected);
    });
  }
  const flags = ['--cost-input-tokens', '1e308', '--cost-output-tokens', '1e308'];
  const expected = f.typescript.reference.overflow;
  const actual = await costObservation(f.native, 'overflowtotal', flags);
  const expectedCost = { inputTokens: 1e308, outputTokens: 1e308, totalTokens: null };
  await t.test('B/C return succeeds with derived JSON null', () => {
    assert.deepEqual({ status: expected.status, stderr: expected.stderr, cost: expected.returned }, { status: 0, stderr: '', cost: expectedCost });
    assert.deepEqual({ status: actual.status, stderr: actual.stderr, cost: actual.returned }, { status: expected.status, stderr: expected.stderr, cost: expected.returned });
  });
  for (const surface of ['canonical', 'indexJSONL', 'sqlite']) {
    await t.test(`B/C ${surface} contains appended null total`, () => {
      assert.deepEqual(expected[surface], expectedCost, `unchanged public TS ${surface}`);
      assert.deepEqual(actual[surface], expected[surface]);
    });
  }
  await t.test('C append advances canonical and state sequence', () => {
    assert.deepEqual([expected.appendedSeq, expected.stateSeq], [5, 5]);
    assert.deepEqual([actual.appendedSeq, actual.stateSeq], [expected.appendedSeq, expected.stateSeq]);
  });
}

describe('ContextDB follow-up public compatibility', { concurrency: 4 }, () => {
  test('F5 A/B/C enum flags preserve ECMAScript BOM and NEL behavior', { timeout: 30000 }, checkEnumFlags);
  test('F6 A/B/C finite large search limits preserve public SQL error outcomes', { timeout: 30000 }, checkSearchLimits);
  test('F7 A/B/C exponent counters preserve numeric sequences, exact IDs and unknown state', { timeout: 30000 }, checkExponentIds);
  test('F8 A/B/C derived overflow serializes JSON null without aborting checkpoint append', { timeout: 30000 }, checkDerivedCost);
});
