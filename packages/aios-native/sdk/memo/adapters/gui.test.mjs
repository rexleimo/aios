import assert from 'node:assert/strict';
import fs from 'node:fs';
import path from 'node:path';
import net from 'node:net';
import crypto from 'node:crypto';
import { pathToFileURL } from 'node:url';
import { NativeMemoClient } from '../client.mjs';
import { createMemoProjections } from './projections.mjs';

const executable=process.argv[2],admission=JSON.parse(fs.readFileSync(process.argv[3]));
const source=admission.source,sandbox=fs.mkdtempSync(path.join(process.env.TEMP,'memo-gui-lifecycle-'));
const selectedMode=process.argv[4]||'both',traceFile=process.argv[5];assert.ok(['both','source','native'].includes(selectedMode));
const trace=(mode,stage,details={})=>{if(traceFile)fs.appendFileSync(traceFile,JSON.stringify({at:new Date().toISOString(),callerPID:process.pid,mode,stage,...details})+'\n')};
const verifySource=()=>{for(const row of admission.sourceFacts||[])assert.equal(crypto.createHash('sha256').update(fs.readFileSync(path.join(source,row.path))).digest('hex'),row.sha256,row.path)};
verifySource();
const original=await import(pathToFileURL(path.join(source,'scripts/lib/memory/memo/cli/surface/gui.mjs')));
const client=new NativeMemoClient({executable,cwd:sandbox});const native=createMemoProjections(client,{sourceRoot:source}).namespace('cli/surface/gui.mjs');
const freePort=async()=>{const server=net.createServer();await new Promise((resolve,reject)=>{server.once('error',reject);server.listen(0,'127.0.0.1',resolve)});const port=server.address().port;await new Promise((resolve,reject)=>server.close(error=>error?reject(error):resolve()));return port};
const delay=ms=>new Promise(resolve=>setTimeout(resolve,ms));
let assertions=0;const results=[];
try{
 for(const [mode,api]of[['source',original],['native',native]].filter(([mode])=>selectedMode==='both'||selectedMode===mode)){
  trace(mode,'begin');
  const workspace=path.join(sandbox,mode);fs.mkdirSync(workspace);const port=await freePort();const before={SIGINT:process.listenerCount('SIGINT'),SIGTERM:process.listenerCount('SIGTERM')};
  const plan=api.buildMemoGuiLaunchPlan(['gui','--no-open','--port',String(port)],{workspaceRoot:workspace,aiosRootDir:source});assert.equal(plan.openBrowser,false);assert.ok(plan.contextDbArgs.includes('--no-open'));assertions+=2;
  trace(mode,'before-start',{port});const promise=api.runMemoGuiServer(plan);trace(mode,'after-start',{pid:promise.pid});let error;promise.catch(value=>{error=value});
  assert.equal(typeof promise.then,'function');assert.equal(typeof promise.kill,'function');assert.equal(typeof Object.getOwnPropertyDescriptor(promise,'pid').get,'function');assert.ok(promise.pid>0);assertions+=4;
  let response,body;const endpoint=`http://127.0.0.1:${port}/api/sessions?workspace=${encodeURIComponent(workspace)}`;const started=Date.now();
  try{
   for(;;){if(error)throw error;try{response=await fetch(endpoint,{signal:AbortSignal.timeout(500)});body=await response.json();break}catch(failure){if(Date.now()-started>15000)throw failure;await delay(25)}}
   assert.equal(response.status,200);assert.ok(Array.isArray(body));assertions+=2;
   trace(mode,'http-ready',{pid:promise.pid,port,status:response.status});
   const hostile=await fetch(endpoint,{headers:{Origin:'https://foreign.example'}});assert.equal(hostile.status,403);assertions++;
   results.push({mode,port,pid:promise.pid,status:response.status,body,contentType:response.headers.get('content-type'),hostileStatus:hostile.status});
  }finally{trace(mode,'before-kill');promise.kill('SIGTERM');trace(mode,'kill-returned');await promise;trace(mode,'promise-settled')}
  assert.equal(process.listenerCount('SIGINT'),before.SIGINT);assert.equal(process.listenerCount('SIGTERM'),before.SIGTERM);assertions+=2;
  const probe=net.createServer();await new Promise((resolve,reject)=>{probe.once('error',reject);probe.listen(port,'127.0.0.1',resolve)});await new Promise(resolve=>probe.close(resolve));assertions++;
  trace(mode,'port-rebound');const broken=api.buildMemoGuiLaunchPlan(['gui','--no-open'],{workspaceRoot:workspace});assert.equal(broken.aiosRootDir,path.join(source,'scripts/lib'));trace(mode,'before-default-failure');const rejected=api.runMemoGuiServer(broken);await assert.rejects(rejected,{code:'AIOS_MEMO_GUI_FAILED'});assertions+=2;trace(mode,'default-failure-observed');
  const foreign=net.createServer();await new Promise((resolve,reject)=>{foreign.once('error',reject);foreign.listen({port:0,host:'::',ipv6Only:false},resolve)});try{const occupied=api.buildMemoGuiLaunchPlan(['gui','--no-open','--port',String(foreign.address().port)],{workspaceRoot:workspace,aiosRootDir:source});trace(mode,'before-occupied-failure',{foreignAddress:foreign.address()});await assert.rejects(api.runMemoGuiServer(occupied),{code:'AIOS_MEMO_GUI_FAILED'});assert.ok(foreign.listening);assertions+=2;trace(mode,'occupied-failure-observed')}finally{await new Promise(resolve=>foreign.close(resolve))}
 }
 if(selectedMode==='both'){assert.deepEqual(results[1].body,results[0].body);assert.equal(results[1].contentType,results[0].contentType);assertions+=2}
}finally{trace(selectedMode,'before-client-dispose');await client.dispose();trace(selectedMode,'after-client-dispose');verifySource();fs.rmSync(sandbox,{recursive:true,force:true})}
console.log(JSON.stringify({status:'PASS',selectedMode,completeSourceComparison:selectedMode==='both',assertions,scenarios:['MR.GUI.explicit-lifecycle','MR.GUI.failure-contract'],results,canonicalReceipt:false}));
