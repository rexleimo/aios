import assert from 'node:assert/strict';
import { execFileSync } from 'node:child_process';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { client, server } from '../delivery-client.mjs';
import { readyDecision } from '../../rex/fixtures/requirements-decision.mjs';
import { fileURLToPath } from 'node:url';
import test from 'node:test';

const reviewRequest = { action: 'review', acceptance: [{ criterion: 'exported value', testFile: 'feature.test.mjs', testName: 'feature' }] };
function featureTest(write, imports, check) {
  write('feature.test.mjs', "import test from 'node:test'; import assert from 'node:assert/strict';\n" +
    imports + "\ntest('feature', () => { " + check + " });\n");
}

test('default workflow bridge exposes only delivery and the two workflow entry points', async t => {
  const { send, invoke, write, cwd } = await client(t, false);
  const { result } = await send('tools/list', {});
  assert.deepEqual(result.tools.map(t => t.name).sort(), ['aios_capability_evidence', 'aios_delivery', 'aios_plan_auto_gate']);
  assert.ok((await send('tools/call', { name: 'aios_skill_install', arguments: {} })).error);
  write('new.mjs', 'unmanaged');
  assert.deepEqual(await invoke({ action: 'stop' }), {});
  assert.equal(fs.existsSync(path.join(cwd, '.rex-harness')), false);
});

test('ordinary edits produce a bound review, missing or stale assessments cannot finish', async t => {
  const { invoke, write, cwd } = await client(t);
  const stop = () => invoke({ action: 'stop' });
  assert.deepEqual(await stop(), {});
  assert.equal(fs.existsSync(path.join(cwd, '.rex-harness')), false);
  write('old.mjs', 'const local = true;\nexport const changed = 1;\n');
  featureTest(write, "import { created } from './new.mjs'; import { changed } from './old.mjs';", 'assert.equal(created, false); assert.equal(changed, 1);');
  write('new.mjs', 'export const created = true;\n');
  assert.equal((await stop()).decision, 'block');
  const { activationId, snapshot, provider } = await invoke(reviewRequest);
  assert.equal(provider, 'rex-code-review');
  assert.ok(snapshot.patch.includes('+export const changed'));
  assert.ok(snapshot.patch.includes('new.mjs'));
  assert.ok(!snapshot.patch.includes('+const local') && !snapshot.patch.includes('UNRELATED'));
  const submit = { action: 'submit', activationId, inputRef: snapshot.ref, verdict: 'pass',
    standards: 'Reviewed the two module exports.', spec: 'Checked both new bindings.', verification: 'Read both files.' };
  await assert.rejects(invoke({ action: 'submit', inputRef: snapshot.ref }));
  await assert.rejects(invoke({ ...submit, standards: '' }));
  await assert.rejects(invoke({ ...submit, standardsFindings: [{ severity: 'hard' }] }));
  assert.equal((await invoke({ action: 'stop', stopHookActive: true })).continue, false);
  const returned = await invoke({ ...submit, verdict: 'changes-requested' });
  assert.equal(returned.status, 'changes-requested');
  const readLedger = id => JSON.parse(fs.readFileSync(path.join(cwd, '.rex-harness/activations', id + '.json')));
  assert.equal(readLedger(returned.workflowId).status, 'blocked');
  assert.equal(readLedger(returned.workflowId).currentCommand, null);
  const journal = id => fs.readFileSync(path.join(cwd, '.rex-harness/evidence', id + '.ndjson'), 'utf8').trim().split('\n').map(JSON.parse);
  assert.equal(journal(returned.workflowId)[0].findings.spec, submit.spec);
  await assert.rejects(invoke({ ...submit, inputRef: 'wrong' }));
  write('new.mjs', 'export const created = false;\n');
  await assert.rejects(invoke(submit));
  assert.equal((await stop()).decision, 'block');
  const current = await invoke(reviewRequest);
  assert.notEqual(current.snapshot.ref, snapshot.ref);
  const valid = { ...submit, activationId: current.activationId, inputRef: current.snapshot.ref };
  receipt(cwd, current.activationId, '--test', 'feature.test.mjs');
  const done = await invoke(valid);
  assert.equal(journal(done.workflowId)[0].previousWorkflowId, returned.workflowId);
  assert.equal(done.status, 'completed');
  const ledger = JSON.parse(fs.readFileSync(path.join(cwd, '.rex-harness/activations', done.workflowId + '.json')));
  assert.equal(ledger.status, 'completed');
  assert.equal(ledger.reviewVerdict.diffRef, current.snapshot.ref);
  assert.deepEqual(await stop(), {});
  await assert.rejects(invoke(valid));
  write('later.mjs', 'const later = 2;\n');
  assert.equal((await stop()).decision, 'block');
  const next = await invoke(reviewRequest);
  assert.ok(!next.snapshot.patch.includes('new.mjs'));
});

