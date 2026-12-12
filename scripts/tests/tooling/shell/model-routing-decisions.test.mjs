import test from 'node:test';
import assert from 'node:assert/strict';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { applyEdits, toEditable } from '../../../../apps/shell/ui/src/lib/config/model-routing.mjs';

import {
  decisionLogPath,
  createDecisionReader,
  defaultStateDir,
  parseLimit,
  readDecisions,
  sanitizeEntry,
  summarizeDecisions,
  summarizeUsage,
  filterDecisions,
} from '../../../../apps/shell/ui/src/lib/config/routing-decisions.mjs';

const tempRoot = () => fs.mkdtempSync(path.join(os.tmpdir(), 'aios-routing-decisions-'));

test('model prices survive the editable round trip, support zero and clear explicitly', () => {
  const price = { input: 2, output: 10, cached: 0, cacheWrite: 3 };
  const doc = { models: { m: { source: 'custom', provider: 'p', protocols: ['openai-chat'], pricingUsdPerMillion: price } } };
  const edit = toEditable(doc);
  assert.deepEqual(edit.customModels[0].pricingUsdPerMillion, price);
  assert.deepEqual(applyEdits(doc, edit).models.m.pricingUsdPerMillion, price);
  edit.customModels[0].pricingUsdPerMillion = null;
  assert.equal(applyEdits(doc, edit).models.m.pricingUsdPerMillion, undefined);
  for (const bad of [{ input: 1 }, { ...price, input: -1 }, { ...price, cached: 'free' }, { ...price, extra: 1 }]) {
    edit.customModels[0].pricingUsdPerMillion = bad;
    assert.throws(() => applyEdits(doc, edit), /pricingUsdPerMillion/);
  }
});

test('aggregate measured costs separately from automatic route comparisons including losses', () => {
  const u = summarizeUsage([
    { status:200, intent:'code', costUsd:1, baselineCostUsd:4 },
    { status:200, intent:'code', costUsd:3, baselineCostUsd:2 },
    { status:200, costUsd:2, baselineCostUsd:100 },
    { status:200, costUsd:0 },
    { status:500, costUsd:10 },
    { status:200 },
  ]);
  assert.equal(u.costUsd,6);
  assert.equal(u.priced,4);
  assert.equal(u.compared,2);
  assert.equal(u.savingsUsd,2);
  assert.equal(u.savingsRate,2/6);
  assert.equal(summarizeUsage([{}]).costUsd,null);
  assert.equal(summarizeUsage([{status:200,costUsd:0}]).savingsUsd,null);
});

test('polling the same log observes append, replacement, truncation and removal', t => {
  const dir = tempRoot();
  t.after(() => fs.rmSync(dir, { recursive: true, force: true }));
  const file = decisionLogPath(dir);
  const read = createDecisionReader();
  fs.writeFileSync(file, '{"status":200}\n');
  const before = read(file);
  assert.equal(read(file), before);
  fs.appendFileSync(file, '{"status":201}\n');
  assert.equal(read(file).entries.length, 2);
  fs.renameSync(file, file + '.old');
  fs.writeFileSync(file, '{"status":400}\n{"status":401}\n');
  assert.equal(read(file).entries[0].status, 400);
  fs.truncateSync(file);
  assert.deepEqual(read(file), { exists: true, entries: [] });
  fs.unlinkSync(file);
  assert.deepEqual(read(file), { exists: false, entries: [] });
});

test('usage weights cache by eligible prompt tokens and distinguishes missing from zero', () => {
  const summary = summarizeUsage([
    { status: 200, failoverCount: 2, firstTokenMs: 0, latencyMs: 1000,
      usage: { prompt_tokens: 90, cached_tokens: 80, input_tokens: 10, output_tokens: 30 } },
    { status: 200, firstTokenMs: 500, latencyMs: 2500,
      usage: { prompt_tokens: 10, cached_tokens: 0, output_tokens: 30 } },
    { status: 200, usage: { input_tokens: 100, output_tokens: 0 } },
    { status: 502, failoverCount: 1, firstTokenMs: 200 },
    { status: 200, usage: { input_tokens: -1, output_tokens: null } },
  ]);
  assert.equal(summary.tokens, 260);
  assert.equal(summary.measured, 3);
  assert.equal(summary.cacheHitRate, 0.8);
  assert.equal(summary.firstTokenMs, 250);
  assert.equal(summary.tokensPerSecond, 20);
  assert.equal(summary.recovered, 1);
  const missing = summarizeUsage([{ status: 200 }]);
  for (const k of ['tokens', 'cacheHitRate', 'firstTokenMs', 'tokensPerSecond']) assert.equal(missing[k], null);
});

test('usage time and provider selection precede the recent row limit', () => {
  const now = new Date(2026, 11, 12, 10);
  const entries = [0, 1, 6, 7, 29, 30].map(days => ({
    at: new Date(2026, 11, 12 - days, 0).toISOString(), providerId: days ? 'b' : 'a',
  })).concat([{}]);
  assert.equal(filterDecisions(entries, 'today', '', now).length, 1);
  assert.equal(filterDecisions(entries, '7d', 'b', now).length, 2);
  assert.equal(filterDecisions(entries, '30d', '', now).length, 5);
  assert.equal(filterDecisions(entries, 'all', '', now).length, 7);
});

