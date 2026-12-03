import assert from 'node:assert/strict';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { createHash } from 'node:crypto';
import { spawnSync } from 'node:child_process';
import { fileURLToPath, pathToFileURL } from 'node:url';
import test from 'node:test';
import { privateFiles } from '../../../lib/environment/fs/private-file.mjs';
import { resolveNativeRuntime } from '../../../lib/foundation/platform/native-runtime.mjs';
import { assertPrivateBackup } from '../clients/mcp/assert-private-backup.mjs';

const root = fileURLToPath(new URL('../../../../', import.meta.url));
const options = { encoding: 'utf8', flag: 'wx', mode: 0o600 };
function temporary(t) {
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'aios-private-file-'));
  t.after(() => fs.rmSync(dir, { recursive: true, force: true }));
  return dir;
}

test('valid Unicode, spaces, apostrophes and shell metacharacters retain exact filenames', async t => {
  const dir = temporary(t), names = ["é 空間 ' & ; (backup) 🔒", "e\u0301 空間 ' & ; (backup) 🔒"];
  const referenceDir = temporary(t);
  for (const name of names) {
    const file = path.join(dir, name);
    try {
      fs.writeFileSync(path.join(referenceDir, name), name, { flag: 'wx' });
    } catch (error) {
      if (error.code !== 'EEXIST') throw error;
      await assert.rejects(privateFiles.writeExclusive(file, name, options), { code: 'EEXIST' });
      continue;
    }
    await privateFiles.writeExclusive(file, name, options);
  }
  const expectedNames = fs.readdirSync(referenceDir).sort();
  assert.deepEqual(fs.readdirSync(dir).sort(), expectedNames);
  for (const name of expectedNames) {
    const file = path.join(dir, name);
    assert.deepEqual(fs.readFileSync(file), fs.readFileSync(path.join(referenceDir, name)));
    assertPrivateBackup(file);
  }
  if (process.platform === 'win32') {
    await assert.rejects(privateFiles.writeExclusive(path.join(dir, 'invalid"quote'), 'SECRET_invalid_path', options));
    await assert.rejects(privateFiles.writeExclusive(path.join(dir, 'invalid\ud800'), 'SECRET_invalid_path', options), { code: 'EINVAL' });
    assert.deepEqual(fs.readdirSync(dir).sort(), expectedNames);
  }
});

test('shared exclusive boundary preserves binary bytes, actual privacy and collision identity', async t => {
  const dir = temporary(t), file = path.join(dir, 'backup');
  const bytes = Buffer.from([0, 255, 254, 13, 10, 65]);
  await privateFiles.writeExclusive(file, bytes, options);
  assert.deepEqual(fs.readFileSync(file), bytes);
  assertPrivateBackup(file);
  const before = fs.statSync(file);
  await assert.rejects(privateFiles.writeExclusive(file, 'must never overwrite', options), { code: 'EEXIST' });
  assert.deepEqual(fs.readFileSync(file), bytes);
  assert.equal(fs.statSync(file).ino, before.ino);
  assert.equal(fs.statSync(file).mode, before.mode);
  assertPrivateBackup(file);
});

test('shared exclusive boundary refuses symlink without changing target or permissions', async t => {
  const dir = temporary(t), target = path.join(dir, 'target'), link = path.join(dir, 'link');
  fs.writeFileSync(target, 'external bytes', { mode: 0o644 });
  fs.symlinkSync(target, link);
  const before = fs.statSync(target);
  await assert.rejects(privateFiles.writeExclusive(link, 'private-new-content', options));
  assert.equal(fs.readFileSync(target, 'utf8'), 'external bytes');
  assert.equal(fs.statSync(target).mode, before.mode);
  assert.equal(fs.statSync(target).ino, before.ino);
  assert.equal(fs.lstatSync(link).isSymbolicLink(), true);
});