test('Codex installation adds one managed entry and one Stop hook without changing trust or other hooks', async t => {
  const { installCodexDelivery } = await import('../../../../lib/environment/aios-init/codex-delivery.mjs');
  const root = fs.mkdtempSync(path.join(os.tmpdir(), 'aios-delivery-init-'));
  t.after(() => fs.rmSync(root, { recursive: true, force: true }));
  const home = path.join(root, 'user');
  const config = path.join(home, 'config.toml');
  const project = path.join(root, 'workspace');
  const file = path.join(project, 'AGENTS.md');
  const hookFile = path.join(project, '.codex', 'hooks.json');
  const custom = { hooks: [{ type: 'command', command: 'echo project' }] };
  fs.mkdirSync(home);
  fs.mkdirSync(path.dirname(hookFile), { recursive: true });
  fs.writeFileSync(file, '# Project\n');
  fs.writeFileSync(hookFile, JSON.stringify({ hooks: { Stop: [custom] } }));
  const before = 'model = "keep"\n[projects."my-project"]\ntrust_level = "untrusted"\n';
  fs.writeFileSync(config, before);
  const init = () => installCodexDelivery(project, root, { env: { CODEX_HOME: home } });
  await init();
  const saved = [file, config, hookFile].map(p => fs.readFileSync(p, 'utf8'));
  await init();
  assert.deepEqual([file, config, hookFile].map(p => fs.readFileSync(p, 'utf8')), saved);
  assert.ok(saved[0].startsWith('# Project\n') && saved[0].includes('aios_delivery'));
  assert.ok(saved[1].startsWith(before) && saved[1].includes('--workflow-only'));
  assert.equal(saved[1].includes('trusted_hash'), false);
  const { Stop } = JSON.parse(saved[2]).hooks;
  assert.equal(Stop.length, 2);
  assert.deepEqual(Stop[0], custom);
  assert.equal(Stop[1].hooks[0].input.action, 'stop');
  const owned = '[mcp_servers.aios-workflow]\ncommand = "other"\n';
  fs.writeFileSync(config, owned);
  assert.equal((await init()).status, 'external');
  assert.equal(fs.readFileSync(config, 'utf8'), owned);
});

test('large input requires all chunks from the same snapshot', async t => {
  const { invoke, write } = await client(t);
  write('sample.txt', 'A'.repeat(16000));
  const first = await invoke({ action: 'review' });
  assert.ok(first.nextOffset > 0);
  const { activationId, inputRef } = first;
  const assessment = { activationId, inputRef, action: 'submit', verdict: 'pass', standards: 'plain text',
    spec: 'size requirement', verification: 'checked length', verificationMode: 'documentation' };
  await assert.rejects(invoke(assessment));
  await assert.rejects(invoke({ action: 'review', offset: first.nextOffset + 1 }));
  const last = await invoke({ action: 'review', offset: first.nextOffset });
  assert.equal(last.nextOffset, null);
  assert.equal(JSON.parse(first.snapshotChunk + last.snapshotChunk).ref, inputRef);
  assert.equal((await invoke(assessment)).status, 'completed');
});

