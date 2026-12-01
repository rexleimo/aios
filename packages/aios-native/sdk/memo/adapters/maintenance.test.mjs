import assert from 'node:assert/strict';
import fs from 'node:fs';
import path from 'node:path';
import { pathToFileURL } from 'node:url';
import { NativeMemoClient } from '../client.mjs';
import { createMemoProjections } from './projections.mjs';

const sandbox = fs.mkdtempSync(path.join(process.env.TEMP, 'memo-maintenance-'));
const frozen = process.env.AIOS_MEMO_ORACLE_ROOT, binary = process.argv[2];
const roots = { node: path.join(sandbox, 'node'), go: path.join(sandbox, 'go') };
for (const root of Object.values(roots)) fs.mkdirSync(root);
const environments = Object.fromEntries(Object.entries(roots).map(([key, root]) => [key, { ...process.env, AIOS_PROJECT_STATE_DIR: path.join(root, 'state') }]));
const priorState = process.env.AIOS_PROJECT_STATE_DIR;
process.env.AIOS_PROJECT_STATE_DIR = environments.node.AIOS_PROJECT_STATE_DIR;
const client = new NativeMemoClient({ executable: binary, cwd: roots.go, environment: environments.go });
const projections = createMemoProjections(client, { sourceRoot: frozen });
const load = file => import(pathToFileURL(path.join(frozen, 'scripts/lib/memory/memo', file)));
let assertions = 0;
const failures = [];
function normalize(value, key) {
  return JSON.parse(JSON.stringify(value).replaceAll(roots[key].replaceAll('\\', '\\\\'), '<root>').replace(/\d{4}-\d\d-\d\dT\d\d:\d\d:\d\d\.\d{3}Z/gu, '<instant>'));
}
async function equal(label, expected, actual) {
  try { assert.deepEqual(normalize(actual, 'go'), normalize(expected, 'node')); assertions++; }
  catch { failures.push({ label, expected, actual }); }
}
async function call(file, name, args = []) {
  const source = await load(file), native = projections.namespace(file);
  const expected = await source[name](roots.node, ...args), actual = await native[name](roots.go, ...args);
  await equal(`${file}#${name}`, expected, actual);
}
async function failure(fn) { try { return { ok: true, value: await fn() }; } catch (error) { return { ok: false, name: error.name, message: error.message, own: Object.fromEntries(Object.keys(error).map(key => [key, error[key]])) }; } }
try {
  const derived = 'storage/views/derived.mjs', status = 'storage/views/status.mjs', doctor = 'storage/mind/doctor.mjs', migration = 'storage/mind/migration.mjs';
  await call(status, 'getMemoStorageStatus');
  await call(derived, 'sourceDigest', ['file']);
  await call(derived, 'readDerivedManifest', ['file']);
  await call(doctor, 'runMemoStorageDoctor', [{ storage: 'file' }]);
  for (const root of Object.values(roots)) {
    const file = path.join(root, 'state/memo/file/events.jsonl'); fs.mkdirSync(path.dirname(file), { recursive: true });
    fs.writeFileSync(file, '{"eventId":"seed","seq":1,"space":"default","text":"a durable fact","ts":"2024-01-01T00:00:00.000Z"}\n');
  }
  await call(derived, 'rebuildMemoStorage', [{ storage: 'file' }]);
  await call(derived, 'readDerivedManifest', ['file']);
  await call(doctor, 'runMemoStorageDoctor', [{ storage: 'file' }]);
  await call(migration, 'switchMemoStorage', [{ target: 'split' }]);
  await call(status, 'getMemoStorageStatus');
  await call(doctor, 'runMemoStorageDoctor', [{ storage: 'split' }]);
  const file = 'storage/base/lock.mjs', original = await load(file), native = projections.namespace(file);
  for (const name of ['canonical-events', ' dream-gc ', 'BAD_NAME', '', null]) {
    await equal('resolveRootLockPath', await failure(() => original.resolveMemoRootLockPath(roots.node, name, { env: environments.node })), await failure(() => native.resolveMemoRootLockPath(roots.go, name, { env: environments.go })));
  }
  await equal('resolveStorageLockPath', original.resolveMemoStorageLockPath(roots.node, { env: environments.node }), native.resolveMemoStorageLockPath(roots.go, { env: environments.go }));
  for (const key of ['node', 'go']) {
    const lockDir = path.join(roots[key], 'state/memo/.locks'); fs.mkdirSync(lockDir, { recursive: true });
    fs.writeFileSync(path.join(lockDir, 'active.lock'), JSON.stringify({ pid: process.pid, acquiredAt: '2026-01-01T00:00:00.000Z' }));
    fs.writeFileSync(path.join(lockDir, 'invalid.lock'), '{}');
    fs.writeFileSync(path.join(lockDir, 'malformed.lock'), '{bad');
  }
  await equal('inspectLocks', await original.inspectMemoRootLocks(roots.node, { env: environments.node }), await native.inspectMemoRootLocks(roots.go, { env: environments.go }));
  for (const lockName of ['missing', 'invalid', 'malformed', 'active']) await equal(`recover:${lockName}`, await original.recoverStaleMemoRootLock({ workspaceRoot: roots.node, lockName, env: environments.node }), await native.recoverStaleMemoRootLock({ workspaceRoot: roots.go, lockName, env: environments.go }));
  for (const method of ['withMemoRootLock', 'withMemoStorageLock']) {
    const observations = {};
    for (const key of ['node', 'go']) {
      const api = key === 'node' ? original : native, root = roots[key], env = environments[key];
      const lockPath = api.resolveMemoStorageLockPath(root, { env });
      observations[key] = await api[method]({ workspaceRoot: root, lockName: 'canonical-events', env }, async () => {
        const metadata = JSON.parse(fs.readFileSync(lockPath));
        assert.deepEqual(Object.keys(metadata), ['schemaVersion', 'lockId', 'pid', 'acquiredAt']);
        assert.equal(metadata.schemaVersion, 1); assert.ok(metadata.pid > 0 && metadata.lockId);
        if (key === 'go') assert.equal(projections.namespace('storage/base/normalizers.mjs').normalizeLimit(12n), 12);
        return { nested: { z: 1, a: 2 }, absent: undefined, map: new Map([['x', 1]]) };
      });
      assert.equal(fs.existsSync(lockPath), false); assertions++;
      const thrown = new Error('callback failure'); thrown.code = 'CALLBACK_TEST';
      const caught = await failure(() => api[method]({ workspaceRoot: root, lockName: 'canonical-events', env }, () => { throw thrown; }));
      assert.deepEqual(caught, { ok: false, name: 'Error', message: 'callback failure', own: { code: 'CALLBACK_TEST' } }); assertions++;
      assert.equal(fs.existsSync(lockPath), false); assertions++;
    }
    assert.deepEqual(observations.go, observations.node); assertions++;
  }
  const bodyFailures = [[], [{ workspaceRoot: roots.node }], [{ workspaceRoot: roots.node, lockName: 'invalid!' }, () => null]];
  for (const args of bodyFailures) {
    const nativeArgs = args.map(value => value && typeof value === 'object' ? { ...value, workspaceRoot: roots.go } : value);
    await equal('root-lock-error-precedence', await failure(() => original.withMemoRootLock(...args)), await failure(() => native.withMemoRootLock(...nativeArgs)));
  }
} finally {
  await client.dispose();
  if (priorState === undefined) delete process.env.AIOS_PROJECT_STATE_DIR; else process.env.AIOS_PROJECT_STATE_DIR = priorState;
  fs.rmSync(sandbox, { recursive: true, force: true });
}
for (const item of failures) console.log(JSON.stringify(item));
console.log(JSON.stringify({ status: failures.length ? 'FAIL' : 'PASS', assertions, failures: failures.length }));
if (failures.length) process.exitCode = 1;