test('defaultStateDir mirrors the gateway CLI default and honors the env override', () => {
  assert.equal(defaultStateDir({}), path.join(os.homedir(), '.aios', 'gateway'));
  assert.equal(defaultStateDir({ AIOS_GATEWAY_STATE_DIR: '/tmp/custom-gw' }), '/tmp/custom-gw');
  assert.equal(decisionLogPath('/tmp/gw'), path.join('/tmp/gw', 'decisions.jsonl'));
});

test('readDecisions: absent file is an empty state, not an error', () => {
  const dir = tempRoot();
  assert.deepEqual(readDecisions(path.join(dir, 'decisions.jsonl')), { exists: false, entries: [] });
});

test('readDecisions roundtrips JSONL and skips malformed lines', () => {
  const dir = tempRoot();
  const file = path.join(dir, 'decisions.jsonl');
  fs.writeFileSync(file, '{"modelId":"a","clientId":"claude"}\nnot-json\n{"modelId":"b","clientId":"codex"}\n');
  const { exists, entries } = readDecisions(file);
  assert.equal(exists, true);
  assert.deepEqual(entries.map((e) => e.modelId), ['a', 'b']);
});

test('readDecisions gives distinct stable row identities before newest-first slicing', (t) => {
  const dir = tempRoot();
  t.after(() => fs.rmSync(dir, { recursive: true, force: true }));
  const file = path.join(dir, 'decisions.jsonl');
  const line = JSON.stringify({ at: '2026-11-15T08:00:00Z', modelId: 'a', status: 200 });
  fs.writeFileSync(file, `${line}\n${line}\n`);
  const before = readDecisions(file).entries;
  assert.notEqual(before[0].recordKey, before[1].recordKey, 'identical lines must have distinct keys');
  fs.appendFileSync(file, `${JSON.stringify({ at: '2026-11-15T08:00:01Z', modelId: 'b' })}\n`);
  const after = readDecisions(file).entries.slice(-3).reverse();
  assert.equal(after[1].recordKey, before[1].recordKey);
  assert.equal(after[2].recordKey, before[0].recordKey);
});

test('sanitizeEntry strips sensitive keys defensively on the read side', () => {
  const entry = sanitizeEntry({ modelId: 'a', apiKey: 'sk-x', authorization: 'Bearer x', headers: { 'x-api-key': 'k' }, body: 'secret', requestBody: {}, secret: 's', token: 't', status: 200 });
  assert.deepEqual(entry, { modelId: 'a', status: 200 });
});

test('summarizeDecisions counts requests/errors/autoRouted and groups by model/client', () => {
  const entries = [
    { modelId: 'opus', clientId: 'claude', status: 200, intent: 'review' },
    { modelId: 'flash', clientId: 'claude', status: 200 },
    { modelId: 'opus', clientId: 'codex', status: 503, error: 'upstream-error' },
    { modelId: 'flash', clientId: 'claude', status: 0, error: 'request-timeout', intent: 'quick' },
  ];
  const summary = summarizeDecisions(entries);
  assert.equal(summary.requests, 4);
  assert.equal(summary.errors, 2, 'status>=400 or error field counts as error');
  assert.equal(summary.autoRouted, 2);
  assert.deepEqual(summary.byModel, { opus: 2, flash: 2 });
  assert.deepEqual(summary.byClient, { claude: 3, codex: 1 });
});

test('summarizeDecisions builds client→model edges for the routing graph', () => {
  const entries = [
    { modelId: 'opus', clientId: 'claude', status: 200, intent: 'review' },
    { modelId: 'opus', clientId: 'claude', status: 503, error: 'upstream-error' },
    { modelId: 'flash', clientId: 'claude', status: 200 },
    { modelId: 'opus', clientId: '', status: 200 },
  ];
  const { edges } = summarizeDecisions(entries);
  const claudeOpus = edges.find((e) => e.clientId === 'claude' && e.modelId === 'opus');
  assert.deepEqual(claudeOpus, { clientId: 'claude', modelId: 'opus', count: 2, errors: 1, autoRouted: 1 });
  assert.equal(edges.find((e) => e.clientId === 'claude' && e.modelId === 'flash').count, 1);
  assert.equal(edges.find((e) => e.clientId === '' && e.modelId === 'opus').clientId, '', 'missing client stays empty, never fabricated');
});

test('summarizeDecisions on empty input returns zeroed counters', () => {
  const summary = summarizeDecisions([]);
  assert.deepEqual(summary, { requests: 0, errors: 0, autoRouted: 0, fallbacks: 0, byModel: {}, byClient: {}, edges: [] });
});

test('parseLimit clamps to 1..100 and defaults to 20', () => {
  assert.equal(parseLimit(null), 20);
  assert.equal(parseLimit('abc'), 20);
  assert.equal(parseLimit('0'), 20);
  assert.equal(parseLimit('-5'), 20);
  assert.equal(parseLimit('50'), 50);
  assert.equal(parseLimit('999'), 100);
});
