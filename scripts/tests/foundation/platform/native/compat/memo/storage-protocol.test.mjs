import assert from 'node:assert/strict';
import { spawnSync } from 'node:child_process';
import path from 'node:path';
import test from 'node:test';
import { root } from '../../mcp-client.mjs';

test('Memo maintenance private protocols execute against exact native source', { timeout: 120000 }, t => {
  const controller = path.join(root, 'packages/aios-native/internal/memory/store/maintenance/tests/protocol-check.mjs');
  const result = spawnSync(process.execPath, [controller], {
    cwd: root, encoding: 'utf8', windowsHide: true, timeout: 100000, maxBuffer: 16 * 1024 * 1024,
    env: { ...process.env, GOTOOLCHAIN: 'go1.25.0', CGO_ENABLED: '0', GOWORK: 'off',
      GOFLAGS: '-mod=readonly', GOPROXY: 'off', GOSUMDB: 'off' },
  });
  assert.equal(result.error, undefined, result.error?.message);
  assert.equal(result.signal, null, 'protocol controller must finish normally');
  assert.equal(result.status, 0, result.stderr || result.stdout);
  assert.equal(result.stderr, '', 'protocol admission emits one structured observation');
  const observation = JSON.parse(result.stdout);
  assert.equal(observation.kind, 'memo.storage.private-protocol-admission.v1');
  assert.equal(observation.implementationSubstitution, false);
  assert.equal(observation.exit, 0);
  assert.equal(observation.cleaned, true);
  assert.equal(observation.leaves.length, 31);
  assert.equal(new Set(observation.leaves.map(item => item.Package + '\0' + item.Test)).size, 31);
  assert.ok(observation.leaves.every(item => item.Action === 'pass'));
  assert.ok(observation.source.length > 0, 'actual implementation sources must be authenticated');
  t.diagnostic(JSON.stringify({ privateProtocolLeaves: 31, implementationSubstitution: false, cleaned: true }));
});