test('missing-parent failure cannot echo private input', async t => {
  const file = path.join(temporary(t), 'missing', 'backup');
  await assert.rejects(privateFiles.writeExclusive(file, 'SECRET_fixture_input', options), error => {
    assert.equal(String(error).includes('SECRET_fixture_input'), false);
    return true;
  });
  assert.equal(fs.existsSync(file), false);
});

test('public native private-file CLI emits metadata and refuses invalid args without secret output', t => {
  const binary = resolveNativeRuntime(root, { command: 'cli', completeArtifact: true });
  assert.ok(binary, 'actual built native CLI required');
  const file = path.join(temporary(t), 'public-backup'), input = 'SECRET_cli_fixture\x00\xff';
  const invoke = args => spawnSync(binary, ['cli', 'private-file', ...args], { input, encoding: 'utf8', timeout: 15000, windowsHide: true });
  const created = invoke(['create', file]);
  assert.equal(created.status, 0, created.stderr);
  assert.deepEqual(JSON.parse(created.stdout), { schemaVersion: 1, private: true, bytes: Buffer.byteLength(input) });
  assert.equal(created.stdout.includes('SECRET_'), false);
  assertPrivateBackup(file);
  for (const args of [[], ['create'], ['create', 'relative'], ['create', file], ['create', file, 'extra']]) {
    const failed = invoke(args);
    assert.notEqual(failed.status, 0);
    assert.equal((failed.stdout + failed.stderr).includes('SECRET_'), false);
  }
  assert.equal(fs.readFileSync(file, 'utf8'), input);
});

test('Windows adapter fails closed for absent or unsupported runtime without fallback', async t => {
  if (process.platform !== 'win32') {
    // POSIX path is intentionally the original async fs API, independent of native artifacts.
    const file = path.join(temporary(t), 'posix');
    await privateFiles.writeExclusive(file, 'posix', options);
    assert.equal(fs.statSync(file).mode & 0o777, 0o600);
    return;
  }
  const dir = temporary(t);
  for (const relative of ['scripts/lib/environment/fs/private-file.mjs', 'scripts/lib/foundation/platform/native-runtime.mjs']) {
    fs.mkdirSync(path.dirname(path.join(dir, relative)), { recursive: true });
    fs.copyFileSync(path.join(root, relative), path.join(dir, relative));
  }
  const isolated = await import(pathToFileURL(path.join(dir, 'scripts/lib/environment/fs/private-file.mjs')));
  const target = path.join(dir, 'never-created');
  await assert.rejects(isolated.privateFiles.writeExclusive(target, 'SECRET_missing_runtime', options), { code: 'NATIVE_PRIVATE_FILE_UNAVAILABLE' });
  assert.equal(fs.existsSync(target), false);
  // Real executable with a hash-bound cli manifest, but no private-file command.
  const runtime = path.join(dir, 'dist/native/win32-x64');
  fs.mkdirSync(runtime, { recursive: true });
  fs.copyFileSync(process.execPath, path.join(runtime, 'aios-native.exe'));
  fs.writeFileSync(path.join(runtime, 'capabilities.json'), JSON.stringify({ schemaVersion: 1, runtime: 'aios-native',
    platform: 'win32', arch: 'x64', commands: ['cli'], services: ['shell'],
    binarySha256: createHash('sha256').update(fs.readFileSync(process.execPath)).digest('hex') }));
  await assert.rejects(isolated.privateFiles.writeExclusive(target, 'SECRET_old_runtime', options), error => {
    assert.equal(error.code, 'EPRIVATEFILE');
    assert.equal(String(error).includes('SECRET_'), false);
    return true;
  });
  assert.equal(fs.existsSync(target), false);
});

async function registryPathFixture(t) {
  const dir = temporary(t), registryRoot = path.join(dir, 'registry');
  const api = await import('../../../lib/tooling/model-router/entry/registry.mjs');
  const file = api.registryFilePath({ rootDir: registryRoot });
  const before = '  {"providers":{},"models":{}}\n\n';
  fs.mkdirSync(path.dirname(file), { recursive: true });
  fs.writeFileSync(file, before);
  return { dir, registryRoot, api, file, before };
}

