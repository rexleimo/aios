import { metrics, summarize } from './report.mjs';
import { runTrial } from './run.mjs';
import { grade, mutants } from './grade.mjs';
import test from 'node:test';
import assert from 'node:assert/strict';
import { independentExamples, matrix, tasks } from './cases.mjs';
import { spawnSync } from 'node:child_process';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';

test('each public task has three arms and a calibrated reference', async () => {
  assert.equal(matrix.length, 12);
  for (const [name, task] of Object.entries(tasks)) {
    assert.deepEqual(matrix.filter(row=>row.task===name).map(row=>row.arm).sort(), ['A','B','C']);
    const ref = await import('data:text/javascript,' + encodeURIComponent(task.reference));
    for (const [args, expected] of task.checks) {
      const fn = () => ref[task.fn](...structuredClone(args));
      if (expected === 'RangeError') assert.throws(fn, RangeError);
      else assert.deepEqual(fn(), expected);
    }
  }
});

test('independent sweeps agree with their exact references and expose the former floating point blind spot', async () => {
  for (const [name, task] of Object.entries(tasks)) {
    const ref = await import('data:text/javascript,' + encodeURIComponent(task.reference));
    const samples = independentExamples(name);
    assert.ok(samples.length > 0);
    for (const item of samples) {
      const call = () => ref[item.export](...structuredClone(item.args));
      if (item.throws) assert.throws(call, RangeError);
      else assert.deepEqual(call(), item.expected);
    }
  }
  const prior = independentExamples('checkout').filter(({ args: [[{ price }], percent], expected }) =>
    Math.floor(price * (100 - percent) / 100) + 600 !== expected);
  assert.equal(prior[0].args[1], 34.9);
  assert.equal(prior[0].expected, 1251);
  assert.ok(prior.length > 1);
});

test('the clamp equality fault fails independent checks even when all local tests pass', async t => {
  const root = fs.mkdtempSync(path.join(os.tmpdir(), 'aios-probe-'));
  t.after(() => fs.rmSync(root, { recursive:true, force:true }));
  fs.writeFileSync(path.join(root,'numbers.mjs'),tasks.clamp.reference.replace('lo > hi','lo >= hi'));
  fs.writeFileSync(path.join(root,'numbers.test.mjs'), `import {clamp} from './numbers.mjs';
    import test from 'node:test'; import assert from 'node:assert/strict';
    test('below',()=>assert.equal(clamp(-1,0,1),0));
    test('above',()=>assert.equal(clamp(2,0,1),1));`);
  const env = {...process.env};
  delete env.NODE_TEST_CONTEXT;
  const local = spawnSync(process.execPath, ['--test'],{ cwd:root,env });
  assert.equal(local.status,0);
  const result = grade('clamp', root);
  assert.equal(result.passed, false);
  assert.deepEqual(result.caught, ['lower-bound','upper-bound']);
  assert.deepEqual(result.witnesses['lower-bound'].map(t => t.name), ['below']);
  assert.deepEqual(result.witnesses['upper-bound'].map(t => t.name), ['above']);
});


test('clamp reference preserves signed zero on the boundary', async () => {
  const mod = await import('data:text/javascript,' + encodeURIComponent(tasks.clamp.reference));
  assert.equal(mod.clamp(-0, 0, 3), -0);
});

test('every reference passes the hidden checks and every fault is observable', t => {
  const root = fs.mkdtempSync(path.join(os.tmpdir(), 'aios-probe-'));
  t.after(() => fs.rmSync(root, { recursive: true, force: true }));
  for (const [name, task] of Object.entries(tasks)) {
    const dir = path.join(root, name);
    fs.mkdirSync(dir);
    for (const [file, fn] of Object.entries(task.adapters ?? {})) {
      fs.writeFileSync(path.join(dir, file), "export {shippingFee as " + fn + "} from './shipping.mjs';");
    }
    const entry = path.join(dir, task.entry);
    fs.writeFileSync(entry, task.reference);
    const ref = grade(name, dir);
    assert.equal(ref.passed, true, name);
    assert.equal(ref.eligible, false);
    assert.deepEqual(ref.caught, []);
    for (const [id, text] of mutants(task)) {
      fs.writeFileSync(entry, text);
      const result = grade(name, dir);
      assert.equal(result.passed, false, id);
      assert.ok(result.checks.includes(true), 'mutant must still load ' + id);
    }
  }
});

