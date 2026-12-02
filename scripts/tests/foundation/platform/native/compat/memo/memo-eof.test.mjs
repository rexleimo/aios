import assert from 'node:assert/strict';
import { spawnSync } from 'node:child_process';
import { mkdir, mkdtemp, readFile, readdir, rm, writeFile } from 'node:fs/promises';
import os from 'node:os';
import path from 'node:path';
import { pathToFileURL } from 'node:url';
import test from 'node:test';
import { binary, cleanup, root } from '../../mcp-client.mjs';

// Use the original public parser/handler. Its root wrapper adds stacks; the
// semantic diagnostic is compared exactly here, without normalization.
const sourceRunner = String.raw`
import { readFileSync } from 'node:fs';
const request = JSON.parse(readFileSync(0, 'utf8'));
const { parseMemoArgs } = await import(request.parser);
const { runMemo } = await import(request.handler);
const parsed = parseMemoArgs(['memo', ...request.args]);
if (parsed.help) throw new Error('Unexpected help in Memo EOF source fixture');
const result = { status: 0, stdout: '', stderr: '', code: '' };
const write = process.stderr.write;
process.stderr.write = chunk => { result.stderr += String(chunk); return true; };
try {
  await runMemo(parsed.options, {
    rootDir: parsed.options.workspaceRoot || request.workspace,
    io: { log(text) { result.stdout += String(text) + '\n'; } },
  });
} catch (error) {
  result.status = 1;
  result.stderr += error.message + '\n';
  result.code = error.code || '';
} finally { process.stderr.write = write; }
process.stdout.write(JSON.stringify(result));
`;

const canonical = '.aios/memo/file/events.jsonl';
const mirror = '.aios/context-db/sessions/workspace-memory--default/l2-events.jsonl';
const split = '.aios/memo/split/events/default/000000000001.json';
const config = '.aios/memo/config.json';
const sentinel = { eventId: 'memo-eof-sentinel', seq: 1, ts: '2024-01-01T00:00:00.000Z',
  space: 'default', text: 'canonical sentinel', scope: 'project_shared', role: 'user', kind: 'memo', refs: [], claimStatus: 'verified' };
const row = JSON.stringify(sentinel);

async function put(workspace, relative, value) {
  const file = path.join(workspace, relative);
  await mkdir(path.dirname(file), { recursive: true });
  await writeFile(file, value);
}

async function snapshot(workspace) {
  const entries = [];
  async function visit(directory) {
    const children = await readdir(directory, { withFileTypes: true });
    children.sort((a, b) => a.name.localeCompare(b.name));
    for (const entry of children) {
      const file = path.join(directory, entry.name);
      entries.push([path.relative(workspace, file), entry.isDirectory() ? 'directory' : (await readFile(file)).toString('base64')]);
      if (entry.isDirectory()) await visit(file);
    }
  }
  await visit(workspace);
  return entries;
}