async function saveAndCheckRegistry(f, backupDir, actualBackupDir) {
  const document = { providers: {}, models: {}, targetRefVersion: 1 };
  const saved = await f.api.saveRegistryDocument(document, { rootDir: f.registryRoot, backupDir });
  assert.equal(saved, f.file);
  assert.equal(fs.readFileSync(f.file, 'utf8'), JSON.stringify(document, null, 2) + '\n');
  const names = fs.readdirSync(actualBackupDir);
  assert.equal(names.length, 1);
  const backup = path.join(actualBackupDir, names[0]);
  assert.equal(fs.readFileSync(backup, 'utf8'), f.before);
  assertPrivateBackup(backup);
}

test('SPEC-1 public registry save preserves ordinary relative backupDir and exact private bytes', async t => {
  const f = await registryPathFixture(t), cwd = process.cwd();
  process.chdir(f.dir);
  try {
    const relative = "relative backups é ' &";
    // The original Node contract genuinely accepts this relative path in caller cwd.
    fs.mkdirSync(relative);
    await fs.promises.writeFile(path.join(relative, 'node-control'), 'control bytes', { flag: 'wx', mode: 0o600 });
    assert.equal(fs.readFileSync(path.join(f.dir, relative, 'node-control'), 'utf8'), 'control bytes');
    fs.unlinkSync(path.join(relative, 'node-control'));
    await saveAndCheckRegistry(f, relative, path.join(f.dir, relative));
  } finally { process.chdir(cwd); }
});

test('SPEC-1 public MCP relative backupDir retains rollback and private original config', async t => {
  const dir = temporary(t), cwd = process.cwd();
  const { installServer } = await import('../../../lib/clients/mcp/install-policy.mjs');
  const filePath = path.join(dir, 'settings.json'), original = '{"keep":"opaque original","mcpServers":{}}\n';
  fs.writeFileSync(filePath, original);
  process.chdir(dir);
  try {
    const result = await installServer({ clientId: 'claude', scope: 'home', serverName: 'aios-search',
      entry: { type: 'stdio', command: 'node', args: ['/fake/fixture.mjs'] }, filePath, ledgerDir: path.join(dir, 'ledger'),
      backupDir: 'relative-mcp-backups', writeImpl: async () => { throw new Error('injected ledger failure'); } });
    assert.equal(result.status, 'rejected');
    assert.equal(result.reason, 'ledger-unavailable');
    assert.equal(result.rolledBack, 'restored-from-backup');
    assert.equal(fs.readFileSync(filePath, 'utf8'), original);
    assert.equal(fs.readFileSync(result.backupPath, 'utf8'), original);
    assertPrivateBackup(path.resolve(result.backupPath));
    assert.equal(fs.existsSync(path.join(dir, 'ledger', 'claude.json')), false);
  } finally { process.chdir(cwd); }
});

for (const parent of ['COM0', 'LPT0']) {
  test(`SPEC-2 public registry accepts ordinary ${parent} parent with actual private DACL`, async t => {
    const f = await registryPathFixture(t), backupDir = path.join(f.dir, parent, 'backups');
    fs.mkdirSync(backupDir, { recursive: true });
    const control = path.join(backupDir, 'node-control');
    await fs.promises.writeFile(control, 'control bytes', { flag: 'wx', mode: 0o600 });
    assert.equal(fs.readFileSync(control, 'utf8'), 'control bytes');
    fs.unlinkSync(control);
    await saveAndCheckRegistry(f, backupDir, backupDir);
  });
}

