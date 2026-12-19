import test from 'node:test';
import assert from 'node:assert/strict';
import { execFileSync } from 'node:child_process';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { setTimeout as delay } from 'node:timers/promises';
import {
  busy, canApply, emptyDesk, emptyDraft, listWaiting, needsDecision, pending,
} from '../src/components/console/flows/home/bot/state.ts';

test('a new project starts without sample content and with an unsent chat draft',()=>{
  const desk=emptyDesk();
  for (const key of ['threads','schedules','plugins','workers','notes','inbox']) assert.deepEqual(desk[key],[]);
  assert.deepEqual(emptyDraft(),{text:'',files:[],mode:'chat'});
});

test('only a pending backend approval offers a decision and never while a command runs',()=>{
  const turn={status:'needs_you',check:{id:'a1',status:'pending'}};
  assert.equal(needsDecision(turn),'a1');
  for(const status of ['executing','passed','denied','failed']){
    assert.ok(!needsDecision({...turn,check:{...turn.check,status}}));
  }
  assert.ok(!needsDecision({...turn,status:'cancelled'}));
  assert.ok(!needsDecision({...turn,status:'completed'}));
  assert.ok(!needsDecision({...turn,status:'paused'}));
});

test('changes need a completed proposal and a successful check when one was requested',()=>{
  const run={status:'completed',digest:'hash',check:{status:'passed'}};
  assert.equal(canApply(run),true);
  for (const patch of [{check:{status:'failed'}},{check:{status:'denied'}},{appliedAt:'now'},{digest:''},{status:'running'}]){
    assert.equal(canApply({...run,...patch}),false);
  }
});

test('an inactive approval stays discoverable, retry clears a past failure and reminders remain visible',()=>{
  const desk=emptyDesk();
  const pendingThread={id:'A',turns:[{id:'r1',status:'needs_you'}]};
  const activeThread={id:'B',turns:[{id:'r2',status:'failed'},{id:'r3',status:'running'}]};
  const message={id:'n1',title:'ping'};
  desk.threads.push(activeThread,pendingThread);
  desk.inbox.push({taskId:'r1'},message);
  assert.deepEqual(listWaiting(desk),[{thread:pendingThread,item:null},{thread:null,item:message}]);
  assert.deepEqual(listWaiting(JSON.parse(JSON.stringify(desk))),listWaiting(desk));
});

test('no timer promotes a task and interrupted work can be resubmitted',()=>{
  for(const status of ['queued','running','checkpoint']){
    assert.ok(busy(status));
    assert.ok(pending({status}));
  }
  assert.equal(pending({status:'needs_you'}),true);
  assert.equal(pending({status:'paused'}),false);
  assert.equal(pending({status:'cancelled'}),false);
});

test('a full regression is never an applyable patch and only the original pending check offers approval',()=>{
  const run={status:'needs_you',digest:'abc',check:{id:'check1',status:'pending',regression:{total:2}}};
  assert.equal(needsDecision(run),'check1');
  for(const status of ['executing','passed','failed','interrupted','denied']){
    const turn={...run,status:'completed',check:{...run.check,status}};
    assert.equal(canApply(turn),false);
    assert.ok(!needsDecision(turn));
  }
});

// A fresh UI process must rediscover the same desktop host. Closing the
// first process must not cancel a reminder or require a page to tick it.
test('the desktop inbox receives a reminder with the UI fully closed', async t => {
  const root = fs.realpathSync(fs.mkdtempSync(path.join(os.tmpdir(), 'aios-desk-ui-')));
  const project = path.join(root, 'project');
  const home = path.join(root, 'bot');
  const desks = path.join(home, 'desks');
  fs.mkdirSync(project);
  const owner = () => {
    const entries = fs.readdirSync(desks);
    assert.equal(entries.length, 1);
    const folder = path.join(desks, entries[0]);
    const info = JSON.parse(fs.readFileSync(path.join(folder, 'owner.json'), 'utf8'));
    assert.equal(info.project, project);
    assert.equal(fs.readFileSync(path.join(folder, 'instance', 'pid'), 'utf8'), String(info.pid));
    assert.ok(Number.isSafeInteger(info.pid) && info.pid > 1 && info.pid !== process.pid);
    return { folder, pid: info.pid };
  };
  t.after(async () => {
    if (fs.existsSync(desks) && fs.readdirSync(desks).length) {
      const {pid} = owner();
      process.kill(pid, 'SIGTERM');
      for (let i = 0; i < 50; i++) {
        try { process.kill(pid, 0); } catch { break; }
        await delay(50);
      }
    }
    // A Windows process can still have its cwd open just after the PID exits.
    await fs.promises.rm(root, {recursive: true, force: true, maxRetries: 8, retryDelay: 150});
  });
  const bridge = new URL('../src/app/api/sessions/bot/bridge.mjs', import.meta.url);
  function openAndExit(action) {
    const program = [
      'import { desktopRequest } from ' + JSON.stringify(bridge.href) + ';',
      'async function call(command) {',
      '  const {status,body} = await desktopRequest("current", command);',
      '  if (status !== 200) throw new Error(body.error);',
      '  return body;',
      '}',
      action,
    ].join('\n');
    return JSON.parse(execFileSync(process.execPath, ['--input-type=module', '-e', program], {
      cwd: path.resolve(import.meta.dirname, '../../../..'), encoding: 'utf8',
      env: {
        ...process.env, HOME: project, USERPROFILE: project, PATH: path.dirname(process.execPath),
        AIOS_DESK_HOME: home, AIOS_PROJECT_ROOT: project, AIOS_BOT_DISABLE_DESKTOP_NOTIFY: '1',
      },
      windowsHide: true, timeout: 30000,
    }));
  }
  const before = openAndExit(`
    await call({action:"remember", text:"continuity"});
    const dueAt = new Date(Date.now()+2200).toISOString();
    console.log(JSON.stringify(await call({action:"remind", text:"review now", dueAt})));
  `);
  assert.equal(before.inbox.length, 0);
  const {folder, pid} = owner();
  const due = Date.parse(before.schedules[0].dueAt);
  assert.ok(due > Date.now(), 'the original UI must be gone before the reminder fires');
  await delay(due - Date.now() + 450);
  const persisted = JSON.parse(fs.readFileSync(path.join(folder, 'state.json'), 'utf8'));
  assert.equal(persisted.inbox[0]?.body, 'review now', 'inbox updated before reopening the UI');
  const after = openAndExit('console.log(JSON.stringify(await call({action:"state"})));');
  assert.equal(owner().pid, pid);
  assert.equal(after.notes[0]?.content, 'continuity');
  assert.equal(after.inbox.length, 1);
  assert.equal(after.inbox[0]?.id, persisted.inbox[0].id);
  assert.equal(after.schedules[0].enabled, false);
});
