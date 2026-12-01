import assert from 'node:assert/strict';
import fs from 'node:fs';
import path from 'node:path';
import test from 'node:test';
import { runOwned, isolatedEnv } from '../support/process.mjs';
import { sha } from '../support/bindings.mjs';

test('PUB-dry-run-json: actual native gateway public option rejection precedes all side effects', async () => {
  assert(process.env.AIOS_GATEWAY_TEST_CONTEXT, 'INFRA: use the fixed ROOT build checker, not an arbitrary binary');
  const context = JSON.parse(fs.readFileSync(process.env.AIOS_GATEWAY_TEST_CONTEXT));
  assert.equal(sha(fs.readFileSync(context.binary)), context.binarySha256, 'INFRA: binary changed after build');
  const workspace = path.join(context.sandbox, 'workspace');
  const home = path.join(context.sandbox, 'home');
  fs.mkdirSync(workspace, { recursive: true });
  fs.mkdirSync(home, { recursive: true });
  const observed = await runOwned(context.binary, ['cli', 'model-router', 'gateway', '--dry-run', '--json'], {
    cwd: workspace, env: { ...isolatedEnv(home), AIOS_PROJECT_ROOT: workspace, AIOS_WORKSPACE_ROOT: workspace, AIOS_GATEWAY_STATE_DIR: path.join(workspace, 'state'), TEMP: context.sandbox, TMP: context.sandbox, TMPDIR: context.sandbox }, timeoutMs: 10000, traceFile: context.trace
  });
  assert.equal(observed.spawnError, null, 'INFRA: native process start failed');
  assert.equal(observed.timedOut, false, 'INFRA: public dry-run did not terminate');
  assert.equal(observed.joined, true);
  assert.equal(observed.exitCode, 1);
  assert.equal(observed.signal, null);
  assert.equal(observed.stderr, '');
  assert.deepEqual(JSON.parse(observed.stdout), {
    exitCode: 1, ok: false, dryRun: true, error: 'unsupported_dry_run',
    message: '--dry-run is supported only for connect; no action was taken.'
  });
  assert.deepEqual(fs.readdirSync(workspace), [], 'Dry-run must not create registry/state/config artifacts');
});
