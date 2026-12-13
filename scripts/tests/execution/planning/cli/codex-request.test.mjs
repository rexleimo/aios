import assert from 'node:assert/strict';
import { execFileSync } from 'node:child_process';
import { createHash } from 'node:crypto';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import test from 'node:test';
import { client } from '../delivery-client.mjs';
import { readyDecision } from '../../rex/fixtures/requirements-decision.mjs';
import { codexExecRequest } from '../../../../lib/clients/rex-harness/codex-args.mjs';

const parts = ['实现 price，199 分减 15% 收 169 分。', '0% 保持原价。'];
const prompt = parts.join('');
test('only new Codex exec inputs identify a request, independently of user wording', () => {
  const read = () => prompt;
  assert.equal(codexExecRequest(['-C', '.', 'e', '--json', '-'], read), prompt);
  assert.equal(codexExecRequest(['exec', '--json'], read), prompt);
  assert.equal(codexExecRequest(['exec', '-o', 'output', '--color', 'never', '--', '--help me']), '--help me');
  for (const args of [['exec', 'resume', '--last'], ['exec', 'review'], ['exec', '--help'], ['exec', 'fork', 'id'], ['exec', 'help'], ['review']]) {
    assert.equal(codexExecRequest(args, read), undefined);
  }
});
const acceptance = ['rounding', 'identity'].map(testName => ({
  testName, criterion: testName, testFile: 'price.test.mjs',
}));
const request = { action: 'review', acceptance, requestParts: parts };
const tests = `import test from 'node:test';
import assert from 'node:assert/strict';
import { price } from './price.mjs';
test('rounding', () => assert.equal(price(199, 15), 169));
test('identity', () => assert.equal(price(199, 0), 199));
`;
const setup = async t => {
  const fixture = await client(t, true, true, ['exec', '--cd', '.', '--json', '-m', 'local', prompt]);
  t.after(fixture.guard.close);
  fixture.write('price.mjs', 'export const price = (n, p) => Math.floor(n * (100 - p) / 100);\n');
  return fixture;
};

test('ordinary Codex request binds exact original input through MCP, reconnect, receipt and exit', async t => {
  const { invoke, write, guard, cwd, reconnect } = await setup(t);
  const file = path.join(cwd, '.rex-harness', 'delivery-' + guard.runId + '.json');
  const raw = fs.readFileSync(file, 'utf8');
  assert.ok(!raw.includes(prompt));
  const before = await invoke({ action: 'review' });
  assert.equal(before.status, 'request-mapping-required');
  write('price.test.mjs', tests);
  for (const requestParts of [[parts[0]], [...parts].reverse(), [parts[0].replace('169', '170'), parts[1]], [prompt, '']]) {
    const rejected = await invoke({ ...request, requestParts });
    assert.equal(rejected.status, 'request-mapping-required');
    assert.equal(guard.finish(0).status, 'blocked');
  }
  const review = await invoke(request);
  const hash = createHash('sha256').update(prompt).digest('hex');
  assert.equal(review.snapshot.request.digest, hash);
  assert.equal(review.snapshot.request.parts.length, 2);
  assert.ok(!JSON.stringify(review).includes(parts[0]));
  const again = await reconnect();
  assert.equal((await again({ action: 'review' })).inputRef, review.inputRef);
  write('price.mjs', 'export const price = (n,p) => Math.floor(n * (100-p) / 100);\n');
  await assert.rejects(again({ action: 'review', acceptance: acceptance.slice(0, 1), requestParts: [prompt] }));
  const fresh = await again({ action: 'review' });
  assert.notEqual(fresh.inputRef, review.inputRef);
  assert.deepEqual(fresh.snapshot.request, review.snapshot.request);
  const submit = { action: 'submit', activationId: fresh.activationId, inputRef: fresh.inputRef,
    standards: 'module', spec: 'two cases', verification: 'node --test', verdict: 'pass' };
  const gap = await again(submit);
  assert.equal(gap.status, 'missing-test-receipt');
  assert.equal(gap.nextCall.action, 'submit');
  const [exe, ...args] = gap.verification.argv;
  execFileSync(exe, args, { cwd });
  const done = await again(submit);
  assert.equal(done.status, 'completed');
  assert.equal(guard.finish(0).workflowId, done.workflowId);
  assert.deepEqual(await again({ action: 'stop' }), {});
});

