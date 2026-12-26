import test from 'node:test';
import assert from 'node:assert/strict';
import { execFileSync } from 'node:child_process';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { setTimeout as delay } from 'node:timers/promises';
import { createBotService } from '../../lib/bot/service.mjs';

async function fixture(t) {
  const root = fs.mkdtempSync(path.join(os.tmpdir(), 'aios-bot-desk-'));
  const projectDir = path.join(root, 'repo');
  const stateDir = path.join(root, 'state');
  const workerConfigPath = path.join(root, 'workers.json');
  fs.mkdirSync(projectDir);
  const git = (...args) => execFileSync('git', args, { cwd: projectDir, windowsHide: true, stdio: 'ignore' });
  git('init', '-q');
  const file = path.join(projectDir, 'hello.js');
  fs.writeFileSync(file, 'const before = 1;\n');
  git('add','hello.js');
  git('-c', 'user.email=test@example.invalid', '-c', 'user.name=Test', 'commit', '-qm', 'before');
  const events = [
    { type: 'action', kind: 'write-file', path: 'hello.js', content: 'const after = 2;\n' },
    { type: 'result', summary: 'changed', command: ['node', '--check', 'hello.js'] },
  ];
  fs.writeFileSync(workerConfigPath, JSON.stringify([{ id: 'fixture', verified: true, permissionSeam: 'fixture',
    command: process.execPath, args: ['-e', 'for(const e of '+JSON.stringify(events)+') console.log(JSON.stringify(e))'] }]));
  let service, info;
  async function start() {
    service = createBotService({ stateDir, projectDir, workerConfigPath, port: 0, notifier() {} });
    info = await service.start();
  }
  await start();
  t.after(async () => {
    await service.stop();
    for (const task of service.store.state.tasks) {
      if (task.workspace && path.dirname(task.workspace).startsWith(path.join(os.tmpdir(), 'aios-worker-journal-'))) {
        git('worktree','remove','--force', task.workspace);
        fs.rmdirSync(path.dirname(task.workspace));
      }
    }
    fs.rmSync(root, { recursive: true, force: true });
  });
  async function call(action='state', args={}, status=200) {
    const response = await fetch('http://127.0.0.1:'+info.port+'/api/desk', {
      method: 'POST', headers: { 'content-type':'application/json', authorization:'Bearer '+service.store.token },
      body: JSON.stringify({ action, ...args }),
    });
    const data = await response.json();
    assert.equal(response.status, status, action + ' ' + (data.error || ''));
    return data;
  }
  return { call, file, workerConfigPath, restart: async () => { await service.stop(); await start(); } };
}

async function waiting(call) {
  await call('send', { mode:'task', text:'replace variable', files:['hello.js'], workerId:'fixture' });
  for (let i=0; i<90; i++) {
    const state=await call();
    const thread=state.threads[0];
    const run=thread.turns.at(-1);
    if (run.status==='needs_you') return { threadId:thread.id, runId:run.id, approvalId:run.check.id, run };
    await delay(100);
  }
  assert.fail('expected pending command, not an invented success');
}

test('real desk opens empty, runs a worker, gates check and applies reviewed bytes only on request', async t => {
  const { call, file, restart }=await fixture(t);
  assert.deepEqual((await call()).threads, []);
  const { threadId,runId,approvalId,run }=await waiting(call);
  assert.match(run.diff,/\+const after/);
  assert.equal(run.check.outcome,undefined);
  assert.match(fs.readFileSync(file,'utf8'), /before/);
  await call('approve',{threadId:'another',runId,approvalId,decision:'approve'},404);
  await restart();
  const state=await call('approve',{threadId,runId,approvalId,decision:'approve'});
  const done=state.threads[0].turns[0];
  assert.equal(done.status,'completed');
  assert.equal(done.check.outcome.ok,true);
  assert.match(fs.readFileSync(file,'utf8'),/before/);
  await call('approve',{threadId,runId,approvalId,decision:'approve'},409);
  await call('apply',{threadId,runId,digest:done.digest});
  assert.match(fs.readFileSync(file,'utf8'),/after/);
  await call('apply',{threadId,runId,digest:done.digest},409);
});

test('rejection never runs the check and cannot be replayed',async t=>{
  const {call,file}=await fixture(t);
  const {threadId,runId,approvalId}=await waiting(call);
  await call('approve',{threadId,runId,approvalId,decision:'deny'});
  await call('approve',{threadId,runId,approvalId,decision:'approve'},409);
  const run=(await call()).threads[0].turns[0];
  assert.equal(run.status,'cancelled');
  assert.equal(run.check.outcome,undefined);
  assert.match(fs.readFileSync(file,'utf8'),/before/);
});

test('local edits conflict instead of getting overwritten',async t=>{
  const {call,file}=await fixture(t);
  const {threadId,runId,approvalId}=await waiting(call);
  const data=await call('approve',{threadId,runId,approvalId,decision:'approve'});
  fs.writeFileSync(file,'const local = 3;');
  await call('apply',{threadId,runId,digest:data.threads[0].turns[0].digest},409);
  assert.match(fs.readFileSync(file,'utf8'),/local/);
});

