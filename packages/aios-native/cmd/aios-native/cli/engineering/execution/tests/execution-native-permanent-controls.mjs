// Checker assertion/fixture controls only. Never starts a native binary or AIOS business code.
import fs from 'node:fs';
import path from 'node:path';
import assert from 'node:assert/strict';
import {spawn} from 'node:child_process';
import {own,removeOwned,write,exclusiveRecord,delay,hash,filesUnder} from './execution-native-permanent-io.mjs';
import {stage,prompt,reply} from './execution-native-permanent-fixture.mjs';
import {identity,awaitGone} from './execution-native-permanent-ownership.mjs';
import {assertScenario,classify,effectInventory} from './execution-native-permanent-scenario.mjs';

const owned=own(),records=[],raw={schemaVersion:1,kind:'fixture-and-assertion-controls-only',actualNativeExecuted:false,records:[]};
let child=null,joined=false,leaf=null,fixture;
try {
  fixture=stage(owned);raw.inputs=filesUnder(owned.directory);
  child=spawn(process.execPath,[path.join(owned.directory,'codex-client.mjs'),'exec','-'],{env:fixture.env,cwd:fixture.caller,windowsHide:true,stdio:['pipe','pipe','pipe']});
  let stdout='',stderr='';const startedAt=Date.now();child.on('exit',(code,signal)=>{raw.clientExit={elapsed:Date.now()-startedAt,code,signal};});child.stdout.on('data',x=>{stdout+=x;});child.stderr.on('data',x=>{stderr+=x;});
  const closed=new Promise((resolve,reject)=>{child.once('error',reject);child.once('close',code=>{joined=true;resolve(code);});});
  child.stdin.end(prompt);const until=Date.now()+10000;
  while(!fs.existsSync(path.join(owned.directory,'client.json'))&&Date.now()<until)await delay(30);
  const call=JSON.parse(fs.readFileSync(path.join(owned.directory,'client.json'),'utf8'));
  const client=await identity(call.pid);leaf=await identity(call.leafPid);
  raw.ready={call,client,leaf,elapsed:Date.now()-startedAt};
  assert.equal(client.state,'alive');assert.equal(leaf.state,'alive');
  fs.writeFileSync(path.join(owned.directory,'release.json'),JSON.stringify({nonce:owned.nonce}));
  assert.equal(await closed,0);assert.equal(stdout,reply);assert.equal(stderr,'');
  const still=await identity(leaf.pid);raw.afterClientClose={elapsed:Date.now()-startedAt,still,stdout,stderr};assert.equal(still.state,'alive');assert.equal(still.start,leaf.start);
  raw.records.push({id:'real-fake-codex-with-live-descendant',call,client,leaf,afterClientExit:still,stdout,stderr,clientWaitJoined:true});
  records.push({id:'fixed-fixture-streams-argv-stdin-cwd',status:'CONTROL_PASS'});
  records.push({id:'descendant-survives-direct-client',status:'CONTROL_PASS'});
  fs.writeFileSync(path.join(owned.directory,'stop.json'),JSON.stringify({nonce:owned.nonce}));
  const cleanup=await awaitGone(leaf,5000);assert.equal(cleanup.state,'original-gone');raw.fixtureCleanup=cleanup;
  records.push({id:'authenticated-fixture-stop-and-os-identity',status:'CONTROL_PASS'});
  const invocations=fs.readdirSync(owned.directory).filter(name=>/^invocation-/u.test(name)).map(name=>JSON.parse(fs.readFileSync(path.join(owned.directory,name),'utf8')));
  const valid={exitCode:0,stdout:reply+'\n',stderr:'',call,invocations,stdin:prompt,rawClientStdout:reply,forbiddenEffects:[],infrastructure:[],
    context:{eventsValid:true,checkpointFree:true,metricsValid:true},readerJoins:{stdout:true,stderr:true,wait:true},
    joins:{complete:true,forced:false,proofs:[{state:'original-gone'},{state:'original-gone'}]}};
  assert.deepEqual(assertScenario(valid,fixture,owned),[]);assert.equal(classify(valid,[]),0);
  records.push({id:'pure-positive-assertion-control-not-native-pass',status:'CONTROL_PASS'});
  const variants=[
    ['wrong-exit',x=>{x.exitCode=7;},1],['wrong-stdout',x=>{x.stdout='ordinary\n';},1],
    ['extra-permission',x=>{x.call.argv.push('--yolo');},1],['wrong-cwd',x=>{x.call.cwd=fixture.workspace;},1],
    ['hidden-retry',x=>{x.invocations.push({...x.invocations[0],invocationId:'second-synthetic-start'});},1],
    ['wrong-stdin-hash',x=>{x.call.stdinSHA256='0'.repeat(64);},1],['missing-user-prompt',x=>{x.stdin='foreign';x.call.stdinBytes=7;x.call.stdinSHA256=hash(x.stdin);},1],
    ['stderr-as-raw',x=>{x.rawClientStdout='diagnostic';},1],['config-write',x=>{x.forbiddenEffects=['synthetic-config'];},1],
    ['missing-context',x=>{x.context.eventsValid=false;},1],['checkpoint-write',x=>{x.context.checkpointFree=false;},1],
    ['missing-prepost',x=>{x.context.metricsValid=false;},1],['reader-not-joined',x=>{x.readerJoins.wait=false;},2],
    ['stdout-reader-not-joined',x=>{x.readerJoins.stdout=false;},2],['stderr-reader-not-joined',x=>{x.readerJoins.stderr=false;},2],
    ['cleanup-assisted',x=>{x.joins.forced=true;},2],['cleanup-unproved',x=>{x.joins.complete=false;},2],
    ['timeout',x=>{x.infrastructure.push('watchdog timeout');},2],['import-error',x=>{x.infrastructure.push('module import error');},2],
    ['compiler-error',x=>{x.infrastructure.push('Go compiler failure (control only)');},2],['sdk-error',x=>{x.infrastructure.push('SDK closure mismatch');},2],
  ];
  for(const [id,mutate,expected]of variants){const copy=structuredClone(valid);mutate(copy);const violations=assertScenario(copy,fixture,owned);assert.equal(classify(copy,violations),expected);records.push({id,status:'CONTROL_PASS',expectedCode:expected,violations});}
  const absent={...structuredClone(valid),exitCode:1,stdout:'',stderr:'Native CLI command not implemented: ctx-agent\n',call:null,joins:{complete:true,forced:false,proofs:[]}};
  assert.equal(classify(absent,assertScenario(absent,fixture,owned)),1);records.push({id:'missing-public-command-classification-only',status:'CONTROL_PASS',actualNativeExecuted:false});
  const config=path.join(fixture.workspace,'config.json');fs.writeFileSync(config,'{}');assert.equal(effectInventory(fixture).forbidden.length,1);fs.unlinkSync(config);
  records.push({id:'actual-forbidden-effect-detection',status:'CONTROL_PASS'});
  const checkpoint=path.join(fixture.workspace,'l1-checkpoints.jsonl');fs.writeFileSync(checkpoint,'');assert.equal(effectInventory(fixture).forbidden.length,0);
  fs.appendFileSync(checkpoint,'{}\n');assert.equal(effectInventory(fixture).forbidden.length,1);fs.unlinkSync(checkpoint);
  records.push({id:'empty-checkpoint-scaffold-versus-record',status:'CONTROL_PASS'});
  raw.status='CONTROLS_PASS';
} catch(error){raw.status='CONTROLS_FAILED';raw.error=error.message;throw error;}
finally {
  if(child&&!joined){child.kill();await new Promise(resolve=>child.once('close',resolve));}
  if(leaf){if(!fs.existsSync(path.join(owned.directory,'stop.json')))fs.writeFileSync(path.join(owned.directory,'stop.json'),JSON.stringify({nonce:owned.nonce}));const final=await awaitGone(leaf,5000);if(final.state!=='original-gone')throw new Error('fixture cleanup not proven; preserve owned Temp');}
  raw.results=records;raw.finalFiles=filesUnder(owned.directory);raw.ownedTempRemoved=removeOwned(owned);raw.receipts=0;raw.nativeGoCoverage=0;
  const record=exclusiveRecord('control-raw',raw);write('control-results.json',{status:raw.status,controls:records.length,record,nativeGoExecuted:false,ownedTempRemoved:raw.ownedTempRemoved,results:records});
}
console.log(JSON.stringify({status:raw.status,controls:records.length,actualNativeExecuted:false,ownedTempRemoved:raw.ownedTempRemoved}));
