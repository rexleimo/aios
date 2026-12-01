// Execute exact copied Node business source against in-memory ports only.
import assert from 'node:assert/strict';
import { fileURLToPath } from 'node:url';
import fs from 'node:fs';
import path from 'node:path';
import { artifact,sha,immutableInputs } from './debug-native-test-records.mjs';
import { memoryOracle,sourceManifest,exactSource } from './debug-native-test-source-oracle.mjs';
import { catalog,inventory,log1,log2 } from './debug-native-test-cases.mjs';
import { checkObservation,checkHttp,plain,at } from './debug-native-test-assertions.mjs';

function seeds(entries) {return (entries||[]).map(item=>({file:item.file,text:item.text??(item.rows?item.rows.map(row=>JSON.stringify(row)).join('\n')+'\n':JSON.stringify(item.value,null,2))}));}
const observations=[],transforms=new Map(),before=sourceManifest(),immutable=immutableInputs();
async function observe(id,fn) {try{const detail=await fn();observations.push({id,status:'PASS_SOURCE_FIXTURE',detail});}catch(error){observations.push({id,status:'FAIL_SOURCE_FIXTURE',error:error.stack});}}
for(const entry of catalog.filter(item=>['tool','http','store'].includes(item.seam))) {
  await observe(entry.id,async()=>{
    const oracle=memoryOracle({...entry,seed:seeds(entry.seed)});
    for(const item of oracle.transforms)transforms.set(item.path,item);
    let result;
    if(entry.seam==='http'){result=await oracle.http(entry.method,entry.url,entry.body);checkHttp(result,entry,exactSource('ui.html'));result={status:result.status,headers:result.headers,body:result.body};}
    else {result=entry.seam==='tool'?await oracle.call(entry.tool,entry.args):await oracle.storeCall(entry.method,entry.args);checkObservation(result,entry.expect,oracle.input);}
    for(const key of entry.absent||[])assert.equal(at(plain(result),key),undefined,key);
    if(entry.expectedFile){const file=path.resolve(oracle.input(entry.expectedFile.file));assert.equal(oracle.files.get(file),entry.expectedFile.text);}
    if(entry.expectedStateCount!==undefined)assert.equal(oracle.state().length,entry.expectedStateCount);
    if(entry.expectedCaptureCount!==undefined)assert.equal(oracle.captures.length,entry.expectedCaptureCount);
    for(const step of entry.after||[]){const actual=await oracle.storeCall(step.method,step.args);checkObservation(actual,step.expect,oracle.input);}
    return {observation:plain(result),state:oracle.state(),capturedCommands:oracle.captures,timers:[...oracle.timers.values()].map(timer=>({delay:timer.delay,due:timer.due})),publicRuntime:'NOT_RUN'};
  });
}
await observe('CONTRACT-tools',()=>{
  const oracle=memoryOracle();const frozen=JSON.parse(fs.readFileSync('.aios/planning/go-native/debug-native-design-contract.json','utf8'));
  assert.deepEqual(plain(oracle.definitions),frozen.mcpTools);return {count:oracle.definitions.length};
});
await observe('STORE-debounce-clock',async()=>{
  const oracle=memoryOracle();const entry={...log1,trace:{traceId:'clock',spanId:'root'}};
  checkObservation(await oracle.storeCall('writeLog',[entry]),{equals:{}});
  assert.equal(oracle.timers.size,1);await oracle.advance(199);assert.equal((await oracle.storeCall('getTrace',['clock'])).returned,null);
  await oracle.storeCall('writeLog',[{...entry,id:'late',timestamp:30,level:'fatal',tags:{raw:'last'}}]);
  await oracle.advance(199);assert.equal((await oracle.storeCall('getTrace',['clock'])).returned,null);
  await oracle.advance(1);const trace=(await oracle.storeCall('getTrace',['clock'])).returned;
  assert.equal(trace.duration,20);assert.equal(trace.rootSpan.message,log1.message);assert.equal(trace.rootSpan.level,'fatal');assert.equal(trace.tags.raw,'last');assert.equal(trace.spanCount,1);
  return {trace:plain(trace),remainingTimers:oracle.timers.size};
});
await observe('STORE-localdate',async()=>{
  const oracle=memoryOracle({timeZone:'Pacific/Honolulu'});await oracle.advance(-3*60*60*1000);
  await oracle.storeCall('writeLog',[log1]);await oracle.storeCall('recordEvent',[{message:'local'}]);
  assert.ok(oracle.state().some(item=>item.file==='logs/2026-10-31.jsonl'));
  assert.ok(oracle.state().some(item=>item.file==='events/2026-10-31.jsonl'));return oracle.state();
});
await observe('STORE-bounds-before-filter',async()=>{
  const rows=Array.from({length:6},(_,index)=>({...log1,id:String(index),message:index===5?'needle':'other'}));
  const oracle=memoryOracle({seed:[{file:'logs/new.jsonl',text:rows.map(row=>JSON.stringify(row)).join('\n')+'\n'}]});
  checkObservation(await oracle.storeCall('searchLogs',[{keyword:'needle',limit:1}]),{equals:{returned:[]}});
  checkObservation(await oracle.storeCall('searchLogs',[{keyword:'needle',limit:1,since:1}]),{paths:{'returned.0.id':'5'}});return {withoutSince:[],withSince:'5',candidateBounds:[5,10]};
});
await observe('STORE-best-effort-flush',async()=>{
  const oracle=memoryOracle({faults:[{op:'writeFile',file:'traces/t.json',code:'EACCES'}]});
  await oracle.storeCall('writeLog',[log2]);checkObservation(await oracle.storeCall('flushPendingTraces',[]),{equals:{}});
  assert.equal(oracle.timers.size,0);assert.equal((await oracle.storeCall('getTrace',['t'])).returned,null);return {flushResolved:true,timers:0,trace:null};
});
await observe('SSE-memory-order',async()=>{
  const oracle=memoryOracle();const first=await oracle.http('GET','/api/events');const second=await oracle.http('GET','/api/events');
  assert.equal(first.status,200);assert.equal(first.body,'');assert.equal(first.response.ended,false);
  assert.deepEqual(plain(first.headers),{'Content-Type':'text/event-stream','Cache-Control':'no-cache',Connection:'keep-alive'});
  const originalWrite=first.response.write;first.response.write=function(text){assert.ok(oracle.state().some(item=>item.text.includes('"id":"l1"')));originalWrite.call(this,text);};
  await oracle.http('POST','/api/logs/single',log1);assert.equal(first.response.chunks.join(''),`data: ${JSON.stringify(log1)}\n\n`);
  first.request.emit('close');await oracle.http('POST','/api/logs/single',log2);
  assert.equal(first.response.chunks.length,1);assert.equal(second.response.chunks.length,2);return {appendBeforeFrame:true,disconnectedSubscriberFrames:1,remainingSubscriberFrames:2};
});
await observe('CLEANUP-inert-discovery',async()=>{
  const oracle=memoryOracle({discoveryStdout:'  '+String.raw`V:/synthetic-debug-workspace/a.ts`+'\n'});
  oracle.seed('@WORKSPACE@/a.ts','keep\nDH:s-long\n');
  const result=await oracle.storeCall('cleanupInstruments',['s','@WORKSPACE@',false]);
  checkObservation(result,{paths:{'returned.linesRemoved':1,'returned.filesScanned':1}});
  assert.equal(oracle.captures.length,1);assert.equal(oracle.captures[0].executed,false);return {result:plain(result),capture:oracle.captures[0],limitation:'Captured legacy string only, never shell or grep evaluation. Safe Go argv assertions remain NOT_RUN.'};
});
await observe('STORE-json-bytes',async()=>{
  const oracle=memoryOracle();const raw={id:'ordered',timestamp:0,level:'info',message:'<>&\ud800',raw:JSON.parse('{"2":"two","1":"one","z":null,"empty":"","no":false,"zero":-0}')};
  await oracle.storeCall('writeLog',[raw]);
  const file=oracle.state().find(item=>item.file.startsWith('logs/'));
  assert.equal(file.text,'{"id":"ordered","timestamp":0,"level":"info","message":"<>&\\ud800","raw":{"1":"one","2":"two","z":null,"empty":"","no":false,"zero":0}}\n');
  return {file,claim:'Exact Node source encoding expectation; Go byte parity NOT_RUN'};
});
const after=sourceManifest();const drift=before.filter((item,index)=>item.sha256!==after[index].sha256).map(item=>item.path);
const immutableMismatch=immutable.filter(item=>item.sha256!==item.actualSha256||sha(fs.readFileSync(item.path))!==item.sha256).map(item=>item.path);
const failures=observations.filter(item=>item.status!=='PASS_SOURCE_FIXTURE');
artifact('debug-native-test-inventory.json',inventory());
const result={schemaVersion:1,kind:'debug-native.source-fixtures.v1',observedAt:new Date().toISOString(),node:process.version,platform:process.platform,sourceManifest:before,sourceManifestSha256:sha(JSON.stringify(before)),transforms:[...transforms.values()],observations,failures:failures.map(item=>item.id),sourceDrift:drift,immutableMismatch,runtimeAcceptance:'NOT_RUN',original27Observations:'IMMUTABLE_NOT_RERUN',resources:{realFilesystemFixtureWrites:0,realSockets:0,discoveryProcesses:0},checkerSha256:sha(fs.readFileSync(fileURLToPath(import.meta.url))),valid:failures.length===0&&drift.length===0&&immutableMismatch.length===0};
const oldPath='.aios/planning/go-native/debug-native-test-pure-observations.json';
if(fs.existsSync(oldPath)) {
  const attemptsPath='.aios/planning/go-native/debug-native-test-pure-attempts.json';
  const attempts=fs.existsSync(attemptsPath)?JSON.parse(fs.readFileSync(attemptsPath,'utf8')):[];
  attempts.push({sha256:sha(fs.readFileSync(oldPath)),record:JSON.parse(fs.readFileSync(oldPath,'utf8')),correction:'Fixture workspace placeholder substitution corrected in seed data; public expectations retained.'});
  artifact('debug-native-test-pure-attempts.json',attempts);
}
artifact('debug-native-test-pure-observations.json',result);
console.log(JSON.stringify({valid:result.valid,observations:observations.length,failures:failures.map(item=>({id:item.id,error:item.error})),sourceDrift:drift,immutableMismatch,runtimeAcceptance:result.runtimeAcceptance}));
if(!result.valid)process.exitCode=1;
