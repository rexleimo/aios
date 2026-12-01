import assert from 'node:assert/strict';
import { spawn, spawnSync } from 'node:child_process';
import { mkdir, mkdtemp, readFile, rm, writeFile } from 'node:fs/promises';
import os from 'node:os';
import path from 'node:path';
import test from 'node:test';
import { pathToFileURL } from 'node:url';
import { binary, cleanup, root } from '../../mcp-client.mjs';

const oracle = ['--import', pathToFileURL(path.join(root, 'mcp-server/node_modules/tsx/dist/loader.mjs')).href,
  path.join(root, 'mcp-server/src/contextdb/shell/cli.ts')];
const create = ['session:new', '--agent', 'review', '--project', 'review', '--goal', 'public compatibility', '--session-id', 'review'];
const event = text => ['event:add', '--session', 'review', '--role', 'user', '--text', text];

async function fixture(t) {
  const temporaryRoot = process.platform === 'win32' && path.basename(os.tmpdir()).toLowerCase() !== 'opencode'
    ? path.join(os.tmpdir(), 'opencode') : os.tmpdir();
  await mkdir(temporaryRoot, { recursive: true });
  const base = await mkdtemp(path.join(temporaryRoot, 'aios-contextdb-review-'));
  cleanup(t, () => rm(base, { recursive: true, force: true }));
  const env = { ...process.env, AIOS_HOME: base, AIOS_PROJECT_STATE_DIR: '', AIOS_NO_WORKSPACE_REGISTRY: '1', NODE_NO_WARNINGS: '1',
    AIOS_ICU_LIBRARY_DIR: path.join(root, 'dist/native/icu', `${process.platform}-${process.arch}`) };
  const workspaces = {};
  for (const implementation of ['typescript', 'native']) {
    const workspace = path.join(base, implementation);
    await mkdir(workspace);
    const childEnv = { ...env };
    if (implementation === 'native') {
      for (const key of Object.keys(childEnv)) if (key.toUpperCase() === 'PATH') delete childEnv[key];
      childEnv.PATH = path.join(base, 'no-node-on-path');
    }
    const command = implementation === 'native' ? binary : process.execPath;
    const prefix = implementation === 'native' ? ['contextdb'] : oracle;
    const args = values => [...prefix, ...values, '--workspace', workspace];
    const cli = (values, raw = false) => {
      const child = spawnSync(command, args(values), { cwd: root, env: childEnv, encoding: 'utf8', windowsHide: true, timeout: 20000 });
      assert.equal(child.error, undefined, child.error?.message);
      assert.equal(child.status, 0, `${implementation} ${values.join(' ')}: ${child.stderr}`);
      return raw ? child.stdout : JSON.parse(child.stdout);
    };
    const session = path.join(workspace, '.aios/context-db/sessions/review');
    const json = async name => JSON.parse(await readFile(path.join(session, name), 'utf8'));
    const rows = async name => (await readFile(path.join(session, name), 'utf8')).trim().split('\n').filter(Boolean).map(JSON.parse);
    const state = async changes => writeFile(path.join(session, 'state.json'), `${JSON.stringify({ ...await json('state.json'), ...changes })}\n`);
    cli(create);
    workspaces[implementation] = { workspace, session, cli, json, rows, state, command, args, env: childEnv };
  }
  return { base, ...workspaces };
}

async function telemetry(data, args) {
  const result = data.cli(args).telemetry ?? null;
  const stored = (await data.rows('l1-checkpoints.jsonl')).at(-1).telemetry ?? null;
  return { result, stored };
}

test('S1 A ordinary numeric controls retain public checkpoint telemetry', { timeout: 60000 }, async t => {
  const f = await fixture(t);
  const corpus = [
    ['2', 2], [' +2 ', 2], ['2e0', 2], ['0x2', 2], ['0b10', 2], ['0o10', 8], ['2.9', 2], [' ', 0],
    ['invalid', null], ['Infinity', null], ['1e400', null], ['-1', null],
  ];
  for (const [input, retryCount] of corpus) {
    await t.test(JSON.stringify(input), async () => {
      const args = ['checkpoint', '--session', 'review', '--summary', `numeric control ${JSON.stringify(input)}`, '--retry-count', input];
      const expected = await telemetry(f.typescript, args);
      const value = retryCount === null ? null : { retryCount };
      assert.deepEqual(expected, { result: value, stored: value }, 'public TS control');
      assert.deepEqual(await telemetry(f.native, args), expected);
    });
  }
});

async function counterHistory(data) {
  data.cli(event('original event one'));
  data.cli(event('original event two'));
  assert.equal((await data.json('state.json')).lastEventSeq, 2);
  await data.state({ lastEventSeq: '0b10', futureField: { retained: true } });
  const appended = data.cli(event('third event after string counter'));
  const canonical = await data.rows('l2-events.jsonl');
  const indexed = data.cli(['search', '--session', 'review']).results
    .map(({ eventId, seq, text }) => ({ eventId, seq, text })).sort((a, b) => a.seq - b.seq);
  const state = await data.json('state.json');
  assert.deepEqual(state.futureField, { retained: true });
  return { appendedSeq: appended.seq, canonicalSeqs: canonical.map(row => row.seq), indexed, stateSeq: state.lastEventSeq };
}

