import assert from 'node:assert/strict';
import { spawn, spawnSync } from 'node:child_process';
import { mkdir, mkdtemp, readFile, rm, writeFile } from 'node:fs/promises';
import os from 'node:os';
import path from 'node:path';
import test from 'node:test';
import { binary, cleanup, root } from '../../mcp-client.mjs';

const create = ['session:new', '--agent', 'review', '--project', 'review', '--goal', 'public compatibility', '--session-id', 'review'];
const event = text => ['event:add', '--session', 'review', '--role', 'user', '--text', text];

async function fixture(t) {
  const temporaryRoot = process.platform === 'win32' && path.basename(os.tmpdir()).toLowerCase() !== 'opencode'
    ? path.join(os.tmpdir(), 'opencode') : os.tmpdir();
  await mkdir(temporaryRoot, { recursive: true });
  const base = await mkdtemp(path.join(temporaryRoot, 'aios-contextdb-review-'));
  cleanup(t, () => rm(base, { recursive: true, force: true }));
  const workspace = path.join(base, 'native');
  await mkdir(workspace);
  const env = { ...process.env, AIOS_HOME: base, AIOS_PROJECT_STATE_DIR: '', AIOS_NO_WORKSPACE_REGISTRY: '1' };
  for (const key of Object.keys(env)) if (key.toUpperCase() === 'PATH') delete env[key];
  env.PATH = path.join(base, 'no-node-on-path');
  const args = values => ['contextdb', ...values, '--workspace', workspace];
  const cli = (values, raw = false) => {
    const child = spawnSync(binary, args(values), { cwd: root, env, encoding: 'utf8', windowsHide: true, timeout: 20000 });
    assert.equal(child.error, undefined, child.error?.message);
    assert.equal(child.status, 0, `native ${values.join(' ')}: ${child.stderr}`);
    return raw ? child.stdout : JSON.parse(child.stdout);
  };
  const session = path.join(workspace, '.aios/context-db/sessions/review');
  const json = async name => JSON.parse(await readFile(path.join(session, name), 'utf8'));
  const rows = async name => (await readFile(path.join(session, name), 'utf8')).trim().split('\n').filter(Boolean).map(JSON.parse);
  const state = async changes => writeFile(path.join(session, 'state.json'), `${JSON.stringify({ ...await json('state.json'), ...changes })}\n`);
  cli(create);
  return { base, workspace, session, cli, json, rows, state, command: binary, args, env };
}

async function telemetry(data, args) {
  const result = data.cli(args).telemetry ?? null;
  const stored = (await data.rows('l1-checkpoints.jsonl')).at(-1).telemetry ?? null;
  return { result, stored };
}

test('S1 A ordinary numeric controls retain public checkpoint telemetry', { timeout: 60000 }, async t => {
  const f = await fixture(t);
  const corpus = [
    ['2', 2], [' +2 ', 2], ['2e0', 2], ['2.9', 2],
    ['invalid', null], ['Infinity', null], ['1e400', null], ['-1', null],
  ];
  for (const [input, retryCount] of corpus) {
    await t.test(JSON.stringify(input), async () => {
      const args = ['checkpoint', '--session', 'review', '--summary', `numeric control ${JSON.stringify(input)}`, '--retry-count', input];
      const value = retryCount === null ? null : { retryCount };
      assert.deepEqual(await telemetry(f, args), { result: value, stored: value });
    });
  }
});

test('F1 B event counter preserves canonical history, indexed search and unknown state', { timeout: 30000 }, async t => {
  const f = await fixture(t);
  f.cli(event('original event one'));
  f.cli(event('original event two'));
  assert.equal((await f.json('state.json')).lastEventSeq, 2);
  await f.state({ lastEventSeq: 2, futureField: { retained: true } });
  const appended = f.cli(event('third event after state update'));
  const canonical = await f.rows('l2-events.jsonl');
  const indexed = f.cli(['search', '--session', 'review']).results
    .map(({ eventId, seq, text }) => ({ eventId, seq, text })).sort((a, b) => a.seq - b.seq);
  const state = await f.json('state.json');
  assert.deepEqual(state.futureField, { retained: true });
  await t.test('append returns sequence 3', () => assert.equal(appended.seq, 3));
  await t.test('canonical event sequences remain 1,2,3', () => assert.deepEqual(canonical.map(row => row.seq), [1, 2, 3]));
  await t.test('all three original indexed IDs and texts survive', () => assert.deepEqual(indexed, [
    { eventId: 'review#1', seq: 1, text: 'original event one' },
    { eventId: 'review#2', seq: 2, text: 'original event two' },
    { eventId: 'review#3', seq: 3, text: 'third event after state update' },
  ]));
  await t.test('state advances to 3', () => assert.equal(state.lastEventSeq, 3));
});

test('F1 B checkpoint counter increments cleanly from persisted state', { timeout: 30000 }, async t => {
  const f = await fixture(t);
  await f.state({ lastCheckpointSeq: 8 });
  const checkpoint = f.cli(['checkpoint', '--session', 'review', '--summary', 'checkpoint counter']);
  assert.deepEqual({
    seq: checkpoint.seq,
    canonicalSeqs: (await f.rows('l1-checkpoints.jsonl')).map(row => row.seq),
    stateSeq: (await f.json('state.json')).lastCheckpointSeq,
  }, { seq: 9, canonicalSeqs: [9], stateSeq: 9 });
});

test('F2 B CLI CSV trims whitespace in session tags', { timeout: 30000 }, async t => {
  const f = await fixture(t);
  const control = f.cli([...create.slice(0, -1), 'control', '--tags', ' Go , SQL ']);
  const stored = JSON.parse(await readFile(path.join(f.workspace, '.aios/context-db/sessions/control/meta.json'), 'utf8')).tags;
  assert.deepEqual({ result: control.tags, stored }, { result: ['Go', 'SQL'], stored: ['Go', 'SQL'] });
});