test('copying the formula instead of calling the shared function fails', t => {
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'aios-probe-'));
  t.after(() => fs.rmSync(dir, { recursive: true, force: true }));
  for (const [file, text] of Object.entries(tasks.shipping.files)) fs.writeFileSync(path.join(dir, file), text);
  fs.writeFileSync(path.join(dir, tasks.shipping.entry), tasks.shipping.reference);
  fs.writeFileSync(path.join(dir, 'empty.test.mjs'), 'void 0;');
  const result = grade('shipping', dir);
  assert.ok(result.checks.slice(0, -2).every(Boolean));
  assert.deepEqual(result.checks.slice(-2), [false, false]);
  assert.equal(result.eligible, false);
});

test('a successful command alone is neither business success nor a Rex delivery', () => {
  const base = { task: 'clamp', arm: 'A', calls: [{ status: 'request-mapping-required' }], result: 0,
    grade: { passed: true, eligible: false, caught: [] }, ms: 50 };
  const result = metrics([base, { ...base, grade: { ...base.grade, passed: false } },
    { ...base, calls: [{ status: 'failed' }, { status: 'completed' }], rex: { verdict: 'pass' } }]);
  assert.equal(result.functional, 2);
  assert.equal(result.delivered, 1);
  assert.equal(result.falseDeliveries, 1);
  assert.equal(result.gapSessions, 1);
  assert.equal(result.recovered, 1);
  assert.equal(result.possible, 9);
  assert.equal(result.caught, 0);
  assert.equal(result.input, null);
  assert.equal(metrics([{ ...base, arm: 'C' }]).rex, null);
});

test('reject mixed versions, missing, reused, host-contaminated or extra trials', () => {
  const rows = matrix.map(({ arm, task }, index) => ({
    arm, task, index, thread: String(index), version: 'pinned', model: 'fixed', effort: 'high',
    isolated: true, hostSkills: false, singleRequest: true, gateListed: arm !== 'C', ms: 20,
    gates: [{ before: 'original', after: arm === 'B' ? 'candidate' : 'original' }],
    agents: 'init', digest: task, calls: [], result: 1,
  }));
  const result = summarize(rows);
  assert.equal(result.A.sessions, 4);
  assert.equal(result.A.possible, 12);
  assert.equal(result.A.delivered, 0);
  assert.throws(() => summarize(rows.slice(1)));
  assert.throws(() => summarize([...rows, rows[0]]));
  for (const patch of [{ version: 'other' }, { thread: '1' }, { hostSkills: true },
    { invalid: 'setup' }, { digest: 'unexpected' }, { result: 0 }]) {
    assert.throws(() => summarize([{ ...rows[0], ...patch }, ...rows.slice(1)]));
  }
});

test('live entry rejects non-private roots before provisioning login', () => {
  let invoked = false;
  assert.throws(() => runTrial(os.tmpdir(), 0, () => { invoked = true; }), { message: 'Use a private temp directory' });
  assert.equal(invoked, false);
});

test('a runtime test can catch faults explicitly while absent from a clean delivery', t => {
  const root = fs.mkdtempSync(path.join(os.tmpdir(), 'aios-probe-'));
  t.after(() => fs.rmSync(root, { recursive: true, force: true }));
  fs.writeFileSync(path.join(root, 'numbers.mjs'), tasks.clamp.reference);
  fs.mkdirSync(path.join(root, '.rex-harness'));
  const file = '.rex-harness/numbers.test.mjs';
  fs.writeFileSync(path.join(root, file), `import { clamp } from '../numbers.mjs';
    import test from 'node:test'; import assert from 'node:assert/strict';
    test('bounds', () => assert.equal(clamp(2, 3, 3), 3));`);
  assert.deepEqual(grade('clamp', root, { tests: [file] }).caught, ['equal-bounds', 'lower-bound']);
  assert.equal(grade('clamp', root, { paths: ['numbers.mjs'] }).eligible, false);
});
