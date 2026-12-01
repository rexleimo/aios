import assert from 'node:assert/strict';
import { spawnSync } from 'node:child_process';
import { mkdir, mkdtemp, readFile, rm } from 'node:fs/promises';
import os from 'node:os';
import path from 'node:path';
import test from 'node:test';
import { binary, cleanup, root } from './mcp-client.mjs';
import {
  DEPRECATED_MEMO_NODE_FALLBACK_WARNING,
  runMemoryFamilyCommand,
} from '../../../../lib/tooling/cli/dispatch/memory.mjs';
import { parseArgs } from '../../../../lib/tooling/cli/parse-args.mjs';

async function fixture(t) {
  const directory = await mkdtemp(path.join(os.tmpdir(), 'aios-native-memo-frontend-'));
  cleanup(t, () => rm(directory, { recursive: true, force: true }));
  const workspace = path.join(directory, 'project 中文');
  await mkdir(workspace);
  const env = {
    ...process.env, AIOS_HOME: path.join(directory, 'home'),
    AIOS_PROJECT_STATE_DIR: '', AIOS_PROJECT_ROOT: workspace,
    AIOS_NO_WORKSPACE_REGISTRY: '1', NODE_NO_WARNINGS: '1',
  };
  function run(args, native = true) {
    const selected = { ...env };
    if (native) {
      for (const key of Object.keys(selected)) if (key.toUpperCase() === 'PATH') delete selected[key];
      selected.PATH = path.join(directory, 'no-node-on-path');
    }
    const result = spawnSync(native ? binary : process.execPath,
      native ? ['cli', 'memo', ...args] : [path.join(root, 'scripts/aios.mjs'), 'memo', ...args],
      { cwd: directory, env: selected, encoding: 'utf8', windowsHide: true, timeout: 20000 });
    assert.equal(result.error, undefined, result.error?.message);
    return { status: result.status, stdout: result.stdout, stderr: result.stderr };
  }
  return { directory, workspace, env, run };
}

function publicDiagnostic(result) {
  if (result.status === 0) return result;
  const boundary = result.stderr.indexOf('\nError: ');
  if (boundary < 0) return result;
  const message = result.stderr.slice(0, boundary + 1);
  const stack = result.stderr.slice(boundary + 1);
  assert.ok(stack.startsWith(`Error: ${message}`), 'Node wrapper must repeat the exact public diagnostic');
  const frames = stack.slice(`Error: ${message}`.length).trimEnd().split('\n');
  assert.ok(frames.length > 0 && frames.every(frame => /^\s+at /u.test(frame)), 'only implementation stack frames may follow');
  return { ...result, stderr: message };
}

test('native CLI advertises the explicit command frontend independently of MCP', () => {
  const result = spawnSync(binary, ['capabilities'], { encoding: 'utf8', windowsHide: true, timeout: 10000 });
  assert.equal(result.error, undefined);
  assert.equal(result.status, 0, result.stderr);
  const capabilities = JSON.parse(result.stdout);
  assert.ok(capabilities.commands.includes('cli'));
  assert.ok(capabilities.commands.includes('cred'));
  assert.deepEqual(capabilities.services, ['auth', 'browser', 'debug-hub', 'gateway', 'memory', 'shell']);
});

test('native Memo frontend preserves production help and usage errors', async t => {
  const f = await fixture(t);
  for (const args of [['--help'], ['--workspace'], ['add'], ['pin', 'invalid-action']]) {
    // The public diagnostic/exit are portable. The Node wrapper additionally
    // repeats that message with JavaScript implementation stack frames.
    const expected = publicDiagnostic(f.run(args, false));
    const actual = f.run(args);
    assert.deepEqual(actual, expected, `argv=${JSON.stringify(args)}`);
  }
});

test('native Memo frontend uses the project default and explicit Unicode workspace without Node', async t => {
  const f = await fixture(t);
  const actual = f.run(['add', 'frontend default project #fixture', '--no-supersede-hint']);
  assert.equal(actual.status, 0, actual.stderr);
  assert.match(actual.stdout, /^Memo added: .+\r?\n$/u);
  const first = (await readFile(path.join(f.workspace, '.aios/memo/file/events.jsonl'), 'utf8')).trim().split('\n').map(JSON.parse);
  assert.equal(first.length, 1);
  assert.equal(first[0].text, 'frontend default project #fixture');

  const override = path.join(f.directory, 'override 中文');
  await mkdir(override);
  const second = f.run([`--workspace=${override}`, 'add', 'explicit workspace #fixture', '--no-supersede-hint']);
  assert.equal(second.status, 0, second.stderr);
  const rows = (await readFile(path.join(override, '.aios/memo/file/events.jsonl'), 'utf8')).trim().split('\n').map(JSON.parse);
  assert.equal(rows.length, 1);
  assert.equal(rows[0].text, 'explicit workspace #fixture');
  assert.equal((await readFile(path.join(f.workspace, '.aios/memo/file/events.jsonl'), 'utf8')).trim().split('\n').length, 1);
});

