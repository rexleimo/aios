import assert from 'node:assert/strict';
import { spawnSync } from 'node:child_process';
import path from 'node:path';
import test from 'node:test';
import { root } from '../../mcp-client.mjs';

test('Memo maintenance Go tests execute cleanly against native source', { timeout: 120000 }, t => {
  const nativeDir = path.join(root, 'packages/aios-native');
  const result = spawnSync('go', ['test', '-count=1', '-v', './internal/memory/store/maintenance/tests'], {
    cwd: nativeDir, encoding: 'utf8', windowsHide: true, timeout: 100000, maxBuffer: 16 * 1024 * 1024,
    env: { ...process.env, GOTOOLCHAIN: 'local', CGO_ENABLED: '0', GOWORK: 'off',
      GOFLAGS: '-mod=readonly', GOPROXY: 'off', GOSUMDB: 'off' },
  });
  assert.equal(result.error, undefined, result.error?.message);
  assert.equal(result.signal, null, 'go test must finish normally');
  assert.equal(result.status, 0, result.stderr || result.stdout);
  assert.match(result.stdout, /--- PASS:/u);
  t.diagnostic(JSON.stringify({ package: './internal/memory/store/maintenance/tests', status: 'pass' }));
});
