import test from 'node:test';
import assert from 'node:assert/strict';
import fs from 'node:fs';
import path from 'node:path';
import os from 'node:os';
import { setTimeout as delay } from 'node:timers/promises';
import { createStore } from '../../lib/bot/store.mjs';
import { runClient } from '../../lib/bot/runtime/clients.mjs';
import { requestCheck, decideCheck } from '../../lib/bot/runtime/backends/approval.mjs';

const preset = ['npm', 'run', 'test:regression'];
const entry = 'scripts/run-test-suite.mjs';
const reporter = 'scripts/lib/bot/runtime/backends/regression/reporter.mjs';
function fixture(t, second = 'assert.ok(true)') {
  const root = fs.mkdtempSync(path.join(os.tmpdir(), 'aios-bot-run-'));
  const projectDir = path.join(root, 'app');
  const store = createStore({ stateDir: path.join(root, 'state') });
  const task = { id: 'run', threadId: 'thread', workerId: 'codex', status: 'running',
    workspace: path.join(root, 'isolated'), proposals: [], events: [] };
  store.state.tasks.push(task);
  fs.mkdirSync(task.workspace);
  const write = (name, text) => {
    const file = path.join(projectDir, name);
    fs.mkdirSync(path.dirname(file), { recursive: true });
    fs.writeFileSync(file, text);
  };
  const manifest = JSON.parse(fs.readFileSync('scripts/test-suites.json'));
  manifest.regression.files = ['scripts/tests/a.test.mjs', 'scripts/tests/b.test.mjs'];
  manifest.regression.concurrency = 1;
  write('scripts/test-suites.json', JSON.stringify(manifest));
  write('package.json', JSON.stringify({ name: 'aios-scripts', scripts: { 'test:regression': 'node '+entry+' regression' } }));
  for (const file of [entry, 'scripts/lib/tooling/test-suite-runner.mjs', reporter]) {
    if (fs.existsSync(file)) write(file, fs.readFileSync(file));
  }
  write(manifest.regression.files[0], "import test from 'node:test';import fs from 'node:fs';test('a',()=>{fs.appendFileSync('started','x');console.log('SECRET-UNTRUSTED-STDOUT')});");
  write(manifest.regression.files[1], "import test from 'node:test';import assert from 'node:assert/strict';test('b',async()=>{await new Promise(r=>setTimeout(r,700));"+second+"});");
  t.after(() => fs.rmSync(root, { recursive: true, force: true }));
  const controller = new AbortController();
  // These two disposable tests already run inside the parent suite's guard.
  const ctx = { projectDir, guard: null, signal: controller.signal };
  const request = (cmd = preset) => requestCheck(store, task, cmd, true, projectDir);
  const decide = (decision = 'approve', id = task.check.id) => decideCheck(store, task, id, decision, ctx);
  const started = () => fs.existsSync(path.join(projectDir,'started')) && fs.readFileSync(path.join(projectDir,'started'),'utf8');
  return { store, task, projectDir, write, controller, request, decide, started };
}

async function until(predicate) {
  for (let i=0; i<200; i++) {
    if (predicate()) return;
    await delay(50);
  }
  assert.fail('expected lifecycle transition');
}

test('only the desktop preset can request a run, denial and old approvals never launch', async t => {
  const { task, request, decide, started, projectDir } = fixture(t);
  assert.equal(request([...preset,'--help']).ok, false);
  task.threadId = '';
  assert.equal(request().ok, false);
  task.threadId = 'thread';
  task.proposals = [{ name:'unapplied' }];
  assert.equal(request().ok, false);
  task.proposals = [];
  assert.equal(request().status, 202);
  assert.equal(task.check.cwd, fs.realpathSync(projectDir));
  assert.equal(task.check.regression.total, 2);
  assert.equal(task.status, 'needs_you');
  assert.equal((await decide('approve','other')).status,409);
  assert.equal((await decide('deny')).ok, true);
  assert.equal((await decide()).status,409);
  assert.equal(task.check.status,'denied');
  assert.equal(started(),false);
});