// 进程退出码只代表进程本身。用真实 MCP 和磁盘工作流验证托管调用。
test('managed delivery is bound to this run, every accepted delta and both evidence axes', async t => {
  const { invoke, write, cwd, guard } = await client(t, true, true);
  const finish = (code = 0) => guard.finish(code);
  assert.equal(finish().exitCode, 0);
  assert.equal(finish(19).exitCode, 19);
  featureTest(write, "import { a } from './new.mjs';", 'assert.equal(a, 42);');
  write('new.mjs', 'export const a = 42;\n');
  assert.notEqual(finish().exitCode, 0);
  const approve = async () => {
    const { activationId, inputRef } = await invoke(reviewRequest);
    receipt(cwd, activationId, '--test', 'feature.test.mjs');
    return invoke({ action: 'submit', activationId, inputRef, verdict: 'pass',
      standards: 'ESM exports', spec: 'a constant', verification: 'checked value' });
  };
  const first = await approve();
  assert.equal(finish().status, 'completed');
  assert.equal(finish().workflowId, first.workflowId);
  featureTest(write, "import { b } from './extra.mjs';", 'assert.equal(b, 43);');
  write('extra.mjs', 'export const b = 43;\n');
  assert.notEqual(finish().exitCode, 0);
  const second = await approve();
  assert.equal(finish().workflowId, second.workflowId);
  assert.equal(finish().exitCode, 0);
  const file = path.join(cwd, '.rex-harness', 'evidence', first.workflowId + '.ndjson');
  const row = JSON.parse(fs.readFileSync(file, 'utf8').trim());
  row.evidence.pop();
  fs.writeFileSync(file, JSON.stringify(row) + '\n');
  assert.notEqual(finish().exitCode, 0);
  assert.equal((await invoke({ action: 'stop' })).continue, false);
});

test('zero exit cannot borrow another connection’s review for identical changes', async t => {
  const { beginCodexDelivery } = await import('../../../../lib/clients/rex-harness/codex-run.mjs');
  const { invoke, write, cwd } = await client(t);
  const guard = beginCodexDelivery(cwd);
  write('one.mjs', 'export const one = 1;\n');
  featureTest(write, "import { one } from './one.mjs';", 'assert.equal(one, 1);');
  const { activationId, inputRef } = await invoke(reviewRequest);
  receipt(cwd, activationId, '--test', 'feature.test.mjs');
  await invoke({ action: 'submit', activationId, inputRef, verdict: 'pass',
    standards: 'ESM', spec: 'one', verification: 'read file' });
  assert.equal(guard.finish(0).status, 'blocked');
});