async function fixture(t, input) {
  const temporaryRoot = process.platform === 'win32' && path.basename(os.tmpdir()).toLowerCase() !== 'opencode'
    ? path.join(os.tmpdir(), 'opencode') : os.tmpdir();
  await mkdir(temporaryRoot, { recursive: true });
  const directory = await mkdtemp(path.join(temporaryRoot, 'aios-memo-eof-'));
  cleanup(t, () => rm(directory, { recursive: true, force: true }));
  const workspaces = [path.join(directory, 'source 中文'), path.join(directory, 'native 中文')];
  for (const workspace of workspaces) {
    await mkdir(path.join(workspace, '.aios/memo/.locks'), { recursive: true });
    await put(workspace, 'keep.txt', 'unrelated EOF sentinel\n');
    await put(workspace, canonical, row + '\n');
    await put(workspace, mirror, row + '\n');
    if (input.storage === 'split') await put(workspace, config, '{"active":"split"}');
    await put(workspace, input.file, input.raw);
  }
  const baseEnv = { ...process.env, AIOS_HOME: path.join(directory, 'home'), AIOS_NO_WORKSPACE_REGISTRY: '1',
    AIOS_PROJECT_STATE_DIR: '', NODE_NO_WARNINGS: '1', AIOS_AGENT_ID: '', WORKSPACE_MEMORY_SPACE: '',
    WORKSPACE_MEMORY_MEMO_ENTRY_MAX_CHARS: '', WORKSPACE_MEMORY_PINNED_MAX_CHARS: '',
    AIOS_MEMO_SUPERSEDE_HINT: '0', AIOS_RUNTIME_IDENTITY: '', AIOS_AGENT_PRIVATE_TTL_DAYS: '' };
  if (process.platform === 'win32') baseEnv.AIOS_ICU_LIBRARY_DIR = path.join(root, 'dist/native/icu/win32-x64');
  function run(args, native) {
    const workspace = workspaces[native ? 1 : 0], env = { ...baseEnv, AIOS_PROJECT_ROOT: workspace };
    if (native) {
      for (const key of Object.keys(env)) if (key.toUpperCase() === 'PATH') delete env[key];
      env.PATH = path.join(directory, 'no-node-on-path');
    }
    const request = { workspace, args: ['--workspace', workspace, ...args],
      parser: pathToFileURL(path.join(root, 'scripts/lib/tooling/cli/parse-args/knowledge/memo.mjs')).href,
      handler: pathToFileURL(path.join(root, 'scripts/lib/memory/memo/cli/core/run.mjs')).href };
    const child = spawnSync(native ? binary : process.execPath,
      native ? ['cli', 'memo', ...request.args] : ['--input-type=module', '-e', sourceRunner], {
        cwd: workspace, env, input: native ? undefined : JSON.stringify(request), encoding: 'utf8',
        windowsHide: true, timeout: 8000, maxBuffer: 2 * 1024 * 1024,
      });
    assert.equal(child.error, undefined, `process infrastructure: ${child.error?.message}`);
    assert.equal(child.signal, null, 'process infrastructure: unexpected signal');
    if (!native) {
      assert.equal(child.status, 0, `source adapter infrastructure: ${child.stderr}`);
      assert.equal(child.stderr, '', 'source adapter must capture public stderr');
      return JSON.parse(child.stdout);
    }
    return { status: child.status, stdout: child.stdout, stderr: child.stderr };
  }
  return { workspaces, run };
}

const failures = [
  { name: 'strict config opening-object EOF', file: config, raw: '{', args: ['checkpoint', 'synthetic'],
    message: "Expected property name or '}' in JSON at position 1 (line 1 column 2)" },
  { name: 'strict config comma EOF', file: config, raw: '{"active":"file",', args: ['checkpoint', 'synthetic'],
    message: 'Expected double-quoted property name in JSON at position 17 (line 1 column 18)' },
  { name: 'strict config multiline UTF16 comma EOF', file: config, raw: '{"𰀀":"😀",\r\n"x":1,', args: ['checkpoint', 'synthetic'],
    message: 'Expected double-quoted property name in JSON at position 19 (line 2 column 7)' },
  { name: 'canonical file JSONL UTF16 comma EOF', file: canonical, raw: '{"s":"😀","x":1,\n', args: ['list'],
    message: 'Expected double-quoted property name in JSON at position 16 (line 1 column 17)', code: 'AIOS_MEMO_STORAGE_JSONL_PARSE' },
  { name: 'canonical split JSON UTF16 comma EOF', file: split, storage: 'split', raw: '{"s":"😀","x":1,', args: ['list'],
    message: 'Expected double-quoted property name in JSON at position 16 (line 1 column 17)', code: 'AIOS_MEMO_STORAGE_JSON_PARSE' },
];