test('desktop returns immediately, persists partial file logs and verifies the real process result once', async t => {
  const { store, task, request, decide, started } = fixture(t);
  assert.equal(request().status, 202);
  assert.equal(started(), false);
  assert.equal((await decide()).status, 202);
  assert.equal(task.check.status,'executing');
  assert.equal((await decide()).status,409);
  const run=task.check.regression;
  await until(()=>run.completed===1 && task.status==='running');
  assert.match(run.logs.join('\n'), /a\.test\.mjs/);
  await until(()=>task.check.status!=='executing');
  assert.equal(task.status,'completed');
  assert.equal(task.check.outcome.status,0);
  assert.equal(run.completed,2);
  assert.equal(run.passed,2);
  assert.equal(started(),'x');
  const saved=fs.readFileSync(path.join(store.root,'state.json'),'utf8');
  assert.doesNotMatch(saved,/SECRET-UNTRUSTED-STDOUT/);
  assert.equal(JSON.parse(saved).tasks[0].check.status,'passed');
});

test('a failing test remains failed with diagnostics, even after the other file passes', async t => {
  const { task, request, decide } = fixture(t, 'assert.fail("fixture-failure")');
  assert.equal(request().status,202);
  await decide();
  await until(()=>task.check.status!=='executing');
  assert.equal(task.status,'failed');
  assert.equal(task.check.regression.failed,1);
  assert.equal(task.check.outcome.status,1);
  assert.match(task.check.regression.failures.join(' '),/b\.test\.mjs/);
});

test('changed tests invalidate the grant, zero exit without a summary cannot pass', async t => {
  const f=fixture(t);
  assert.equal(f.request().status,202);
  f.write('scripts/tests/a.test.mjs','throw Error("changed")');
  await f.decide();
  await until(()=>f.task.status!=='running');
  assert.equal(f.task.check.status,'failed');
  assert.equal(f.started(),false);
  const g=fixture(t);
  g.write(entry,'process.exitCode=0');
  assert.equal(g.request().status,202);
  await g.decide();
  await until(()=>g.task.status!=='running');
  assert.equal(g.task.check.status,'failed');
  assert.equal(g.task.check.outcome.status,0);
});

test('stopping the owned runner cannot replay the consumed grant', async t => {
  const f=fixture(t);
  assert.equal(f.request().status,202);
  await f.decide();
  await until(()=>f.started());
  f.controller.abort();
  await until(()=>f.task.check.status!=='executing');
  assert.equal(f.task.check.status,'interrupted');
  assert.equal((await f.decide()).status,409);
  assert.equal(f.started(),'x');
});

test('the Codex client receives the structured preset and its response can only propose it', async t => {
  const f = fixture(t);
  const output = JSON.stringify({ type: 'item.completed', item: { type: 'agent_message',
    text: JSON.stringify({ summary: 'please approve', command: preset, writes: [] }) } });
  const program = "const input = require('fs').readFileSync(0,'utf8');" +
    "if (!input.includes(" + JSON.stringify(JSON.stringify(preset)) + ")) process.exit(1);" +
    "console.log("+JSON.stringify(output)+")";
  const worker = { id:'codex', command: process.execPath, args: ['-e', program] };
  await runClient(worker, { ...f.task, prompt:'regression', files:[] }, new Map(), event=>{
    if (event.type === 'result') assert.equal(f.request(event.command).status,202);
  });
  assert.equal(f.task.check.status,'pending');
  assert.equal(f.started(),false);
  assert.equal(requestCheck(f.store, f.task, preset, true, f.projectDir).status,409);
});

test('pending approvals cannot start a second suite or replace the actual project directory', async t => {
  const f = fixture(t);
  assert.ok(f.request().ok);
  f.store.state.tasks.push({ id:'other', check:{ status:'executing', regression:{} } });
  assert.equal((await f.decide()).status,409);
  assert.equal(f.task.check.status,'pending');
  f.store.state.tasks.pop();
  f.task.check.cwd=f.task.workspace;
  await f.decide();
  await until(()=>f.task.status!=='running');
  assert.equal(f.task.error,'regression-input-changed');
  assert.equal(f.started(),false);
});