test('aios memo CLI delegates through the native Go runtime with exact pass-through', async t => {
  const f = await fixture(t);
  const added = f.run(['add', 'native route note #wave3', '--json', '--no-supersede-hint'], false);
  assert.equal(added.status, 0, added.stderr || added.stdout);
  assert.equal(added.stderr, '');
  const addPayload = JSON.parse(added.stdout);
  assert.match(addPayload.eventId, /^memo:default:/u);
  assert.equal(addPayload.text, 'native route note #wave3');
  assert.deepEqual(addPayload.refs, ['wave3']);
  assert.equal(addPayload.space, 'default');

  const listed = f.run(['list', '--json'], false);
  assert.equal(listed.status, 0, listed.stderr || listed.stdout);
  assert.equal(listed.stderr, '');
  const listPayload = JSON.parse(listed.stdout);
  assert.ok(Array.isArray(listPayload) && listPayload.length === 1);
  assert.equal(listPayload[0].eventId, addPayload.eventId);
  assert.equal(listPayload[0].text, 'native route note #wave3');

  const recalled = f.run(['recall', 'wave3', '--json'], false);
  assert.equal(recalled.status, 0, recalled.stderr || recalled.stdout);
  assert.equal(recalled.stderr, '');
  const recallPayload = JSON.parse(recalled.stdout);
  assert.ok(Array.isArray(recallPayload) && recallPayload.length >= 1);
  assert.equal(recallPayload[0].sessionId, 'workspace-memory--default');
  assert.match(recallPayload[0].summary, /native route note #wave3/u);

  const guiSmoke = f.run(['gui', '--port', '4529', '--project', 'wave3-demo', '--no-open', '--smoke', '--json'], false);
  assert.equal(guiSmoke.status, 0, guiSmoke.stderr || guiSmoke.stdout);
  assert.equal(guiSmoke.stderr, '');
  const guiPayload = JSON.parse(guiSmoke.stdout);
  assert.equal(guiPayload.ok, true);
  assert.equal(guiPayload.mode, 'native');
  assert.equal(guiPayload.project, 'wave3-demo');
  assert.equal(guiPayload.port, 4529);

  // Non-zero exit codes pass straight through with clean stderr (no JS stack trace).
  const bad = f.run(['add'], false);
  assert.equal(bad.status, 1);
  assert.equal(bad.stdout, '');
  assert.equal(bad.stderr, 'memo add requires text\n\nRun: aios memo --help\n');

  // Explicit --workspace routes to the overridden Unicode workspace through native Go.
  const override = path.join(f.directory, 'route override 中文');
  await mkdir(override);
  const overrideAdd = f.run(['--workspace', override, 'add', 'routed override #tag', '--json', '--no-supersede-hint'], false);
  assert.equal(overrideAdd.status, 0, overrideAdd.stderr || overrideAdd.stdout);
  assert.equal(overrideAdd.stderr, '');
  assert.equal(JSON.parse(overrideAdd.stdout).text, 'routed override #tag');
  const overrideRows = (await readFile(path.join(override, '.aios/memo/file/events.jsonl'), 'utf8')).trim().split('\n').map(JSON.parse);
  assert.equal(overrideRows.length, 1);
  assert.equal(overrideRows[0].text, 'routed override #tag');
});

test('runMemoryFamilyCommand falls back to deprecated Node memo only when native binary is absent', async t => {
  const f = await fixture(t);
  const emptyInstall = path.join(f.directory, 'no-native-install');
  await mkdir(emptyInstall);

  let stdout = '';
  let stderr = '';
  const prevExitCode = process.exitCode;
  const prevNoReg = process.env.AIOS_NO_WORKSPACE_REGISTRY;
  process.env.AIOS_NO_WORKSPACE_REGISTRY = '1';
  try {
    const handled = await runMemoryFamilyCommand(parseArgs(['memo', 'add', 'fallback probe #dep', '--no-supersede-hint']), {
      rootDir: emptyInstall,
      workspaceRoot: f.workspace,
      stdout: { write(chunk) { stdout += String(chunk); return true; } },
      stderr: { write(chunk) { stderr += String(chunk); return true; } },
    });
    assert.equal(handled, true);
    assert.match(stdout, /^Memo added: memo:default:/u);
    assert.equal(stderr, DEPRECATED_MEMO_NODE_FALLBACK_WARNING);
    assert.match(stderr, /deprecated/i);
    assert.equal(stderr.trimEnd().split('\n').length, 1, 'deprecation warning must be a single line');
  } finally {
    process.exitCode = prevExitCode;
    if (prevNoReg === undefined) delete process.env.AIOS_NO_WORKSPACE_REGISTRY;
    else process.env.AIOS_NO_WORKSPACE_REGISTRY = prevNoReg;
  }
});
