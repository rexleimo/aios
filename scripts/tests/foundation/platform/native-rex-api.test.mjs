import assert from 'node:assert/strict';
import { spawnSync } from 'node:child_process';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { fileURLToPath } from 'node:url';
import test from 'node:test';

import { evaluateSoftwareRequest } from '../../../../rex-harness/src/index.mjs';

const root = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '../../../..');
const nativeName = process.platform === 'win32' ? 'aios-native.exe' : 'aios-native';
const targeted = path.join(root, 'dist/native', `${process.platform}-${process.arch}`, nativeName);
const native = fs.existsSync(targeted) ? targeted : path.join(root, 'dist/native', nativeName);

function invoke(t, operation, input) {
  assert.ok(fs.existsSync(native), 'build the native runtime before its integration tests');
  const workspace = fs.mkdtempSync(path.join(os.tmpdir(), 'aios-native-rex-'));
  t.after(() => fs.rmSync(workspace, { recursive: true, force: true }));
  const child = spawnSync(native, [
    'rex-api', '--executable', process.execPath,
    '--entry', path.join(root, 'rex-harness/bin/rex-harness.mjs'),
    '--root', workspace, '--operation', operation,
  ], { input, encoding: 'utf8', windowsHide: true, timeout: 15_000 });
  assert.equal(child.error, undefined, child.error?.message);
  return child;
}

test('native Rex host returns the external product canonical decision', (t) => {
  const request = {
    explicitIntent: 'read-only',
    observations: [{ kind: 'change.behavior-requested', evidenceRefs: ['intent:original-caller-reference'] }],
  };
  const child = invoke(t, 'request.evaluate', JSON.stringify({ request }));
  assert.equal(child.status, 0, child.stderr);
  assert.deepEqual(JSON.parse(child.stdout), JSON.parse(JSON.stringify(evaluateSoftwareRequest(request))));
  assert.equal(child.stderr, '');
});

test('native Rex host preserves rejection without echoing request data', (t) => {
  const secret = 'synthetic-private-fixture-value';
  const child = invoke(t, 'operation.unsupported', JSON.stringify({ secret }));
  assert.equal(child.status, 1);
  assert.equal(child.stdout, '');
  assert.equal(JSON.parse(child.stderr).level, 'ERROR');
  assert.doesNotMatch(child.stderr, new RegExp(secret));
});

test('native Rex host refuses invalid JSON parameters', (t) => {
  const child = invoke(t, 'request.evaluate', '{invalid-json');
  assert.equal(child.status, 1);
  assert.equal(child.stdout, '');
  assert.match(JSON.parse(child.stderr).error, /cannot be encoded as JSON/u);
});