test('SPEC-1 raw encoding and drive-aware Windows paths retain actual Node targets', async t => {
  const dir = temporary(t), cwd = process.cwd();
  process.chdir(dir);
  try {
    if (process.platform !== 'win32') {
      await privateFiles.writeExclusive('ordinary-relative-posix', 'posix control', options);
      assert.equal(fs.readFileSync(path.join(dir, 'ordinary-relative-posix'), 'utf8'), 'posix control');
      assertPrivateBackup(path.join(dir, 'ordinary-relative-posix'));
      return;
    }
    const drive = path.parse(dir).root.slice(0, 2);
    const forms = [[drive + 'node-drive-relative', 'node-drive-relative'],
      [dir.slice(drive.length) + path.sep + 'node-rooted', 'node-rooted']];
    for (const [raw, leaf] of forms) {
      assert.equal(path.resolve(raw), path.join(dir, leaf), 'control must stay inside owned Temp');
      await fs.promises.writeFile(raw, 'actual Node control', options);
      assert.equal(fs.readFileSync(path.join(dir, leaf), 'utf8'), 'actual Node control');
      const privatePath = raw + '-private';
      await privateFiles.writeExclusive(privatePath, 'SECRET_drive_aware', options);
      assert.equal(fs.readFileSync(path.join(dir, leaf + '-private'), 'utf8'), 'SECRET_drive_aware');
      assertPrivateBackup(path.join(dir, leaf + '-private'));
    }
    const malformed = dir + '\\bad\ud800\\..\\erased-malformed';
    assert.equal(path.resolve(malformed).isWellFormed(), true, 'normalization would erase malformed component');
    await assert.rejects(privateFiles.writeExclusive(malformed, 'SECRET_malformed', options), { code: 'EINVAL' });
    assert.equal(fs.existsSync(path.join(dir, 'erased-malformed')), false);
  } finally { process.chdir(cwd); }
});

function callerBackupPath(dir, form) {
  if (process.platform !== 'win32') return path.join(dir, form + '-backups');
  const drive = path.parse(dir).root.slice(0, 2);
  return form === 'drive-relative' ? drive + form + '-backups' : dir.slice(drive.length) + path.sep + form + '-backups';
}

for (const form of ['drive-relative', 'rooted-without-drive']) {
  test(`SPEC-1 public registry ${form} backupDir preserves actual caller target`, async t => {
    const f = await registryPathFixture(t), cwd = process.cwd();
    process.chdir(f.dir);
    try {
      const raw = callerBackupPath(f.dir, form), expected = path.join(f.dir, form + '-backups');
      assert.equal(path.resolve(raw), expected);
      fs.mkdirSync(raw);
      const control = path.join(raw, 'node-control');
      await fs.promises.writeFile(control, 'caller target control', options);
      assert.equal(fs.readFileSync(path.join(expected, 'node-control'), 'utf8'), 'caller target control');
      fs.unlinkSync(control);
      await saveAndCheckRegistry(f, raw, expected);
    } finally { process.chdir(cwd); }
  });

  test(`SPEC-1 public MCP ${form} backupDir preserves rollback and private bytes`, async t => {
    const dir = temporary(t), cwd = process.cwd();
    const { installServer } = await import('../../../lib/clients/mcp/install-policy.mjs');
    const filePath = path.join(dir, 'settings.json'), original = '{"keep":"drive-aware original","mcpServers":{}}\n';
    fs.writeFileSync(filePath, original);
    process.chdir(dir);
    try {
      const raw = callerBackupPath(dir, form), expected = path.join(dir, form + '-backups');
      assert.equal(path.resolve(raw), expected);
      fs.mkdirSync(raw);
      await fs.promises.writeFile(path.join(raw, 'node-control'), 'actual caller target', options);
      assert.equal(fs.readFileSync(path.join(expected, 'node-control'), 'utf8'), 'actual caller target');
      fs.unlinkSync(path.join(raw, 'node-control'));
      const result = await installServer({ clientId: 'claude', scope: 'home', serverName: 'aios-search',
        entry: { type: 'stdio', command: 'node', args: ['/fake/fixture.mjs'] }, filePath, ledgerDir: path.join(dir, 'ledger'),
        backupDir: raw, writeImpl: async () => { throw new Error('injected ledger failure'); } });
      assert.equal(result.status, 'rejected');
      assert.equal(result.reason, 'ledger-unavailable');
      assert.equal(result.rolledBack, 'restored-from-backup');
      assert.equal(path.dirname(path.resolve(result.backupPath)), expected);
      assert.equal(fs.readdirSync(expected).length, 1);
      assert.equal(fs.readFileSync(filePath, 'utf8'), original);
      assert.equal(fs.readFileSync(result.backupPath, 'utf8'), original);
      assertPrivateBackup(path.resolve(result.backupPath));
      assert.equal(fs.existsSync(path.join(dir, 'ledger', 'claude.json')), false);
    } finally { process.chdir(cwd); }
  });
}

