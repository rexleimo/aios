import assert from 'node:assert/strict';
import { spawnSync } from 'node:child_process';
import { mkdir, mkdtemp, readFile, readdir, rm, writeFile } from 'node:fs/promises';
import os from 'node:os';
import path from 'node:path';
import { pathToFileURL } from 'node:url';
import test from 'node:test';
import { binary, cleanup, root } from '../../mcp-client.mjs';

// Exercise the original public parser/handler directly. The Node root wrapper
// adds implementation stacks/help; no part of that wrapper is normalized here.
const sourceRunner = `
import { readFileSync } from 'node:fs';
const request = JSON.parse(readFileSync(0, 'utf8'));
const { parseMemoArgs } = await import(request.parser);
const { runMemo } = await import(request.handler);
const parsed = parseMemoArgs(['memo', ...request.args]);
if (parsed.help) throw new Error('Unexpected help in Memo regression source');
const result = { status: 0, stdout: '', stderr: '', code: '' };
const write = process.stderr.write;
process.stderr.write = chunk => { result.stderr += String(chunk); return true; };
try {
  await runMemo(parsed.options, {
    rootDir: parsed.options.workspaceRoot || request.workspace,
    io: { log(text) { result.stdout += String(text) + '\\n'; } },
  });
} catch (error) {
  result.status = 1;
  result.stderr += error.message + '\\n';
  result.code = error.code || '';
} finally { process.stderr.write = write; }
process.stdout.write(JSON.stringify(result));
`;

async function fixture(t) {
  const directory = await mkdtemp(path.join(os.tmpdir(), 'aios-native-memo-compat-'));
  cleanup(t, () => rm(directory, { recursive: true, force: true }));
  const workspaces = [path.join(directory, 'source 中文'), path.join(directory, 'native 中文')];
  for (const workspace of workspaces) await mkdir(workspace);
  const env = {
    ...process.env, AIOS_HOME: path.join(directory, 'home'), AIOS_NO_WORKSPACE_REGISTRY: '1',
    AIOS_PROJECT_STATE_DIR: '', NODE_NO_WARNINGS: '1', AIOS_AGENT_ID: '',
    WORKSPACE_MEMORY_SPACE: '', WORKSPACE_MEMORY_MEMO_ENTRY_MAX_CHARS: '',
    WORKSPACE_MEMORY_PINNED_MAX_CHARS: '', AIOS_MEMO_SUPERSEDE_HINT: '0',
    AIOS_RUNTIME_IDENTITY: '', AIOS_AGENT_PRIVATE_TTL_DAYS: '',
  };
  if (process.platform === 'win32') env.AIOS_ICU_LIBRARY_DIR = path.join(root, 'dist/native/icu/win32-x64');
  function run(args, native) {
    const workspace = workspaces[native ? 1 : 0];
    const selected = { ...env, AIOS_PROJECT_ROOT: workspace };
    if (native) {
      for (const key of Object.keys(selected)) if (key.toUpperCase() === 'PATH') delete selected[key];
      selected.PATH = path.join(directory, 'no-node-on-path');
    }
    const request = {
      workspace, args: ['--workspace', workspace, ...args],
      parser: pathToFileURL(path.join(root, 'scripts/lib/tooling/cli/parse-args/knowledge/memo.mjs')).href,
      handler: pathToFileURL(path.join(root, 'scripts/lib/memory/memo/cli/core/run.mjs')).href,
    };
    const result = spawnSync(native ? binary : process.execPath,
      native ? ['cli', 'memo', ...request.args] : ['--input-type=module', '-e', sourceRunner], {
        cwd: workspace, env: selected, input: native ? undefined : JSON.stringify(request),
        encoding: 'utf8', windowsHide: true, timeout: 15000,
      });
    assert.equal(result.error, undefined, result.error?.message);
    assert.equal(result.signal, null, 'Memo process must finish normally');
    if (!native) {
      assert.equal(result.status, 0, result.stderr);
      assert.equal(result.stderr, '', 'source harness must not emit uncaptured stderr');
      return JSON.parse(result.stdout);
    }
    return { status: result.status, stdout: result.stdout, stderr: result.stderr };
  }
  return { directory, workspaces, run };
}

async function writeBoth(f, relative, text) {
  for (const workspace of f.workspaces) {
    const file = path.join(workspace, relative);
    await mkdir(path.dirname(file), { recursive: true });
    await writeFile(file, text);
  }
}

async function snapshot(workspace) {
  const entries = [];
  async function visit(directory) {
    for (const entry of (await readdir(directory, { withFileTypes: true })).sort((a, b) => a.name.localeCompare(b.name))) {
      const file = path.join(directory, entry.name);
      const relative = path.relative(workspace, file);
      entries.push([relative, entry.isDirectory() ? 'directory' : (await readFile(file)).toString('base64')]);
      if (entry.isDirectory()) await visit(file);
    }
  }
  await visit(workspace);
  return entries;
}