test('Stop returns the missing test and a bounded recovery, never a passing receipt', async t => {
  const { invoke, guard, write } = await setup(t);
  const gap = await invoke(request);
  assert.equal(gap.status, 'missing-test-files');
  assert.deepEqual(gap.missingTestFiles, ['price.test.mjs']);
  const stop = await invoke({ action: 'stop' });
  assert.equal(stop.decision, 'block');
  assert.ok(stop.reason.includes('price.test.mjs'));
  assert.ok(!stop.reason.includes(prompt));
  assert.equal((await invoke({ action: 'stop', stopHookActive: true })).continue, false);
  assert.equal(guard.finish(0).status, 'blocked');
  write('price.test.mjs', tests);
  const review = await invoke(request);
  const result = await invoke({ action: 'submit', activationId: review.activationId, inputRef: review.inputRef, verdict: 'pass' });
  assert.equal(result.status, 'missing-assessment');
  assert.deepEqual(result.missing, ['standards', 'spec', 'verification']);
  assert.equal(guard.finish(0).status, 'blocked');
});

test('a zero-exit source file with no named tests returns a repairable mapping, never a pass', async t => {
  const { invoke, guard, write, cwd, reconnect } = await setup(t);
  const wrong = acceptance.map(item => ({ ...item, testFile: 'price.mjs' }));
  const attempt = await invoke({ ...request, acceptance: wrong });
  function submit(call, review) {
    const [exe, ...args] = review.verification.argv;
    execFileSync(exe, args, { cwd });
    return call({ action: 'submit', activationId: review.activationId, inputRef: review.inputRef, verdict: 'pass',
      standards: 'module', spec: 'rounding and identity', verification: 'node --test' });
  }
  const gap = await submit(invoke, attempt);
  assert.equal(gap.status, 'missing-test-cases');
  assert.equal(gap.passed, 0);
  assert.equal(gap.nextCall.action, 'review');
  assert.equal(guard.finish(0).status, 'blocked');
  const again = await reconnect();
  write('price.test.mjs', tests);
  const fixed = await again({ action: 'review', acceptance });
  assert.notEqual(fixed.activationId, attempt.activationId);
  assert.deepEqual(fixed.snapshot.request, attempt.snapshot.request);
  assert.equal((await submit(again, fixed)).status, 'completed');
  assert.equal(guard.finish(0).status, 'completed');
});

test('returning an ordinary review does not release the original criteria after reconnect', async t => {
  const { invoke, guard, write, reconnect } = await setup(t);
  write('price.test.mjs', tests);
  const review = await invoke(request);
  await invoke({ action: 'submit', activationId: review.activationId, inputRef: review.inputRef,
    verdict: 'changes-requested', standards: 'module', spec: 'check more', verification: 'more tests' });
  const retry = await reconnect();
  await assert.rejects(retry({ action: 'review', acceptance: acceptance.slice(0, 1), requestParts: [prompt] }));
  const updated = await retry({ action: 'review' });
  assert.deepEqual(updated.snapshot.request, review.snapshot.request);
  assert.equal(guard.finish(0).status, 'blocked');
});

test('a requirement decision started mid-run cannot discard the original request', async t => {
  const { startStandaloneWorkflow } = await import('../../../../../rex-harness/src/index.mjs');
  const { invoke, guard, write, cwd } = await client(t, true, true, ['exec', prompt]);
  t.after(guard.close);
  const decision = readyDecision(acceptance.map(item => item.criterion));
  const { workflow } = startStandaloneWorkflow({ rootDir: cwd, workItemKey: 'price', request: { requirementsDecision: decision } });
  write('price.mjs', 'export const price = (n, p) => Math.floor(n * (100 - p) / 100);\n');
  write('price.test.mjs', tests);
  const run = ({ verification: { argv } }) => JSON.parse(execFileSync(argv[0], argv.slice(1), { cwd, encoding: 'utf8' })).ref;
  const gap = await invoke({ action: 'review', acceptance });
  const bind = await invoke({ action: 'review', acceptance, receiptRef: run(gap) });
  assert.equal(bind.status, 'request-mapping-required');
  assert.equal(guard.finish(0).status, 'blocked');
  const review = await invoke(request);
  const done = await invoke({ action: 'submit', activationId: review.activationId, inputRef: review.inputRef,
    verdict: 'pass', standards: 'module', spec: 'both prices', verification: 'node --test', receiptRef: run(review) });
  assert.equal(done.workflowId, workflow.workflowActivationId);
  assert.equal(guard.finish(0).status, 'completed');
});

