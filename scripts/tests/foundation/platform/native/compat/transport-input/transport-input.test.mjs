import assert from 'node:assert/strict';
import test from 'node:test';
import { root } from '../../mcp-client.mjs';
import { runSourceTests } from './fixtures/source-harness.mjs';

test('standalone transport input preserves ownership using exact ROOT sources', { timeout: 300_000 }, async t => {
  const report = await runSourceTests(root);
  assert.equal(report.status, 'PASS');
  assert.equal(report.cleanup.status, 'PASS');
  t.diagnostic(JSON.stringify({ source: report.source.owned, manifestSha256: report.source.manifestSha256, counts: report.counts, go: report.records[0].stdout.trim(), resultRef: report.resultRef, cleanup: report.cleanup }));
});