function observe(t, source, actual, expected) {
  t.diagnostic(`MEMO_COMPAT_OBSERVATION ${JSON.stringify({
    case: t.fullName || t.name, source, actual, expected,
    nativeMatches: JSON.stringify(actual) === JSON.stringify(expected),
  })}`);
}

async function rejectWithoutMutation(t, { file, raw, args, suffix, code = '' }) {
  const f = await fixture(t);
  await writeBoth(f, 'keep.txt', 'unrelated sentinel\n');
  await writeBoth(f, file, raw);
  // Invalid confidence acquires/relinquishes the canonical lock. Precreate its
  // directory so full tree equality also checks that no persistent lock remains.
  for (const workspace of f.workspaces) await mkdir(path.join(workspace, '.aios/memo/.locks'), { recursive: true });
  const before = await Promise.all(f.workspaces.map(snapshot));
  const source = f.run(args, false);
  const actual = f.run(args, true);
  const diagnostic = workspace => suffix(workspace) + '\n';
  assert.deepEqual(source, { status: 1, stdout: '', stderr: diagnostic(f.workspaces[0]), code }, 'public Node source must match fixed expected diagnostic');
  const expectedPrefix = suffix(f.workspaces[1]).split(': ').slice(0, 1).join(': ') + ': ';
  const after = await Promise.all(f.workspaces.map(snapshot));
  assert.deepEqual(after, before, 'rejection must not modify canonical, mirror or unrelated fixture paths');
  observe(t, source, actual, { status: 1, stdout: '', stderrPrefix: expectedPrefix });
  assert.equal(actual.status, 1, 'native Memo must exit 1 on malformed JSON');
  assert.equal(actual.stdout, '', 'native Memo must not write stdout on malformed JSON');
  assert.ok(actual.stderr.startsWith(expectedPrefix), `native Memo diagnostic prefix mismatch: ${actual.stderr}`);
  assert.equal(actual.stderr.trimEnd().split('\n').length, 1, 'native Memo must emit one diagnostic line');
}

const configCases = [
  ['leading-zero', '{"active":01}', 'Unexpected number in JSON at position 11 (line 1 column 12)'],
  ['incomplete-fraction', '{"active":1.}', 'Unterminated fractional number in JSON at position 12 (line 1 column 13)'],
  ['incomplete-exponent', '{"active":1e}', 'Exponent part is missing a number in JSON at position 12 (line 1 column 13)'],
  ['partial-literal', '{"active":tru}', 'Unexpected token \'}\', "{"active":tru}" is not valid JSON'],
  ['trailing-object-comma', '{"active":"file",}', 'Expected double-quoted property name in JSON at position 17 (line 1 column 18)'],
  ['trailing-array-comma', '[1,]', 'Unexpected token \']\', "[1,]" is not valid JSON'],
  ['trailing-top-level', 'true false', 'Unexpected non-whitespace character after JSON at position 5 (line 1 column 6)'],
  ['missing-property-separator', '{"active":"file"\n"x":2}', 'Expected \',\' or \'}\' after property value in JSON at position 17 (line 2 column 1)'],
  ['undefined-token', '{"active":undefined}', 'Unexpected token \'u\', "{"active":undefined}" is not valid JSON'],
];

test('Memo strict config diagnostic compatibility (F1)', async t => {
  for (const [name, raw, message] of configCases) {
    await t.test(name, async t => rejectWithoutMutation(t, {
      file: '.aios/memo/config.json', raw, args: ['checkpoint', 'synthetic'],
      suffix: workspace => `Invalid memo storage config at ${path.join(workspace, '.aios/memo/config.json')}: ${message}`,
    }));
  }
});

const eventCases = [
  ['leading-zero', '{"text":"x","scope":01}', 'Unexpected number in JSON at position 21 (line 1 column 22)'],
  ['partial-literal', '{"text":"x","scope":tru}', 'Unexpected token \'}\', ..."scope":tru}" is not valid JSON'],
  ['incomplete-fraction', '1.', 'Unterminated fractional number in JSON at position 2 (line 1 column 3)'],
  ['unexpected-end', '{"text":', 'Unexpected end of JSON input'],
];

test('Memo canonical JSONL diagnostic compatibility (F1)', async t => {
  for (const [name, raw, message] of eventCases) {
    await t.test(name, async t => rejectWithoutMutation(t, {
      file: '.aios/memo/file/events.jsonl', raw: raw + '\n', args: ['list'],
      code: 'AIOS_MEMO_STORAGE_JSONL_PARSE',
      suffix: workspace => `Malformed memo JSONL at ${path.join(workspace, '.aios/memo/file/events.jsonl')}:1: ${message}`,
    }));
  }
});

