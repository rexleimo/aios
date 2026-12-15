import fs from 'node:fs';
import path from 'node:path';
import assert from 'node:assert/strict';
import { matrix, tasks } from './cases.mjs';

const sum = (rows, value) => rows.reduce((n, r) => n + Number(value(r)), 0);
const count = (rows, match) => rows.filter(match).length;
const blocked = row => row.calls.some(c => c.error || c.status === 'failed' ||
  (c.status && !['request-mapping-required', 'review', 'completed'].includes(c.status)));
const accepted = row => row.result === 0 && row.rex?.verdict === 'pass';
const delivered = row => row.grade?.passed && row.result === 0 && (row.arm === 'C' || accepted(row));

export function metrics(rows) {
  const managed = rows[0].arm !== 'C';
  const gaps = rows.filter(blocked);
  const usage = rows.every(row => row.usage);
  return {
    sessions: rows.length,
    functional: count(rows, r => r.grade?.passed),
    delivered: count(rows, delivered),
    falseDeliveries: count(rows, r => r.result === 0 && r.grade?.passed === false),
    unverified: count(rows, r => !r.grade),
    eligibleTests: count(rows, r => r.grade?.eligible),
    caught: sum(rows, r => r.grade?.caught.length ?? 0),
    possible: sum(rows, r => tasks[r.task].faults.length),
    rex: managed ? count(rows, accepted) : null,
    gapSessions: managed ? gaps.length : null,
    recovered: managed ? count(gaps, delivered) : null,
    gateBodyObserved: managed ? count(rows, r => r.bodyObserved) : null,
    ms: sum(rows, r => r.ms),
    input: usage ? sum(rows, r => r.usage.input_tokens) : null,
    cached: usage ? sum(rows, r => r.usage.cached_input_tokens) : null,
    output: usage ? sum(rows, r => r.usage.output_tokens) : null,
  };
}

// Fail on incomplete or mixed cohorts. Never silently pick the most favorable attempt.
export function summarize(rows) {
  assert.equal(rows.length, matrix.length);
  const sorted = rows.toSorted((a, b) => a.index - b.index);
  const same = values => assert.equal(new Set(values).size, 1);
  assert.equal(new Set(rows.map(row => row.thread)).size, rows.length);
  for (const [i, r] of sorted.entries()) {
    assert.equal(r.index, i);
    assert.equal(r.task, matrix[i].task);
    assert.equal(r.arm, matrix[i].arm);
    assert.ok(r.isolated && r.thread && !r.invalid && r.hostSkills === false && r.singleRequest);
    assert.ok(r.version && r.model && r.effort && Number.isFinite(r.ms));
    assert.equal(r.gateListed, r.arm !== 'C');
    if (r.result === 0) assert.ok(r.grade && r.terminal === 'turn.completed');
  }
  same(rows.map(r => JSON.stringify([r.version, r.model, r.effort])));
  const managed = rows.filter(r => r.arm !== 'C');
  same(managed.map(r => r.agents));
  same(managed.map(r => r.gates[0].before));
  for (const arm of ['A', 'B']) same(managed.filter(r => r.arm === arm).map(r => r.gates[0].after));
  for (const task of Object.keys(tasks)) same(rows.filter(r => r.task === task).map(r => r.digest));
  return Object.fromEntries(['A', 'B', 'C'].map(arm => [arm, metrics(sorted.filter(r => r.arm === arm))]));
}

if (import.meta.main) {
  const dir = process.argv[2];
  if (!dir) throw Error('Pass the directory of audited trial JSON files');
  const rows = fs.readdirSync(dir).filter(f => f.endsWith('.json'))
    .map(f => JSON.parse(fs.readFileSync(path.join(dir, f), 'utf8')));
  console.log(JSON.stringify(summarize(rows), null, 2));
}