test('host detects a substituted request even when the MCP process reads the altered run file', async t => {
  const { cwd, guard, write, reconnect } = await setup(t);
  const file = path.join(cwd, '.rex-harness', 'delivery-' + guard.runId + '.json');
  const run = JSON.parse(fs.readFileSync(file, 'utf8'));
  delete run.request;
  fs.writeFileSync(file, JSON.stringify(run));
  write('price.test.mjs', tests);
  const invoke = await reconnect();
  const review = await invoke({ action: 'review', acceptance });
  const [exe, ...args] = review.verification.argv;
  execFileSync(exe, args, { cwd });
  await invoke({ action: 'submit', activationId: review.activationId, inputRef: review.inputRef, verdict: 'pass',
    standards: 'module', spec: 'partial', verification: 'real tests' });
  assert.equal(guard.finish(0).status, 'blocked');
});

test('MCP binds one request part per criterion, reuses a case and retries undelivered paths', async t => {
  const { invoke, write, guard, cwd, reconnect } = await setup(t);
  const shared = { ...acceptance[0], criterion: acceptance[1].criterion };
  const mapping = [...acceptance, shared];
  const program = tests.replace('assert.equal(price(199, 15), 169)',
    '{ assert.equal(price(199, 15), 169); assert.equal(price(199, 0), 199); }');
  const hidden = '.rex-harness/price.test.mjs';
  write(hidden, program.replace('./price.mjs', '../price.mjs'));
  const gap = await invoke({ ...request, acceptance: mapping.map(item => ({ ...item, testFile: hidden })) });
  assert.equal(gap.status, 'test-files-outside-delivery');
  assert.deepEqual(gap.testFiles, [hidden]);
  const stop = await invoke({ action: 'stop' });
  assert.equal(stop.decision, 'block');
  assert.deepEqual(JSON.parse(stop.reason).missing, [hidden]);
  assert.equal(guard.finish(0).status, 'blocked');
  write('price.test.mjs', program);
  const review = await invoke({ ...request, acceptance: mapping });
  assert.equal(review.snapshot.request.parts.length, parts.length);
  assert.deepEqual(review.snapshot.tests.acceptance, mapping);
  const again = await reconnect();
  const resumed = await again({ action: 'review' });
  assert.equal(resumed.inputRef, review.inputRef);
  const [exe, ...args] = resumed.verification.argv;
  assert.equal(args.filter(arg => arg === 'price.test.mjs').length, 1);
  execFileSync(exe, args, { cwd });
  const done = await again({ action: 'submit', activationId: resumed.activationId, inputRef: resumed.inputRef,
    standards: 'module', spec: 'two conditions', verification: 'node --test', verdict: 'pass' });
  assert.equal(guard.finish(0).workflowId, done.workflowId);
  assert.equal(done.status, 'completed');
});