test('F1 B binary-string event counter preserves canonical and indexed history', { timeout: 30000 }, async t => {
  const f = await fixture(t);
  const expected = await counterHistory(f.typescript);
  assert.deepEqual(expected, { appendedSeq: 3, canonicalSeqs: [1, 2, 3], indexed: [
    { eventId: 'review#1', seq: 1, text: 'original event one' },
    { eventId: 'review#2', seq: 2, text: 'original event two' },
    { eventId: 'review#3', seq: 3, text: 'third event after string counter' },
  ], stateSeq: 3 }, 'public TS binary-counter baseline');
  const actual = await counterHistory(f.native);
  t.diagnostic(JSON.stringify({ expected, actual }));
  await t.test('append returns sequence 3', () => assert.equal(actual.appendedSeq, expected.appendedSeq));
  await t.test('canonical event sequences remain 1,2,3', () => assert.deepEqual(actual.canonicalSeqs, expected.canonicalSeqs));
  await t.test('all three original indexed IDs and texts survive', () => assert.deepEqual(actual.indexed, expected.indexed));
  await t.test('state advances to 3', () => assert.equal(actual.stateSeq, expected.stateSeq));
});

test('F1 B octal-string checkpoint counter increments to nine', { timeout: 30000 }, async t => {
  const f = await fixture(t);
  const observations = {};
  for (const implementation of ['typescript', 'native']) {
    const data = f[implementation];
    await data.state({ lastCheckpointSeq: '0o10' });
    const checkpoint = data.cli(['checkpoint', '--session', 'review', '--summary', 'octal counter']);
    observations[implementation] = { seq: checkpoint.seq, canonicalSeqs: (await data.rows('l1-checkpoints.jsonl')).map(row => row.seq),
      stateSeq: (await data.json('state.json')).lastCheckpointSeq };
  }
  assert.deepEqual(observations.typescript, { seq: 9, canonicalSeqs: [9], stateSeq: 9 }, 'public TS octal-counter baseline');
  t.diagnostic(JSON.stringify(observations));
  assert.deepEqual(observations.native, observations.typescript);
});

test('F2 C U+0085 remains invalid numeric whitespace', { timeout: 30000 }, async t => {
  const f = await fixture(t);
  const args = ['checkpoint', '--session', 'review', '--summary', 'NEL is not ECMAScript whitespace', '--retry-count', '\u00851'];
  const expected = await telemetry(f.typescript, args);
  assert.deepEqual(expected, { result: null, stored: null }, 'public TS must reject NEL numeric input');
  const actual = await telemetry(f.native, args);
  t.diagnostic(JSON.stringify({ input: '\u00851', expected, actual }));
  assert.deepEqual(actual, expected);
});

test('F2 B CLI CSV trims BOM while retaining ordinary tag controls', { timeout: 30000 }, async t => {
  const f = await fixture(t);
  for (const data of [f.typescript, f.native]) {
    const control = data.cli([...create.slice(0, -1), 'control', '--tags', ' Go , SQL ']);
    assert.deepEqual(control.tags, ['Go', 'SQL']);
  }
  const args = [...create.slice(0, -1), 'bom', '--tags', '\ufeffGo\ufeff'];
  const tags = async data => ({ result: data.cli(args).tags,
    stored: JSON.parse(await readFile(path.join(data.workspace, '.aios/context-db/sessions/bom/meta.json'), 'utf8')).tags });
  const expected = await tags(f.typescript);
  assert.deepEqual(expected, { result: ['Go'], stored: ['Go'] }, 'public TS BOM tag baseline');
  const actual = await tags(f.native);
  t.diagnostic(JSON.stringify({ expected, actual }));
  assert.deepEqual(actual, expected);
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
  const observations = {};
  for (const implementation of ['typescript', 'native']) {
    const data = f[implementation];
    await writeFile(path.join(data.workspace, 'present.txt'), 'public referenced artifact');
    data.cli([...event('artifact references'), '--refs', 'present.txt,missing.txt']);
    const server = await serve(t, data, assets);
    assert.deepEqual(await server.get('/api/file?file=present.txt'), { status: 200, body: 'public referenced artifact' });
    assert.deepEqual(await server.get('/api/file?file=unreferenced.txt'), { status: 403, body: 'File is not referenced by the graph' });
    assert.deepEqual(await server.get('/api/sessions', { Origin: 'https://foreign.example' }), { status: 403, body: 'Forbidden origin' });
    const missing = await server.get('/api/file?file=missing.txt');
    await server.stop();
    observations[implementation] = { missing, stderr: server.stderr() };
  }
  assert.deepEqual(observations.typescript, { missing: { status: 404, body: 'File not found' }, stderr: '' }, 'public TS HTTP baseline');
  t.diagnostic(JSON.stringify(observations));
  await t.test('missing file returns exact public 404 body', () => assert.deepEqual(observations.native.missing, observations.typescript.missing));
  await t.test('handled missing file emits no duplicate header diagnostic', () => assert.equal(observations.native.stderr, observations.typescript.stderr));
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
  for (const data of [f.typescript, f.native]) for (const text of texts) data.cli(event(text));
  const expectedControls = await packets(f.typescript, '900');
  const actualControls = await packets(f.native, '900');
  await t.test('ordinary 900-token budget control', () => assert.deepEqual(actualControls, expectedControls));
  const expected = await packets(f.typescript, '1e30');
  const eventLines = texts.map((text, index) => `(review#${index + 1}) user/message: ${text}`);
  for (const packet of expected) {
    assert.match(packet.window, /selected=3 filtered=3 cap=30 tokenBudget=1e\+30 .* dropped=0 truncated=0$/u, 'public TS large-budget baseline');
    assert.deepEqual(packet.events, eventLines);
  }
  const actual = await packets(f.native, '1e30');
  t.diagnostic(JSON.stringify({ expected, actual }));
  await t.test('large budget report matches public number semantics', () => assert.deepEqual(actual.map(packet => packet.window), expected.map(packet => packet.window)));
  await t.test('all three events survive every token strategy', () => assert.deepEqual(actual.map(packet => packet.events), expected.map(packet => packet.events)));
});