const sentinel = JSON.stringify({ eventId: 'sentinel', seq: 1, ts: '2024-01-01T00:00:00.000Z', space: 'default', text: 'sentinel', scope: 'project_shared', role: 'user', kind: 'memo', refs: [], claimStatus: 'verified' }) + '\n';

async function invalidConfidence(t, value, expectedLower) {
  const f = await fixture(t);
  await writeBoth(f, '.aios/memo/file/events.jsonl', sentinel);
  await writeBoth(f, '.aios/context-db/sessions/workspace-memory--default/l2-events.jsonl', sentinel);
  await writeBoth(f, 'keep.txt', 'unrelated sentinel\n');
  for (const workspace of f.workspaces) await mkdir(path.join(workspace, '.aios/memo/.locks'), { recursive: true });
  const before = await Promise.all(f.workspaces.map(snapshot));
  const args = ['add', 'synthetic evidence', '--confidence', value, '--no-supersede-hint'];
  const source = f.run(args, false);
  const actual = f.run(args, true);
  const stderr = `extraction confidence must be one of: high, medium (got ${JSON.stringify(expectedLower)})\n`;
  assert.deepEqual(source, { status: 1, stdout: '', stderr, code: 'extraction:bad-confidence' });
  const expected = { status: 1, stdout: '', stderr };
  assert.deepEqual(await Promise.all(f.workspaces.map(snapshot)), before, 'invalid confidence must not append canonical/mirror events or change other fixture state');
  observe(t, source, actual, expected);
  assert.deepEqual(actual, expected, 'native confidence diagnostic must retain Unicode17 lowercase');
}

async function appendedRecord(t, f, args, { text, refs, confidence }) {
  const source = f.run(args, false);
  const actual = f.run(args, true);
  let expectedNative;
  for (let i = 0; i < f.workspaces.length; i += 1) {
    const workspace = f.workspaces[i];
    const canonical = (await readFile(path.join(workspace, '.aios/memo/file/events.jsonl'), 'utf8')).trim().split('\n').map(JSON.parse);
    const mirror = (await readFile(path.join(workspace, '.aios/context-db/sessions/workspace-memory--default/l2-events.jsonl'), 'utf8')).trim().split('\n').map(JSON.parse);
    assert.equal(canonical.length, 1);
    assert.equal(mirror.length, 1);
    const row = canonical[0];
    assert.match(row.eventId, /^memo:default:\d{17}-[a-f0-9]{8}$/u);
    assert.deepEqual({ text: row.text, refs: row.refs, confidence: row.confidence, scope: row.scope, role: row.role, claimStatus: row.claimStatus }, { text, refs, confidence, scope: 'project_shared', role: 'user', claimStatus: 'verified' });
    assert.equal(mirror[0].text, text);
    assert.deepEqual(mirror[0].refs, refs);
    const expected = { status: 0, stdout: `Memo added: ${row.eventId}\n`, stderr: '' };
    assert.deepEqual(i === 0 ? { status: source.status, stdout: source.stdout, stderr: source.stderr } : actual, expected);
    if (i === 1) expectedNative = expected;
  }
  assert.equal(source.code, '');
  observe(t, source, actual, expectedNative);
}

test('Memo confidence normalization and ordinary controls (F2)', async t => {
  for (const [name, value, expectedLower] of [
    ['ASCII-low-with-ESC', 'low\u001b', 'low\u001b'], ['fullwidth-MEDIUM', 'ＭＥＤＩＵＭ', 'ｍｅｄｉｕｍ'],
  ]) await t.test(name, t => invalidConfidence(t, value, expectedLower));
  await t.test('ASCII-HIGH', async t => {
    const f = await fixture(t);
    await appendedRecord(t, f, ['add', 'synthetic evidence', '--confidence', 'HIGH', '--no-supersede-hint'], { text: 'synthetic evidence', refs: [], confidence: 'high' });
  });
});

test('Memo whitespace reuse preserves BOM NEL and UTF16 tags (S1)', async t => {
  await t.test('BOM trims while NEL content and supplementary tags survive', async t => {
    const f = await fixture(t);
    const text = 'safe\u00a0#𰀀\u0085#tag';
    await appendedRecord(t, f, ['add', '\ufeff  ' + text + ' \ufeff', '--confidence', '\ufeffHIGH\ufeff', '--no-supersede-hint'], { text, refs: ['𰀀', 'tag'], confidence: 'high' });
    for (const native of [false, true]) {
      const result = f.run(['list'], native);
      assert.equal(result.status, 0);
      assert.equal(result.stderr, '');
      assert.ok(result.stdout.endsWith(': safe #𰀀\u0085#tag\n'), 'list collapses ECMAScript whitespace but preserves NEL');
    }
  });
  await t.test('NEL does not trim from confidence', t => invalidConfidence(t, '\u0085HIGH\u0085', '\u0085high\u0085'));
});