// 诊断只信任 Codex 给出的项目级精确 Hook，无权限时不得把配置存在当作就绪。
test('delivery diagnostics distinguish Git, advertised tools, loaded hooks and trust', async t => {
  const { installCodexDelivery } = await import('../../../../lib/environment/aios-init/codex-delivery.mjs');
  const { codexDeliveryCheck } = await import('../../../../lib/environment/doctor/codex-delivery.mjs');
  const { beginCodexDelivery } = await import('../../../../lib/clients/rex-harness/codex-run.mjs');
  const { cwd } = await client(t);
  const rootDir = path.resolve(path.dirname(server), '..');
  const env = { ...process.env, CODEX_HOME: path.join(cwd, '.aios', 'codex') };
  const projectRoot = fs.realpathSync.native(cwd);
  const options = { projectRoot, env, rootDir };
  const probe = async (review, hooks) => codexDeliveryCheck({ ...options, probe: async () => ({ review, hooks }) });
  assert.ok((await probe('available', [])).note.includes('review=missing'));
  await installCodexDelivery(cwd, rootDir, { env });
  const hook = { key: path.join(projectRoot, '.codex', 'hooks.json') + ':stop:0:0',
    eventName: 'stop', source: 'project', handlerType: 'mcpTool', enabled: true, trustStatus: 'trusted',
    server: 'aios-workflow', tool: 'aios_delivery' };
  assert.ok((await probe('available', [])).note.includes('Stop=not-loaded'));
  for (const [fields, state] of [[{ trustStatus: 'untrusted' }, 'untrusted'], [{ enabled: false }, 'disabled'],
    [{ key: 'other' }, 'not-loaded'], [{ tool: 'something_else' }, 'not-loaded']]) {
    const report = await probe('available', [{ ...hook, ...fields }]);
    assert.equal(report.status, 'warn');
    assert.ok(report.note.includes('Stop=' + state));
  }
  assert.equal((await probe('unavailable', [hook])).status, 'warn');
  const ready = await probe('available', [hook]);
  assert.equal(ready.status, 'ok', ready.note);
  assert.ok(ready.note.includes('exec-approval=unverified'));
  const sourcePath = path.join(projectRoot, '.codex', 'hooks.json');
  const config = JSON.parse(fs.readFileSync(sourcePath, 'utf8'));
  const command = 'node "' + rootDir.replaceAll('\\', '/') + '/scripts/aios.mjs" client-hook codex';
  const continuity = ['userPromptSubmit', 'preToolUse', 'postToolUse', 'stop'].map(eventName => {
    const event = eventName[0].toUpperCase() + eventName.slice(1);
    (config.hooks[event] ??= []).push({ hooks: [{ type: 'command', command }] });
    return { eventName, sourcePath, command, source: 'project', enabled: true, trustStatus: 'trusted' };
  });
  fs.writeFileSync(sourcePath, JSON.stringify(config));
  assert.match((await probe('available', [hook])).note, /continuity=not-loaded/);
  assert.equal((await probe('available', [hook, ...continuity])).status, 'ok');
  continuity.at(-1).trustStatus = 'untrusted';
  const partial = await probe('available', [hook, ...continuity]);
  assert.equal(partial.status, 'warn');
  assert.match(partial.note, /continuity=untrusted/);
  const broken = path.join(cwd, '.aios', 'broken');
  fs.mkdirSync(broken);
  fs.copyFileSync(path.join(cwd, 'AGENTS.md'), path.join(broken, 'AGENTS.md'));
  fs.writeFileSync(path.join(broken, '.git'), 'invalid');
  assert.equal(beginCodexDelivery(broken).blocked, true);
  const error = await codexDeliveryCheck({ ...options, projectRoot: broken, probe: async () => ({ review: 'available', hooks: [hook] }) });
  assert.ok(error.note.includes('Git=inaccessible'));
  assert.equal(error.status, 'warn');
  assert.equal(await codexDeliveryCheck({ ...options, client: 'claude' }), null);
});

// 用现有的 Rex CLI 运行命令，MCP 不接收可执行的任意命令。
function receipt(cwd, activationId, ...command) {
  const exe = fileURLToPath(new URL('../../../../../rex-harness/bin/rex-harness.mjs', import.meta.url));
  const args = [exe, 'receipt', '--review-activation', activationId, '--', process.execPath, ...command];
  return JSON.parse(execFileSync(process.execPath, args, { cwd, encoding: 'utf8' }));
}

test('delivery requires a passing receipt for this activation, snapshot and checkout', async t => {
  const { cwd, invoke, write, guard } = await client(t, true, true);
  write('feature.test.mjs', "import assert from 'node:assert/strict'; import test from 'node:test'; test('feature', () => assert.equal(1, 2));\n");
  const { activationId, inputRef } = await invoke(reviewRequest);
  const pass = { action: 'submit', activationId, inputRef, standards: 'exports', spec: 'arithmetic',
    verification: 'No tests were run.', verdict: 'pass' };
  await assert.rejects(invoke(pass), /receipt/i);
  await assert.rejects(invoke({ ...pass, verificationMode: 'documentation' }), /documentation/);
  const failed = receipt(cwd, activationId, '--test', 'feature.test.mjs');
  assert.notEqual(failed.receipt.exitCode, 0);
  await assert.rejects(invoke({ ...pass, receiptRef: failed.ref }), /receipt/i);
  assert.equal(guard.finish(0).exitCode, 1);
  write('feature.test.mjs', "import assert from 'node:assert/strict'; import test from 'node:test'; test('feature', () => assert.equal(1, 1));\n");
  const fresh = await invoke(reviewRequest);
  const next = { ...pass, inputRef: fresh.inputRef, activationId: fresh.activationId };
  await assert.rejects(invoke({ ...next, receiptRef: failed.ref }), /receipt/i);
  const good = receipt(cwd, fresh.activationId, '--test', 'feature.test.mjs');
  assert.equal(good.receipt.exitCode, 0);
  assert.equal((await invoke({ ...next, receiptRef: good.ref })).status, 'completed');
  assert.equal(guard.finish(0).status, 'completed');
  fs.writeFileSync(path.join(cwd, '.rex-harness/receipts', good.receipt.receiptId + '.json'), '{}');
  assert.equal(guard.finish(0).exitCode, 1);
});