function diagnosticPrefix(input, workspace) {
  const file = path.join(workspace, input.file);
  if (input.file === config) return `Invalid memo storage config at ${file}: `;
  if (input.file === canonical) return `Malformed memo JSONL at ${file}:1: `;
  return `Malformed memo JSON at ${file}: `;
}

function diagnostic(input, workspace) {
  return `${diagnosticPrefix(input, workspace)}${input.message}\n`;
}

test('Memo object-property EOF preserves public diagnostics and authority files', { timeout: 40000 }, async t => {
  for (const input of failures) await t.test(input.name, async t => {
    const f = await fixture(t, input), before = await Promise.all(f.workspaces.map(snapshot));
    const source = f.run(input.args, false), actual = f.run(input.args, true);
    const expectedSource = { status: 1, stdout: '', stderr: diagnostic(input, f.workspaces[0]), code: input.code || '' };
    const expectedPrefix = diagnosticPrefix(input, f.workspaces[1]);
    assert.deepEqual(source, expectedSource, 'actual public Node parser/handler must match the accepted contract');
    const after = await Promise.all(f.workspaces.map(snapshot));
    assert.deepEqual(after, before, 'rejection must preserve complete canonical/mirror/sentinel trees and release locks');
    t.diagnostic(`MEMO_EOF_OBSERVATION ${JSON.stringify({ case: input.name, source, actual, expectedPrefix, noMutation: true })}`);
    assert.equal(actual.status, 1, 'compiled native Memo must fail malformed EOF with exit 1');
    assert.equal(actual.stdout, '', 'compiled native Memo must not emit stdout on malformed EOF');
    assert.ok(actual.stderr.startsWith(expectedPrefix) && actual.stderr.endsWith('\n'),
      `compiled native Memo must emit diagnostic with prefix ${JSON.stringify(expectedPrefix)}, got ${JSON.stringify(actual.stderr)}`);
  });

  for (const input of [
    { name: 'valid strict config admits checkpoint', file: config, raw: '{"active":"file","controls":[{},[],1.5e2,true,null,"escaped \\uD800 𰀀 😀"]}', args: ['checkpoint', 'synthetic'], checkpoint: true },
    { name: 'valid canonical file JSONL admits list', file: canonical, raw: row + '\n', args: ['list'] },
    { name: 'valid canonical split JSON admits list', file: split, storage: 'split', raw: row, args: ['list'] },
  ]) await t.test(input.name, async t => {
    const f = await fixture(t, input);
    const protectedPaths = [...new Set(['keep.txt', canonical, mirror, input.file, ...(input.storage === 'split' ? [config] : [])])];
    const protect = () => Promise.all(f.workspaces.flatMap(workspace => protectedPaths.map(relative => readFile(path.join(workspace, relative), 'base64'))));
    const before = await protect(), source = f.run(input.args, false), actual = f.run(input.args, true);
    assert.equal(source.status, 0);
    assert.equal(source.stderr, '');
    assert.equal(source.code, '');
    if (input.checkpoint) {
      assert.match(source.stdout, /^Checkpoint pinned and served: \[checkpoint\] synthetic\n  pinned window \d+\/5000 chars \| 1\/1 entries served\n$/u);
      for (const workspace of f.workspaces) assert.match(await readFile(path.join(workspace, '.aios/memo/file/pinned/default.md'), 'utf8'), /\[checkpoint\] synthetic/u);
    } else assert.equal(source.stdout, '- [2024-01-01T00:00:00.000Z] (memo-eof-sentinel): canonical sentinel\n');
    assert.deepEqual(actual, { status: 0, stdout: source.stdout, stderr: '' }, 'valid control must match the exact public process output');
    assert.deepEqual(await protect(), before, 'valid control must preserve existing canonical/mirror/sentinel bytes');
    t.diagnostic(`MEMO_EOF_OBSERVATION ${JSON.stringify({ case: input.name, source, actual, expected: { status: 0, stdout: source.stdout, stderr: '' } })}`);
  });
});
