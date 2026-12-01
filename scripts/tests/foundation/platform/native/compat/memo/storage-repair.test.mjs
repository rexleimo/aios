import assert from 'node:assert/strict';
import fs from 'node:fs';
import path from 'node:path';
import { spawnSync } from 'node:child_process';
import test from 'node:test';
import { root } from '../../mcp-client.mjs';

test('Memo storage filesystem regressions execute all37 public cases', { timeout: 210000 }, t => {
  const go = process.env.AIOS_TRANSPORT_INPUT_GO || 'go';
  const inventory = JSON.parse(fs.readFileSync(path.join(root, 'packages/aios-native/cmd/aios-native/cli/knowledge/tests/storage-repair/cases.json')));
  assert.equal(inventory.length, 37);
  assert.equal(new Set(inventory.map(row => row.ID)).size, 37);
  const result = spawnSync(go, ['test', '-mod=readonly', '-json', '-count=1', '-timeout=150s', '-run', '^TestMemoRepairRegression$', './cmd/aios-native/cli/knowledge/tests/storage-repair'], {
    cwd: path.join(root, 'packages/aios-native'), encoding: 'utf8', windowsHide: true, timeout: 190000, maxBuffer: 32 * 1024 * 1024,
    env: { ...process.env, GOTOOLCHAIN: 'local', GOWORK: 'off', GOFLAGS: '-mod=readonly', CGO_ENABLED: '0', GOPROXY: 'off', GOSUMDB: 'off', MEMO_STORAGE_REPAIR_BINARY: '' },
  });
  assert.equal(result.error, undefined, result.error?.message);
  assert.equal(result.signal, null, 'actual public regressions must finish normally');
  assert.equal(result.status, 0, result.stderr || result.stdout);
  assert.equal(result.stderr, '', 'fixture build/cleanup must not emit infrastructure errors');
  const events = result.stdout.trim().split(/\r?\n/u).map(line => JSON.parse(line));
  const started = events.filter(row => row.Action === 'run' && row.Test).map(row => row.Test).sort();
  const terminal = events.filter(row => row.Test && ['pass', 'fail', 'skip'].includes(row.Action));
  const expected = ['TestMemoRepairRegression', ...inventory.map(row => 'TestMemoRepairRegression/' + row.ID)].sort();
  assert.deepEqual(started, expected);
  assert.equal(new Set(terminal.map(row => row.Test)).size, 38);
  assert.deepEqual(terminal.map(row => row.Test).sort(), expected);
  assert.ok(terminal.every(row => row.Action === 'pass'));
  assert.ok(!events.some(row => row.Action === 'output' && row.Output.includes('INFRA:')));
  t.diagnostic(JSON.stringify({ publicLeaves: 37, physicalGoResults: 38, sourceSubstitution: false, actualMainBuiltInOwnedTemp: true }));
});