test('reconnecting the managed MCP restores unfinished reviews and each accepted base', async t => {
  const { cwd, write, guard, invoke, reconnect } = await client(t, true, true);
  write('new.mjs', 'export const version = 1;\n');
  featureTest(write, "import { version } from './new.mjs';", 'assert.equal(version, 1);');
  const first = await invoke(reviewRequest);
  const second = await reconnect();
  assert.equal((await second({ action: 'stop' })).decision, 'block');
  const resumed = await second({ action: 'review' });
  assert.equal(resumed.inputRef, first.inputRef);
  assert.equal(resumed.activationId, first.activationId);
  await assert.rejects(second({ action: 'review', acceptance: [{ criterion: 'other', testFile: 'feature.test.mjs', testName: 'other' }] }), /frozen/);
  await second({ action: 'review' });
  const submit = (call, review) => call({
    action: 'submit', activationId: review.activationId, inputRef: review.inputRef,
    verdict: 'pass', standards: 'module scope', spec: 'version constant', verification: 'node --test',
    receiptRef: receipt(cwd, review.activationId, '--test', 'feature.test.mjs').ref,
  });
  await submit(second, resumed);
  write('new.mjs', 'export const version = 2;\n');
  featureTest(write, "import { version } from './new.mjs';", 'assert.equal(version, 2);');
  const third = await reconnect();
  assert.equal((await third({ action: 'stop' })).decision, 'block');
  const updated = await third(reviewRequest);
  assert.ok(updated.snapshot.patch.includes('-export const version = 1;'));
  assert.ok(updated.snapshot.patch.includes('+export const version = 2;'));
  await submit(third, updated);
  assert.deepEqual(await (await reconnect())({ action: 'stop' }), {});
  assert.equal(guard.finish(0).reviews, 2);
});

test('launcher handles Codex exec forms and only adopts the nearest initialized Git root', async t => {
  const { codexProjectRoot } = await import('../../../../lib/clients/rex-harness/codex-run.mjs');
  const { codexExecIndex, codexExecRoot } = await import('../../../../lib/clients/rex-harness/codex-args.mjs');
  const { cwd } = await client(t);
  const app = path.join(cwd, 'app');
  fs.mkdirSync(app);
  for (const [args, index] of [[['exec'], 0], [['e'], 0], [['-C', 'app', 'exec'], 2],
    [['--config', 'key="exec"', 'e'], 2], [['--', 'exec'], -1], [['review', 'exec'], -1]]) {
    assert.equal(codexExecIndex(args), index);
  }
  assert.equal(codexExecRoot(cwd, ['exec', '-C', 'app']), app);
  assert.equal(codexExecRoot(cwd, ['-C', 'app', 'e']), app);
  assert.equal(codexProjectRoot(app), fs.realpathSync.native(cwd));
  execFileSync('git', ['init', '-q'], { cwd: app });
  assert.equal(codexProjectRoot(app), null);
});

test('additional pages remain frozen, but passing a stale snapshot is forbidden', async t => {
  const { invoke, write } = await client(t);
  write('sample.txt', 'z'.repeat(18000));
  const first = await invoke({ action: 'review' });
  write('sample.txt', 'edited while paging');
  const next = await invoke({ action: 'review', offset: first.nextOffset });
  assert.equal(next.inputRef, first.inputRef);
  assert.equal(JSON.parse(first.snapshotChunk + next.snapshotChunk).ref, first.inputRef);
  await assert.rejects(invoke({ action: 'submit', inputRef: first.inputRef, activationId: first.activationId,
    standards: 'plain', spec: 'text', verification: 'read', verificationMode: 'documentation', verdict: 'pass' }), /changed/);
  assert.equal((await invoke({ action: 'stop' })).decision, 'block');
});