async function within(promise, milliseconds, message) {
  let timer;
  try {
    return await Promise.race([promise, new Promise((_, reject) => { timer = setTimeout(() => reject(new Error(message)), milliseconds); })]);
  } finally { clearTimeout(timer); }
}

async function serve(t, data, assets) {
  const child = spawn(data.command, data.args(['genealogy:serve', '--assets-root', assets, '--project', 'review', '--port', '0', '--no-open']),
    { cwd: root, env: data.env, stdio: ['ignore', 'pipe', 'pipe'], windowsHide: true });
  let stdout = '';
  let stderr = '';
  child.stdout.setEncoding('utf8');
  child.stderr.setEncoding('utf8');
  child.stdout.on('data', chunk => { stdout += chunk; });
  child.stderr.on('data', chunk => { stderr += chunk; });
  const closed = new Promise(resolve => child.once('close', (code, signal) => resolve({ code, signal })));
  let stopping;
  let address;
  const stop = () => stopping ??= (async () => {
    if (child.exitCode === null && child.signalCode === null) child.kill('SIGTERM');
    try { await within(closed, 5000, 'Owned genealogy process failed to stop'); }
    catch (error) { child.kill('SIGKILL'); await within(closed, 2000, 'Owned genealogy process cleanup failed'); throw error; }
    if (address) await assert.rejects(fetch(`${address}/api/sessions`, { signal: AbortSignal.timeout(2000) }), 'Owned listener must close');
  })();
  cleanup(t, stop);
  address = await within(new Promise((resolve, reject) => {
    child.stdout.on('data', () => {
      const match = stdout.match(/Memory Galaxy GUI -> (http:\/\/localhost:\d+)/u);
      if (match) resolve(match[1]);
    });
    child.once('error', reject);
    child.once('close', () => reject(new Error(`Genealogy stopped before startup: ${stderr}`)));
  }), 10000, 'Owned genealogy listener startup timed out');
  const get = async (pathname, headers) => {
    const response = await fetch(new URL(pathname, address), { headers, signal: AbortSignal.timeout(5000) });
    return { status: response.status, body: await response.text() };
  };
  return { get, stop, stderr: () => stderr };
}

test('F3 A/C missing referenced file has one exact HTTP response', { timeout: 30000 }, async t => {
  const f = await fixture(t);
  const assets = path.join(f.base, 'assets');
  const gui = path.join(assets, 'scripts/lib/memory/genealogy-gui');
  await mkdir(gui, { recursive: true });
  await writeFile(path.join(gui, 'index.html'), '<html><head></head><body>synthetic genealogy</body></html>');
  await writeFile(path.join(f.workspace, 'present.txt'), 'public referenced artifact');
  f.cli([...event('artifact references'), '--refs', 'present.txt,missing.txt']);
  const server = await serve(t, f, assets);
  assert.deepEqual(await server.get('/api/file?file=present.txt'), { status: 200, body: 'public referenced artifact' });
  assert.deepEqual(await server.get('/api/file?file=unreferenced.txt'), { status: 403, body: 'File is not referenced by the graph' });
  assert.deepEqual(await server.get('/api/sessions', { Origin: 'https://foreign.example' }), { status: 403, body: 'Forbidden origin' });
  const missing = await server.get('/api/file?file=missing.txt');
  await server.stop();
  await t.test('missing file returns exact public 404 body', () => assert.deepEqual(missing, { status: 404, body: 'File not found' }));
  await t.test('handled missing file emits no duplicate header diagnostic', () => assert.equal(server.stderr(), ''));
});

async function packets(data, budget) {
  const observations = [];
  for (const strategy of ['legacy', 'balanced', 'aggressive']) {
    const markdown = data.cli(['context:pack', '--session', 'review', '--recall', 'tail', '--token-budget', budget,
      '--token-strategy', strategy, '--stdout'], true);
    assert.equal(await readFile(path.join(data.workspace, '.aios/context-db/exports/review-context.md'), 'utf8'), markdown);
    observations.push({ strategy, window: markdown.split('\n').find(line => line.startsWith('- Event Window:')),
      events: markdown.split('\n').map(line => line.match(/\(review#\d+\) user\/message: .*/u)?.[0]).filter(Boolean) });
  }
  return observations;
}

test('F4 A/B large finite packet budgets preserve every event', { timeout: 30000 }, async t => {
  const f = await fixture(t);
  const texts = ['original event one', 'original event two', 'original event three'];
  for (const text of texts) f.cli(event(text));
  const eventLines = texts.map((text, index) => `(review#${index + 1}) user/message: ${text}`);
  const strategies = ['legacy', 'balanced', 'aggressive'];
  const actualControls = await packets(f, '900');
  await t.test('ordinary 900-token budget control', () => assert.deepEqual(actualControls, strategies.map(strategy => ({
    strategy,
    window: `- Event Window: selected=3 filtered=3 cap=30 tokenBudget=900 tokenUsed=25 strategy=${strategy} rawTokenUsed=25 compressed=0 dropped=0 truncated=0`,
    events: eventLines,
  }))));
  const actual = await packets(f, '1e30');
  await t.test('large budget report preserves all events without overflow', () => assert.deepEqual(
    actual.map(packet => packet.window),
    strategies.map(strategy => `- Event Window: selected=3 filtered=3 cap=30 tokenBudget=1e+30 tokenUsed=25 strategy=${strategy} rawTokenUsed=25 compressed=0 dropped=0 truncated=0`),
  ));
  await t.test('all three events survive every token strategy', () => assert.deepEqual(
    actual.map(packet => packet.events),
    strategies.map(() => eventLines),
  ));
});