test('memory and active reminders survive service restart and stay local to the project', async t=>{
  const {call,restart}=await fixture(t);
  const other=await fixture(t);
  const memory=(await call('remember',{text:'workspace note'})).notes[0];
  const schedule=await call('remind',{text:'ping',repeat:'daily',dueAt:new Date(Date.now()+500).toISOString()});
  await call('remind',{text:'cancel',dueAt:new Date(Date.now()+500).toISOString()});
  const cancelled=(await call()).schedules.at(-1);
  await call('removeReminder',{id:cancelled.id});
  await restart();
  await delay(900);
  const state=await call();
  assert.equal(state.notes[0].content,'workspace note');
  assert.equal(state.schedules[0].enabled,true);
  assert.equal(state.inbox.length,1);
  assert.equal(state.inbox[0].body,'ping');
  assert.equal((await other.call()).inbox.length,0);
  assert.equal((await other.call()).notes.length,0);
  assert.equal((await call('read',{id:state.inbox[0].id})).inbox.length,0);
  assert.equal((await call('forget',{id:memory.id})).notes.length,0);
  assert.equal((await call('removeReminder',{id:schedule.schedules[0].id})).schedules.length,0);
});

test('a plugin requires its pinned digest and executes only the selected local bundle', async t=>{
  const {call}=await fixture(t);
  const module=Buffer.from('export default async input => input.toUpperCase()').toString('base64');
  const bundle=JSON.stringify({id:'upper',runtime:'node-v1',permissions:[],module});
  const {inspected}=await call('inspectPlugin',{bundle});
  assert.equal(inspected.id,'upper');
  const sha256=inspected.sha256;
  await call('installPlugin',{bundle,sha256:'wrong'},409);
  assert.deepEqual((await call()).plugins,[]);
  await call('installPlugin',{bundle,sha256});
  await call('send',{mode:'plugin',plugin:'upper',text:'ab',sha256:'stale'},409);
  await call('send',{mode:'plugin',plugin:'upper',text:'ab',sha256});
  let turn;
  for(let i=0;i<60;i++){
    turn=(await call()).threads[0].turns[0];
    if(turn.status!=='running') break;
    await delay(100);
  }
  assert.equal(turn.status,'completed',turn.error);
  assert.equal(turn.summary,'AB');
  assert.equal((await call('removePlugin',{id:'upper',sha256})).plugins.length,0);
});

test('only the selected file and workspace are eligible for a decision',async t=>{
  const {call}=await fixture(t);
  const other=await fixture(t);
  assert.deepEqual((await call('files',{query:'hello'})).files,['hello.js']);
  await call('send',{mode:'task',workerId:'fixture',text:'edit',files:['../hello.js']},400);
  const {threadId,runId,approvalId}=await waiting(call);
  await other.call('approve',{threadId,runId,approvalId,decision:'approve'},404);
  await call('archive',{threadId},409);
  await call('approve',{threadId,runId,approvalId,decision:'deny'});
  assert.equal((await call('archive',{threadId})).threads.length,0);
});

test('GUI default acceleration persists and a task snapshots its override', async t => {
  const { call } = await fixture(t);
  const enabled = await call('setAcceleration', {
    policy: { enabled: true, profileId: 'fixture', workerId: 'fixture', mode: 'work', scope: 'project' },
  });
  assert.equal(enabled.acceleration.enabled, true);
  assert.equal(enabled.acceleration.workerId, 'fixture');
  await call('send', { mode: 'task', text: 'use local acceleration', files: ['hello.js'], workerId: 'fixture', accelerationOverride: 'analysis' });
  const state = await call();
  assert.equal(state.threads[0].turns[0].acceleration.mode, 'analysis');
  assert.equal(state.threads[0].turns[0].acceleration.profileId, 'fixture');
});

test('analysis acceleration blocks file actions at the runtime gate', async t => {
  const { call } = await fixture(t);
  await call('setAcceleration', {
    policy: { enabled: true, profileId: 'fixture', workerId: 'fixture', mode: 'work', scope: 'project' },
  });
  await call('send', { mode: 'task', text: 'analyze only', files: ['hello.js'], workerId: 'fixture', accelerationOverride: 'analysis' });
  let run;
  for (let i = 0; i < 90; i++) {
    const state = await call();
    run = state.threads[0].turns[0];
    if (run.status === 'needs_you') break;
    await delay(100);
  }
  assert.equal(run.status, 'needs_you');
  assert.equal(run.events.some(event => event.type === 'action-observed' && event.decision === 'blocked'), true);
  assert.doesNotMatch(run.diff, /after/);
});

test('local agent worker configuration hot reloads without restarting the desk', async t => {
  const { call, workerConfigPath } = await fixture(t);
  const replacement = [{ id: 'fixture-reloaded', verified: true, permissionSeam: 'fixture',
    command: process.execPath, args: ['-e', 'process.stdout.write(JSON.stringify({type:"result",summary:"reloaded"}))'] }];
  fs.writeFileSync(workerConfigPath, JSON.stringify(replacement));
  for (let i = 0; i < 30; i++) {
    const state = await call();
    if (state.workers.some(worker => worker.id === 'fixture-reloaded')) {
      assert.equal(state.workers.some(worker => worker.id === 'fixture'), false);
      return;
    }
    await delay(50);
  }
  assert.fail('expected local agent worker configuration to hot reload');
});