test('delivery rejects successful commands without declared test coverage', async t => {
  const { cwd, invoke, write, guard } = await client(t, true, true);
  write('price.mjs', 'export const total = n => n * 2;\n');
  write('price.test.mjs', "import test from 'node:test'; import assert from 'node:assert/strict';\n" +
    "import {total} from './price.mjs'; test('zero',()=>assert.equal(total(0),0));\n" +
    "test('two',()=>assert.equal(total(2),4));\n");
  const acceptance = [{ criterion: 'Empty order', testFile: 'price.test.mjs', testName: 'zero' }, { criterion: 'Double quantity', testFile: 'price.test.mjs', testName: 'two' }];
  const review = await invoke({ action: 'review', acceptance });
  const { activationId, inputRef } = review;
  assert.deepEqual(review.verification.argv.slice(-3), [process.execPath, '--test', 'price.test.mjs']);
  const submit = { action: 'submit', activationId, inputRef, verdict: 'pass', standards: 'exports',
    spec: 'quantity and zero', verification: 'all passed' };
  for (const args of [['-e', 'process.exit(0)'], ['--check', 'price.mjs']]) {
    const result = receipt(cwd, activationId, ...args);
    assert.equal(result.receipt.exitCode, 0);
    await assert.rejects(invoke({ ...submit, receiptRef: result.ref }), /test|coverage/i);
    assert.equal(guard.finish(0).status, 'blocked');
  }
  const valid = receipt(cwd, activationId, '--test', 'price.test.mjs');
  assert.equal((await invoke({ ...submit, receiptRef: valid.ref })).status, 'completed');
  assert.equal(guard.finish(0).status, 'completed');
});

test('managed implementation reuses the original ready decision without a project file', async t => {
  const { startStandaloneWorkflow } = await import('../../../../../rex-harness/src/index.mjs');
  const { cwd, write, invoke, reconnect, guard } = await client(t, true, true);
  const criteria = ['zero', 'double'];
  const decision = readyDecision(criteria);
  const { workflow } = startStandaloneWorkflow({ rootDir: cwd, workItemKey: 'order',
    request: { requirementsDecision: decision } });
  write('new.mjs', 'export function twice(n) {\n return n * 2;\n}\n');
  const request = await invoke(reviewRequest);
  assert.equal(request.status, 'missing-test-files');
  await assert.rejects(invoke({ action: 'submit', receiptRef: 'command:passed' }), /missing-test-files/);
  assert.deepEqual(request.acceptance.map(item => item.criterion), criteria);
  const file = request.acceptance[0].testFile;
  write(file, "import test from 'node:test'; import assert from 'node:assert/strict'; import { twice } from './new.mjs';\n" +
    "test('zero',()=>assert.equal(twice(0),0)); test('double',()=>assert.equal(twice(2),4));\n");
  const run = ({ verification: { argv } }) => JSON.parse(execFileSync(argv[0], argv.slice(1), { cwd, encoding: 'utf8' })).ref;
  const receiptRef = run(request);
  const review = await invoke({ action: 'review', acceptance: request.acceptance, receiptRef });
  assert.equal(review.snapshot.requirements.workflowActivationId, workflow.workflowActivationId);
  const resume = await reconnect();
  const next = await resume({ action: 'review' });
  assert.equal(next.inputRef, review.inputRef);
  const result = await resume({ action: 'submit', activationId: review.activationId, inputRef: review.inputRef,
    verdict: 'pass', standards: 'module', spec: 'both cases', verification: 'node --test', receiptRef: run(next) });
  assert.equal(result.workflowId, workflow.workflowActivationId);
  assert.equal(guard.finish(0).status, 'completed');
});
