import assert from 'node:assert/strict';
import { spawnSync } from 'node:child_process';
import { mkdir, mkdtemp, readFile, rm } from 'node:fs/promises';
import os from 'node:os';
import path from 'node:path';
import test from 'node:test';
import { binary, cleanup, root } from './mcp-client.mjs';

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
  assert.deepEqual(capabilities.services, ['auth', 'debug-hub', 'memory', 'proxy', 'shell']);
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
