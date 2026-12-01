import assert from 'node:assert/strict';
import fs from 'node:fs';
import path from 'node:path';
import { spawn } from 'node:child_process';
import { fileURLToPath } from 'node:url';

const executable=process.argv[2],workspace=fs.mkdtempSync(path.join(process.env.TEMP,'memo-independent-callers-'));
fs.mkdirSync(path.join(workspace,'cache'));for(let index=0;index<51;index++)fs.writeFileSync(path.join(workspace,'cache',index+'.jsonl'),'{}\n');
fs.mkdirSync(path.join(workspace,'.aios/memo/file'),{recursive:true});
fs.writeFileSync(path.join(workspace,'.aios/memo/file/events.jsonl'),JSON.stringify({schemaVersion:1,eventId:'fixed-caller',storage:'file',space:'default',spaceKey:'default',seq:1,ts:'2026-01-01T00:00:00.000Z',role:'user',kind:'memo',text:'caller fixture',refs:[]})+'\n');
function caller(mode){
  const child=spawn(process.execPath,[fileURLToPath(new URL('./caller-fixture.mjs',import.meta.url)),executable,workspace,mode],{cwd:workspace,env:process.env,windowsHide:true,stdio:['pipe','pipe','pipe']});
  let buffer='',stderr='';const messages=[],waiters=[];
  child.stderr.setEncoding('utf8');child.stderr.on('data',text=>{stderr+=text});
  child.stdout.setEncoding('utf8');child.stdout.on('data',text=>{buffer+=text;let end;while((end=buffer.indexOf('\n'))>=0){const row=JSON.parse(buffer.slice(0,end));buffer=buffer.slice(end+1);const index=waiters.findIndex(waiter=>waiter.stage===row.stage);if(index>=0){const [waiter]=waiters.splice(index,1);waiter.resolve(row)}else messages.push(row)}});
  const closed=new Promise((resolve,reject)=>{child.once('error',reject);child.once('close',(code,signal)=>{for(const waiter of waiters)waiter.reject(new Error('Caller closed: '+stderr));resolve({code,signal,stderr})})});
  const next=stage=>{const index=messages.findIndex(row=>row.stage===stage);if(index>=0)return Promise.resolve(messages.splice(index,1)[0]);return new Promise((resolve,reject)=>{const timer=setTimeout(()=>reject(new Error('Caller fixture stage timed out: '+stage)),10000);waiters.push({stage,resolve:row=>{clearTimeout(timer);resolve(row)},reject:error=>{clearTimeout(timer);reject(error)}})})};
  return{child,closed,next,send:action=>child.stdin.write(JSON.stringify({action})+'\n')};
}
const first=caller('fill'),second=caller('empty');let assertions=0;
try{
  const a=await first.next('ready'),b=await second.next('ready');
  assert.notEqual(a.callerPID,b.callerPID);assert.deepEqual([a.stats.size,a.stats.misses,a.stats.evictions],[50,51,1]);assert.deepEqual([b.stats.size,b.stats.hits,b.stats.misses],[0,0,0]);assertions+=3;
  first.send('pending');await first.next('pending');first.send('dispose');const disposed=await first.next('disposed');
  assert.deepEqual(disposed.pending,{success:false,name:'AbortError'});assert.equal(disposed.settlements,1);assert.deepEqual(await first.closed,{code:0,signal:null,stderr:''});assertions+=3;
  assert.equal(fs.existsSync(path.join(workspace,'.aios/memo/.locks/canonical-events.lock')),false);assertions++;
  second.send('health');assert.deepEqual((await second.next('health')).rows,['fixed-caller']);assertions++;
  second.send('dispose');await second.next('disposed');assert.deepEqual(await second.closed,{code:0,signal:null,stderr:''});assertions++;
}finally{
  for(const item of [first,second])if(item.child.exitCode===null){item.child.stdin.end();await item.closed}
  fs.rmSync(workspace,{recursive:true,force:true});
}
console.log(JSON.stringify({status:'PASS',scenario:'MR.LC.session-disposal-cache-isolation',assertions,twoIndependentCallerProcesses:true,actualGeneratedModules:true,closeAcknowledgedBeforeCallerExit:true,pidUsedForCleanup:false,canonicalReceipt:false}));
