import assert from 'node:assert/strict';
import fs from 'node:fs';
import path from 'node:path';
import { createHash } from 'node:crypto';
import { spawn } from 'node:child_process';
import { pathToFileURL } from 'node:url';
import { NativeMemoClient } from '../client.mjs';
import { createMemoProjections } from '../adapters/projections.mjs';
import { encodeValue, decodeValue } from '../values.mjs';

const executable=process.argv[2],frozen=process.env.AIOS_MEMO_ORACLE_ROOT;
assert.ok(executable&&frozen);
const workspace=fs.mkdtempSync(path.join(process.env.TEMP,'memo-lifecycle-'));
const client=new NativeMemoClient({executable,cwd:workspace});
const projections=createMemoProjections(client,{sourceRoot:frozen});
const module=file=>import(pathToFileURL(path.join(frozen,'scripts/lib/memory/memo',file)));
const events=projections.namespace('storage/events/events-write.mjs'),read=projections.namespace('storage/events/events-read.mjs'),query=projections.namespace('storage/views/query.mjs');
const sha=bytes=>createHash('sha256').update(bytes).digest('hex');
const scenarios=[];let assertions=0;
const check=(value,expected)=>{assert.deepEqual(value,expected);assertions++};
async function scenario(id,task){await task();scenarios.push(id)}
async function rejects(promise,predicate){await assert.rejects(promise,predicate);assertions++}
const deferred=()=>{let resolve;const promise=new Promise(done=>{resolve=done});return{resolve,promise}};
const originalWrite=await module('storage/events/events-write.mjs');
try{
  await events.appendMemoEvent({workspaceRoot:workspace,text:'needle callback fixture'});
  await scenario('CLI.io-callback-receiver',async()=>{
    const io={values:[],log(value){this.values.push(value)},error(value){this.values.push(value)}};
    await projections.namespace('cli/core/run.mjs').runMemo({argv:['list']},{rootDir:workspace,io});
    check(io.values.some(value=>String(value).includes('needle callback fixture')),true);
  });
  await scenario('MR.LC.reentry-sync-stat',async()=>{
    const originalRead=await module('storage/events/events-read.mjs'),originalQuery=await module('storage/views/query.mjs');
    const observe=async(q,r)=>{r.clearMemoEventsCache();const order=[];const result=await q.searchMemoEvents(workspace,{storage:'file',query:'needle',embedder:{name:'caller',async embedText(text){order.push(['embed',text]);const stats=r.memoEventsCacheStats();check(stats.size>=1,true);const nested=await q.listMemoEvents(workspace,{storage:'file'});order.push(['nested',nested.map(row=>row.eventId)]);return[0.6,0.8]}}});return{order,result}};
    const expected=await observe(originalQuery,originalRead),actual=await observe(query,read);
    check(actual,expected);
  });
  await scenario('MR.LC.callback-error-and-late-response',async()=>{
    const failure=Object.assign(new TypeError('callback identity fixture'),{code:'CALLBACK_LIFECYCLE',path:'caller-owned',extra:{z:1,a:2}});
    let failedCalls=0,successfulCalls=0;
    const first=query.searchMemoEvents(workspace,{storage:'file',query:'needle',embedder:{name:'fail',async embedText(){failedCalls++;throw failure}}});
    const second=query.searchMemoEvents(workspace,{storage:'file',query:'needle',embedder:{name:'good',async embedText(){successfulCalls++;return[0.6,0.8]}}});
    await rejects(first,error=>error.name===failure.name&&error.message===failure.message&&JSON.stringify({...error})===JSON.stringify({...failure}));
    check((await second)[0].text,'needle callback fixture');check(failedCalls,1);check(successfulCalls>0,true);
    const ready=deferred(),late=deferred(),controller=new AbortController();let settlements=0;
    const cancelled=client.call('legacy:storage/base/lock.mjs#withMemoStorageLock',[{workspaceRoot:workspace},async()=>{ready.resolve();return late.promise}],{signal:controller.signal});
    cancelled.then(()=>{settlements++},()=>{settlements++});await ready.promise;controller.abort();await rejects(cancelled,{name:'AbortError'});
    late.resolve('stale-result');await new Promise(resolve=>setImmediate(resolve));
    check(client.callSync('legacy:storage/base/normalizers.mjs#normalizeLimit',[12n]),12);check(settlements,1);
  });
  await scenario('MR.LC.stream-size-and-lifetime',async()=>{
    const bytes=Buffer.alloc(5*1024*1024,97),files=projections.namespace('storage/base/fs-io.mjs');
    for(let index=0;index<2;index++){bytes[bytes.length-1]=index;check(await files.sha256Hex(bytes),sha(bytes))}
    const text='序\ud800😀\udfff';const raw=encodeValue([text]);
    const child=spawn(executable,['memo-api'],{cwd:workspace,env:process.env,windowsHide:true,stdio:['pipe','pipe','pipe']});
    const output=[],errors=[];child.stdout.on('data',bytes=>output.push(bytes));child.stderr.on('data',bytes=>errors.push(bytes));
    const joined=new Promise((resolve,reject)=>{child.once('error',reject);child.once('close',(code,signal)=>resolve({code,signal}))});
    const payload=Buffer.from(JSON.stringify({schemaVersion:1,kind:'call',requestId:'chunked',workspace,operation:'legacy:storage/base/normalizers.mjs#normalizeSpaceName',arguments:raw}));
    const header=Buffer.alloc(8);header.writeBigUInt64BE(BigInt(payload.length));const frame=Buffer.concat([header,payload]);
    for(let offset=0;offset<frame.length;offset++){await new Promise((resolve,reject)=>child.stdin.write(frame.subarray(offset,offset+1),error=>error?reject(error):resolve()))}
    child.stdin.end();check(await joined,{code:0,signal:null});check(Buffer.concat(errors).length,0);
    const response=Buffer.concat(output);check(Number(response.readBigUInt64BE()),response.length-8);
    const decoded=JSON.parse(response.subarray(8));check(decoded.ok,true);check(decodeValue(decoded.result),(await module('storage/base/normalizers.mjs')).normalizeSpaceName(text));
  });
  await scenario('MR.LC.session-disposal-cache-isolation',async()=>{
    const second=new NativeMemoClient({executable,cwd:workspace});
    try{
      const initial=second.callSync('legacy:storage/events/events-read.mjs#memoEventsCacheStats');check([initial.hits,initial.misses,initial.size],[0,0,0]);
      const ready=deferred(),pending=second.call('legacy:storage/base/lock.mjs#withMemoStorageLock',[{workspaceRoot:workspace},async()=>{ready.resolve();return new Promise(()=>{})}]);
      const rejected=rejects(pending,{name:'AbortError'});await ready.promise;await second.dispose();await rejected;
      check(await query.listMemoEvents(workspace,{storage:'file'}).then(rows=>rows.length),1);
      check(fs.existsSync(path.join(workspace,'.aios/memo/.locks/canonical-events.lock')),false);
    }finally{await second.dispose()}
  });
  await scenario('MR.LC.spawn-error-recovery',async()=>{
    for(const options of [{executable:path.join(workspace,'absent.exe'),cwd:workspace},{executable,cwd:path.join(workspace,'absent-cwd')}]){
      const broken=new NativeMemoClient(options);try{await rejects(broken.call('legacy:storage/base/normalizers.mjs#normalizeLimit',[12n]),/ENOENT|spawn/u)}finally{await broken.dispose()}
    }
    check(await client.call('legacy:storage/base/normalizers.mjs#normalizeLimit',[12n]),12);
  });
}finally{await client.dispose();fs.rmSync(workspace,{recursive:true,force:true})}
console.log(JSON.stringify({status:'PASS',assertions,scenarios,source:frozen,binarySHA256:sha(fs.readFileSync(executable)),platform:process.platform,actualPublicProcesses:true,canonicalReceipt:false}));