function inventory(dir) {
  return fs.readdirSync(dir, { recursive: true }).sort();
}

for (const [label, surrogate] of [['high', '\ud800'], ['low', '\udfff']]) {
  test(`SPEC-3 public registry rejects erased malformed ${label} UTF16 before mutation`, async t => {
    const f = await registryPathFixture(t), before = inventory(f.dir), stat = fs.statSync(f.file);
    const backupDir = f.dir + path.sep + 'bad' + surrogate + path.sep + '..' + path.sep + 'never-backups';
    assert.equal(backupDir.isWellFormed(), false);
    assert.equal(path.join(backupDir, 'name').isWellFormed(), true);
    if (process.platform !== 'win32') {
      await saveAndCheckRegistry(f, backupDir, path.join(f.dir, 'never-backups'));
      return;
    }
    await assert.rejects(f.api.saveRegistryDocument({ providers: {}, models: {}, targetRefVersion: 1 }, { rootDir: f.registryRoot, backupDir }), { code: 'EINVAL' });
    assert.equal(fs.readFileSync(f.file, 'utf8'), f.before);
    assert.equal(fs.statSync(f.file).ino, stat.ino);
    assert.deepEqual(inventory(f.dir), before);
  });

  test(`SPEC-3 public MCP rejects erased malformed ${label} UTF16 before mutation`, async t => {
    const dir = temporary(t), { installServer } = await import('../../../lib/clients/mcp/install-policy.mjs');
    const filePath = path.join(dir, 'settings.json'), original = '{"keep":"malformed original","mcpServers":{}}\n';
    fs.writeFileSync(filePath, original);
    const before = inventory(dir), stat = fs.statSync(filePath);
    const backupDir = dir + path.sep + 'bad' + surrogate + path.sep + '..' + path.sep + 'never-backups';
    assert.equal(backupDir.isWellFormed(), false);
    assert.equal(path.join(backupDir, 'name').isWellFormed(), true);
    const result = await installServer({ clientId: 'claude', scope: 'home', serverName: 'aios-search',
      entry: { type: 'stdio', command: 'node', args: ['/fake/fixture.mjs'] }, filePath, ledgerDir: path.join(dir, 'ledger'),
      backupDir, writeImpl: async () => { throw new Error('injected ledger failure'); } });
    assert.equal(result.status, 'rejected');
    assert.equal(fs.readFileSync(filePath, 'utf8'), original);
    if (process.platform !== 'win32') {
      assert.equal(result.reason, 'ledger-unavailable');
      assert.equal(result.rolledBack, 'restored-from-backup');
      assertPrivateBackup(path.resolve(result.backupPath));
      return;
    }
    assert.equal(result.reason, 'transaction-failed');
    assert.equal(result.detail, 'Private backup creation failed; original configuration preserved.');
    assert.equal(fs.statSync(filePath).ino, stat.ino);
    assert.deepEqual(inventory(dir), before);
  });
}
