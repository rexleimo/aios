// Opt-in future full-runtime draft. No build or socket bind on default invocation.
import fs from 'node:fs';
import path from 'node:path';
import assert from 'node:assert/strict';
import { artifact,artifactDir,sha,json,ownedTemp,removeOwned,requireRuntimeAdmission } from '../oracle/debug-native-test-records.mjs';
import { catalog,log1,log2 } from '../oracle/debug-native-test-cases.mjs';
import { copyExactNodeOracle,sourceManifest,exactSource,dependencyManifest } from '../oracle/debug-native-test-source-oracle.mjs';
import { checkObservation,checkHttp } from '../oracle/debug-native-test-assertions.mjs';
import { assessPublic } from '../public/debug-native-test-positive.mjs';
import { wholeSourceManifest,fixturePaths,inputFor,seedReal,startPublic,httpRequest,sse,normalizeGenerated,assertPortClosed } from './debug-native-test-runtime-io.mjs';
import { lifecycleScenarios } from './debug-native-test-lifecycle.mjs';

const args=process.argv.slice(2);
if(!args.includes('--run')) {
  console.log(JSON.stringify({status:'NOT_RUN_PARENT_ADMISSION_REQUIRED',command:'node .aios/planning/go-native/debug-native-test-runtime.mjs --run --binary <absolute-candidate> --admission .aios/planning/go-native/debug-native-test-runtime-admission.json',sockets:0,children:0}));
} else {
  const value=flag=>args[args.indexOf(flag)+1];
  if(!args.includes('--binary')||!args.includes('--admission'))throw Error('explicit binary and parent admission required');
  const binary=path.resolve(value('--binary')),binaryHash=sha(fs.readFileSync(binary)),before=wholeSourceManifest();
  const oracleBefore=sourceManifest();
  const dependenciesBefore=dependencyManifest();
  requireRuntimeAdmission(path.resolve(value('--admission')),binaryHash,before.sha256,dependenciesBefore.sha256);
  const directory=ownedTemp(),children=[],observations=[];
  const record={schemaVersion:1,kind:'debug-native.full-runtime-draft-run.v1',startedAt:new Date().toISOString(),binary:{path:binary,sha256:binaryHash},source:before,oracleSources:oracleBefore,oracleDependencies:dependenciesBefore,observations,cleanup:{path:directory,removed:false},receiptRef:null,allAcceptancePassed:false};
  let ordinal=0;
  const candidate=path.join(directory,process.platform==='win32'?'aios-native.exe':'aios-native');
  const oracleDir=path.join(directory,'source-oracle');
  const commands={go:{executable:candidate,args:['debug-hub']},node:{executable:process.execPath,args:[path.join(oracleDir,'cli.mjs')]}};
  async function scenario(id,body) {
    try{const detail=await body();observations.push({id,status:detail?.status?.startsWith('NOT_RUN')?detail.status:'PASS_PUBLIC_SCENARIO',detail});}
    catch(error){observations.push({id,status:'FAIL_PUBLIC_SCENARIO',error:error.stack,rawRecord:error.rawRecord});}
  }
  async function start(kind,seeds=[],options={}) {
    const cwd=path.join(directory,`${++ordinal}-${kind}`),paths=fixturePaths(cwd);fs.mkdirSync(cwd,{recursive:true});seedReal(seeds,paths);
    const process=await startPublic(commands[kind],cwd,options);children.push(process);return {process,paths};
  }
  async function settle(process,kind) {
    if(kind==='go')assert.equal((await process.finish()).code,0);else await process.forceCleanup();
  }
  try {
    fs.copyFileSync(binary,candidate);if(process.platform!=='win32')fs.chmodSync(candidate,0o700);
    assert.equal(sha(fs.readFileSync(candidate)),binaryHash);
    record.oracleCopy=copyExactNodeOracle(oracleDir);
    await scenario('PUBLIC-positive-checker',async()=>{
      const {process}=await start('go');const definitions=json(path.join(artifactDir,'debug-native-design-contract.json')).mcpTools;
      await process.initialize();await process.rpc('tools/list');await process.rpc('tools/call',{name:'debug_hub.get_stats',arguments:{}});
      const exit=await process.finish();assert.deepEqual(assessPublic(process.frames,exit.code,definitions),{passed:true,errors:[]});await assertPortClosed(process.port);return process.rawRecord();
    });
    for(const entry of catalog.filter(item=>['tool','http'].includes(item.seam)&&item.mode==='pure-and-public-runtime')) {
      for(const kind of ['node','go'])await scenario(`${entry.id}-${kind}`,async()=>{
        const {process,paths}=await start(kind,entry.seed);let result;const startTime=Date.now();
        try {
          await process.initialize();
          if(entry.seam==='tool') {
            const reply=await process.rpc('tools/call',{name:entry.tool,arguments:inputFor(entry.args,paths)});
            assert.ok(reply.result,JSON.stringify(reply));assert.deepEqual(Object.keys(reply.result.content[0]),['type','text']);assert.equal(reply.result.content[0].type,'text');
            const domain=JSON.parse(reply.result.content[0].text);
            result=reply.result.isError?{thrown:{message:domain.error}}:{returned:domain};
            if(entry.expect.equals&&Object.hasOwn(entry.expect.equals,'returned')) {
              assert.equal(reply.result.content[0].text,JSON.stringify(inputFor(entry.expect.equals.returned,paths)));
              assert.deepEqual(Object.keys(reply.result),['content']);
            }
            if(entry.expect.throws){assert.equal(reply.result.content[0].text,JSON.stringify({error:entry.expect.throws}));assert.deepEqual(Object.keys(reply.result),['content','isError']);}
            result=normalizeGenerated(result,entry,startTime,Date.now());checkObservation(result,entry.expect,item=>inputFor(item,paths));
          } else {
            result=await httpRequest(process.port,entry.method,entry.url,inputFor(entry.body,paths));
            checkHttp({...result,headers:{'Content-Type':result.headers['content-type']}},entry,exactSource('ui.html'));
          }
          if(entry.expectedFile)assert.equal(fs.readFileSync(inputFor(entry.expectedFile.file,paths),'utf8'),entry.expectedFile.text);
          await settle(process,kind);return {result,raw:process.rawRecord()};
        } finally {await process.forceCleanup();}
      });
    }
    for(const version of ['2025-11-25','2025-06-18','2025-03-26','2024-11-05','2024-10-07','unsupported'])await scenario(`WIRE-version-${version}`,async()=>{
      const results={};for(const kind of ['node','go']){const {process}=await start(kind);try{results[kind]=(await process.initialize(version)).result;await settle(process,kind);}finally{await process.forceCleanup();}}
      assert.deepEqual(results.go,results.node);assert.equal(results.go.protocolVersion,version==='unsupported'?'2025-11-25':version);return results;
    });
    await scenario('WIRE-errors-and-framing',async()=>{
      const results={};for(const kind of ['node','go']) {
        const {process}=await start(kind);try {
          await process.initialize();const unknown=await process.rpc('unregistered');assert.deepEqual(unknown.error,{code:-32601,message:'Method not found'});
          const bad=await process.rpc('tools/call',{name:2});const missing=await process.rpc('tools/call',{name:'debug_hub.get_trace'});
          const cursor=await process.rpc('tools/list',{cursor:'ignored'});const count=process.frames.length;
          process.send('\n{broken\n{"jsonrpc":"2.0","id":null,"method":"ping"}\n');
          process.send('{"jsonrpc":"2.0","id":"split","method":"pi');process.send('ng"}\r\n');await process.until(()=>process.frames.find(frame=>frame.id==='split'),'split CRLF ping');
          await process.rpc('ping');assert.equal(process.frames.length,count+2);
          results[kind]={unknown,bad,missing,cursor,tail:process.frames.slice(count)};await settle(process,kind);
        } finally {await process.forceCleanup();}
      }
      assert.deepEqual(results.go,results.node);return results;
    });
    await scenario('HTTP-ingest-MCP-SSE-EOF-flush',async()=>{
      const {process,paths}=await start('go');let subscription;
      try {
        await process.initialize();subscription=sse(process.port);await process.rpc('ping');
        assert.equal(subscription.frames.length,0);
        const entry={...log2,trace:{traceId:'final',spanId:'root'}};
        const response=await httpRequest(process.port,'POST','/api/logs/single',entry);assert.equal(response.body,'{"success":true}');await subscription.count(1);
        assert.equal(subscription.frames[0],`data: ${JSON.stringify(entry)}\n\n`);
        const query=await process.rpc('tools/call',{name:'debug_hub.search_logs',arguments:{traceId:'final'}});assert.deepEqual(JSON.parse(query.result.content[0].text),[entry]);
        process.send('{"jsonrpc":"2.0","id":"unterminated","method":"ping"}');
        assert.equal((await process.finish()).code,0);await subscription.end();assert.ok(!process.frames.some(frame=>frame.id==='unterminated'));
        await assertPortClosed(process.port);const trace=JSON.parse(fs.readFileSync(path.join(paths.data,'traces/final.json'),'utf8'));assert.equal(trace.traceId,'final');assert.equal(trace.spanCount,1);
        return {raw:process.rawRecord(),trace,sse:subscription.frames,limitation:'Final file proves materialization on orderly stop; deterministic pending-vs-running timing remains separate actual Go clock/IO-seam acceptance.'};
      } finally {subscription?.close();await process.forceCleanup();}
    });
    await scenario('LIFE-occupied-independent-MCP',async()=>{
      const first=await start('go');let second;
      try {
        await first.process.initialize();await httpRequest(first.process.port,'POST','/api/logs/single',log1);
        second=await start('go',[],{port:first.process.port});await second.process.initialize();
        const created=await second.process.rpc('tools/call',{name:'debug_hub.start_session',arguments:{sessionId:'second',objective:'independent'}});assert.equal(JSON.parse(created.result.content[0].text).sessionId,'second');
        const secondStats=await second.process.rpc('tools/call',{name:'debug_hub.get_stats',arguments:{}});assert.equal(JSON.parse(secondStats.result.content[0].text).totalLogs,0);
        assert.ok(second.process.stderr.includes('already in use; continuing MCP on stdio'));assert.ok(second.process.stderr.includes('(existing listener)'));
        assert.equal((await second.process.finish()).code,0);
        assert.equal(JSON.parse((await httpRequest(first.process.port,'GET','/api/stats')).body).totalLogs,1);
        const firstSession=await first.process.rpc('tools/call',{name:'debug_hub.get_session',arguments:{sessionId:'second'}});assert.equal(JSON.parse(firstSession.result.content[0].text),null);
        await settle(first.process,'go');await assertPortClosed(first.process.port);return {first:first.process.rawRecord(),second:second.process.rawRecord()};
      } finally {if(second)await second.process.forceCleanup();await first.process.forceCleanup();}
    });
    await lifecycleScenarios({scenario,start,commands,directory});
    record.deferredAcceptance=catalog.filter(item=>!['tool','http'].includes(item.seam)).map(item=>({id:item.id,status:'NOT_RUN_REQUIRES_ADMITTED_NARROW_SEAM_OR_OS_CASE',note:'A related public smoke scenario does not discharge the full assertion group.'}));
  } finally {
    const cleanupFailures=[];for(const process of children)try{await process.forceCleanup();}catch(error){cleanupFailures.push(error.message);}
    record.children=children.map(process=>process.rawRecord());record.cleanup.failures=cleanupFailures;
    if(cleanupFailures.length===0)record.cleanup.removed=removeOwned(directory);
    record.sourceAfter=wholeSourceManifest();record.sourceUnchanged=record.sourceAfter.sha256===before.sha256;
    record.oracleUnchanged=sourceManifest().every((item,index)=>item.sha256===oracleBefore[index].sha256);
    record.oracleDependenciesUnchanged=dependencyManifest().sha256===dependenciesBefore.sha256;
    record.binaryUnchanged=sha(fs.readFileSync(binary))===binaryHash;record.endedAt=new Date().toISOString();
    artifact('debug-native-test-runtime-observations.json',record);
  }
  const failures=observations.filter(item=>item.status==='FAIL_PUBLIC_SCENARIO');
  console.log(JSON.stringify({scenarios:observations.length,failures:failures.map(item=>item.id),cleanup:record.cleanup,sourceUnchanged:record.sourceUnchanged,allAcceptancePassed:false,deferred:record.deferredAcceptance?.length}));
  if(failures.length||!record.cleanup.removed||!record.sourceUnchanged||!record.oracleUnchanged||!record.oracleDependenciesUnchanged||!record.binaryUnchanged)process.exitCode=1;
}
