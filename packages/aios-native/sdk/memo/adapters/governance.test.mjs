import assert from 'node:assert/strict';
import fs from 'node:fs';
import path from 'node:path';
import { pathToFileURL } from 'node:url';
import { NativeMemoClient } from '../client.mjs';
import { createMemoProjections } from './projections.mjs';
import { encodeValue } from '../values.mjs';

const binary = process.argv[2], frozen = process.env.AIOS_MEMO_ORACLE_ROOT;
assert.ok(binary && frozen);
const sandbox = fs.mkdtempSync(path.join(process.env.TEMP, 'memo-governance-'));
const client = new NativeMemoClient({ executable: binary, cwd: sandbox });
const projections = createMemoProjections(client, { sourceRoot: frozen });
const load = file => import(pathToFileURL(path.join(frozen, 'scripts/lib/memory/memo', file)));
let assertions = 0;
const failures = [];
async function result(fn, args) {
  try { return { ok: true, value: encodeValue(await fn(...args)) }; }
  catch (error) { return { ok: false, name: error.name, message: error.message, own: encodeValue(Object.fromEntries(Object.keys(error).map(key => [key, error[key]]))) }; }
}
async function check(file, name, args) {
  const original = await load(file);
  const expected = await result(original[name], args);
  const actual = await result(projections.namespace(file)[name], args);
  try { assert.deepEqual(actual, expected); assertions++; }
  catch { failures.push({ file, name, args: encodeValue(args), expected, actual }); }
}
try {
  const p = 'storage/govern/provenance.mjs';
  for (const raw of [undefined, null, [], {}, 'manual', { principalId: ' p ', producerType: 'AGENT', agentId: ' A ', role: 'bad', sourceHash: `sha256:${'A'.repeat(64)}`, capabilities: [' memo:publish-shared ', 'memo:publish-shared', 0] }]) {
    await check(p, 'normalizeRuntimeIdentity', [raw]);
    await check(p, 'normalizeStoredMemoProvenance', [raw]);
    await check(p, 'buildMemoAuthority', [{ runtimeIdentity: raw, scope: 'Project-Shared', agent: ' Agent ' }]);
  }
  for (const status of [undefined, '', ' observed ', 0, false, 'bogus']) for (const provenance of [undefined, { trust: 'legacy_unknown' }, { trust: 'runtime_attested', producerType: 'agent' }]) await check(p, 'normalizeClaimStatus', [status, provenance]);
  const pin = 'storage/govern/pinned.mjs';
  for (const value of [undefined, null, '', ' 你好😀\n \t', 0, 12n, { z: 1 }]) {
    await check(pin, 'normalizePinnedContent', [value]);
    await check(pin, 'pinnedContentHash', [value]);
  }
  for (const value of [undefined, null, NaN, Infinity, -Infinity, -1, 0, '514.9', 12000n, 'bad']) await check(pin, 'clampPinnedMaxChars', [value]);
  const entries = ['manual rule', '[checkpoint] oldest', '[checkpoint] identical', '[checkpoint] identical', '[checkpoint] newest'];
  for (const budget of [0, 16.9, 64, 5000, NaN, Infinity]) await check(pin, 'selectPinnedWindow', [entries, budget]);
  for (const maxChars of [undefined, null, 512, NaN, '600', 12000n]) for (const value of ['', '😀'.repeat(400), `manual\n\n${entries.join('\n\n')}`]) {
    await check(pin, 'renderPinnedBlock', [value, { maxChars }]);
    await check(pin, 'pinnedServeReceipt', [value, { maxChars }]);
  }
  const ext = 'storage/mind/extraction.mjs';
  for (const value of [undefined, null, 0, false, ' Fact ', [' A ', 'A', null], { z: 1 }]) for (const name of ['normalizeExtractionEntities', 'normalizeExtractionFact', 'normalizeExtractionEvidenceRef', 'normalizeExtractionConfidence']) await check(ext, name, [value]);
  for (const value of ['', 'yesterday', '2026-02-29', '2024-02-29T00:00:00Z', '0099-01-01', '😀'.repeat(35)]) await check(ext, 'normalizeExtractionDate', [value, { required: true }]);
  for (const options of [{ fact: ' Known fact ' }, { text: ' Fact ', entities: ['x', 'x'], date: '2024-02-29', evidence_ref: 'test:1', confidence: 'HIGH' }, {}, { text: 'fact', requireEvidence: true }]) await check(ext, 'normalizeExtractionEntry', [options]);
  const temporal = 'storage/govern/temporal.mjs';
  for (const value of [undefined, null, 12n, '2024-01-01', 'bad', [null, ' x ', 'x', 3, 0, false], [{ eventId: ' a ', reason: ' ' }, { eventId: 'a', reason: 'other' }]]) {
    await check(temporal, 'normalizeIsoTimestamp', [value]);
    await check(temporal, 'toSupersedes', [value]);
    await check(temporal, 'toSupersedeDenials', [value]);
  }
  const rows = [{ eventId: 'old', text: 'compiler fact', ts: '2024-01-01', nested: { z: 1, a: 2 } }, { eventId: 'new', text: 'compiler fact', ts: '2025-01-01', supersedes: ['old'] }];
  await check(temporal, 'partitionSupersedes', [{ ...rows[1], supersedes: ['old', 'missing'] }, rows]);
  await check(temporal, 'foldTemporalLinks', [rows]);
  await check(temporal, 'filterTemporal', [rows, { asOf: '2024-06-01' }]);
  await check(temporal, 'filterTemporal', [rows, { includeInvalid: true }]);
  await check(temporal, 'proposeSupersedes', [rows]);
  await check(temporal, 'findSupersedeCandidates', [rows, 'compiler fact', { limit: 2 }]);
  for (const source of [{}, { scope: 'private', agent: 'a' }, { scope: 'project_shared', promotionOf: 'draft', claimStatus: 'verified' }]) for (const target of [{}, { scope: 'private', agent: 'a' }, { space: 'other' }]) await check(temporal, 'canSupersedeEvent', [source, target]);
  for (const event of rows) await check(temporal, 'isEventLiveAt', [event, '2024-06-01']);
  const nodeRoot = path.join(sandbox, 'node'), goRoot = path.join(sandbox, 'go');
  fs.mkdirSync(nodeRoot); fs.mkdirSync(goRoot);
  const nodeEnv = { AIOS_PROJECT_STATE_DIR: path.join(nodeRoot, 'state') }, goEnv = { AIOS_PROJECT_STATE_DIR: path.join(goRoot, 'state') };
  const original = await load(pin), native = projections.namespace(pin);
  for (const storage of ['file', 'split']) {
    for (const [name, input] of [['writePinnedMemo', { content: ' first😀\n ', storage }], ['appendPinnedMemo', { content: ' second ', storage }], ['readPinnedMemo', { storage }], ['writePinnedMemo', { content: 'do not write', storage, expectedHash: 'stale' }]]) {
      const expected = await result(original[name], [nodeRoot, { ...input, env: nodeEnv }]);
      const actual = await result(native[name], [goRoot, { ...input, env: goEnv }]);
      try { assert.deepEqual(actual, expected); assertions++; } catch { failures.push({ name, expected, actual }); }
    }
    await original.writePinnedByStorage(nodeRoot, storage, [{ safeSpace: ' Shared Space ', content: 'raw \n' }], { env: nodeEnv });
    await native.writePinnedByStorage(goRoot, storage, [{ safeSpace: ' Shared Space ', content: 'raw \n' }], { env: goEnv });
    assert.deepEqual(await native.readPinnedByStorage(goRoot, storage, { env: goEnv }), await original.readPinnedByStorage(nodeRoot, storage, { env: nodeEnv })); assertions++;
  }
  function snapshot(root) { const out = {}; for (const file of fs.readdirSync(root, { recursive: true, withFileTypes: true })) if (file.isFile()) { const full = path.join(file.parentPath, file.name); out[path.relative(root, full)] = fs.readFileSync(full, 'utf8'); } return out; }
  assert.deepEqual(snapshot(goEnv.AIOS_PROJECT_STATE_DIR), snapshot(nodeEnv.AIOS_PROJECT_STATE_DIR)); assertions++;
} finally { await client.dispose(); fs.rmSync(sandbox, { recursive: true, force: true }); }
for (const failure of failures) process.stdout.write(JSON.stringify(failure) + '\n');
process.stdout.write(JSON.stringify({ assertions, failures: failures.length, status: failures.length ? 'FAIL' : 'PASS', source: 'authenticated-frozen-public-exports' }) + '\n');
if (failures.length) process.exitCode = 1;