test('host examples block a green self-test across MCP reconnect and permit a fresh repaired review', async t => {
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'aios-examples-'));
  t.after(() => fs.rmSync(dir, { recursive: true, force: true }));
  const file = path.join(dir, 'examples.json');
  const examples = [{ file: 'price.mjs', export: 'price', args: [1000, 34.9], expected: 651 }];
  fs.writeFileSync(file, JSON.stringify({ requestDigest: createHash('sha256').update(prompt).digest('hex'), examples }));
  const saved = process.env.AIOS_CODEX_EXAMPLES_FILE;
  process.env.AIOS_CODEX_EXAMPLES_FILE = file;
  const restore = () => {
    if (saved === undefined) delete process.env.AIOS_CODEX_EXAMPLES_FILE;
    else process.env.AIOS_CODEX_EXAMPLES_FILE = saved;
  };
  const { invoke, guard, write, cwd, reconnect } = await setup(t).finally(restore);
  fs.writeFileSync(file, '{}');
  write('price.test.mjs', tests);
  const review = await invoke(request);
  assert.ok(!JSON.stringify(review).includes('34.9'));
  const submit = (call, result) => {
    const [exe, ...args] = result.verification.argv;
    const output = JSON.parse(execFileSync(exe, args, { cwd }));
    assert.equal(output.receipt.exitCode, 0);
    return call({ action: 'submit', activationId: result.activationId, inputRef: result.inputRef,
      receiptRef: output.ref, standards: 'module', spec: 'prices', verification: 'tested', verdict: 'pass' });
  };
  const gap = await submit(invoke, review);
  assert.equal(gap.status, 'independent-check-failed');
  assert.equal(gap.independent.failure.actual, 650);
  assert.equal((await invoke({ action: 'stop' })).decision, 'block');
  assert.equal(guard.finish(0).status, 'blocked');
  const again = await reconnect();
  write('price.mjs', 'export const price = (n,p) => Math.floor(n*(1000-p*10)/1000);\n');
  const done = await submit(again, await again({ action: 'review' }));
  assert.equal(done.status, 'completed');
  assert.equal(done.independent.passed, 1);
  assert.equal(guard.finish(0).status, 'completed');
});

test('ordinary MCP review checks an existing discount constraint without supplied examples', t => checkDiscount(t, false));
test('MCP allows a new feature alongside an unchanged preexisting discount error', t => checkDiscount(t, true));

async function checkDiscount(t, preexisting) {
  const { cwd, write, reconnect } = await client(t);
  const git = (...args) => execFileSync('git', args, { cwd, windowsHide: true });
  const precise = 'export const price = (n,p) => Math.floor(n*(1000-p*10)/1000);\n';
  write('price.mjs', precise);
  write('decimal.test.mjs', "import test from 'node:test'; import assert from 'node:assert/strict'; import { price } from './price.mjs';\n"
    + "test('fractional discount', () => assert.equal(price(1000, 34.9), 651));\n");
  git('add', 'price.mjs', 'decimal.test.mjs');
  git('-c', 'user.name=Fixture', '-c', 'user.email=test@example.invalid', 'commit', '-qm', 'existing pricing contract');
  const rounded = 'export const price = (n,p) => Math.floor(n * (100 - p) / 100);\n';
  if (preexisting) write('price.mjs', rounded);
  const invoke = await reconnect();
  write('price.test.mjs', tests + "import { currency } from './price.mjs';\ntest('currency', () => assert.equal(currency, 'USD'));\n");
  write('price.mjs', rounded + 'export const currency = "USD";\n');
  const review = await invoke({ action: 'review', acceptance: [
    ...acceptance, { criterion: 'currency', testFile: 'price.test.mjs', testName: 'currency' },
  ] });
  const [exe, ...argv] = review.verification.argv;
  const proof = JSON.parse(execFileSync(exe, argv, { cwd }));
  assert.equal(proof.receipt.exitCode, 0);
  const gap = await invoke({ action: 'submit', activationId: review.activationId, inputRef: review.inputRef,
    receiptRef: proof.ref, standards: 'API', spec: 'pricing', verification: 'node:test', verdict: 'pass' });
  if (preexisting) {
    assert.equal(gap.status, 'completed');
    assert.equal(gap.independent.status, 'preexisting');
    assert.equal(gap.independent.existing.name, 'fractional discount');
    assert.equal(gap.independent.regressions, 0);
    assert.deepEqual(await invoke({ action: 'stop' }), {});
    return;
  }
  assert.equal(gap.status, 'independent-check-failed');
  assert.equal(gap.independent.source, 'git');
  assert.equal(gap.independent.failure.name, 'fractional discount');
  assert.equal((await invoke({ action: 'stop' })).decision, 'block');
}
