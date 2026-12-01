import assert from 'node:assert/strict';
import crypto from 'node:crypto';
import fs from 'node:fs';
import path from 'node:path';
import { fileURLToPath } from 'node:url';
import { bind,changes,draftRoot,filesUnder,nativeBindings,planning,root,sha,writeExclusive } from '../../support/bindings.mjs';
import { isolatedEnv,runOwned } from '../../support/process.mjs';
import { admitCurrentRoot,copyAdmittedRoot } from './artifact.mjs';
import { publicOutcome } from './outcome.mjs';
import { protectedHistory } from './history.mjs';

// Stable parent-only command: no argument, phase, payload, binary or expectation override.
assert.equal(process.argv.length,2);
const runId=crypto.randomUUID(),prefix='gateway-native-public-run-'+runId;
const snapshot=()=>({native:nativeBindings(),tests:filesUnder(draftRoot).map(bind),modules:[...filesUnder(path.join(root,'rex-harness/src')),...filesUnder(path.join(root,'mcp-server/src')),...['package.json','package-lock.json','mcp-server/package.json','mcp-server/package-lock.json'].filter(file=>fs.existsSync(path.join(root,file))).map(file=>path.join(root,file))].map(bind)});
const record={schemaVersion:1,runId,beganAt:new Date().toISOString(),activationId:'ce95b89d-191c-4c54-864e-b48a32df487c',checker:bind(fileURLToPath(import.meta.url)),scope:'PUB-dry-run-json positive slice only; no full500 or foreground acceptance',result:'INFRA',reason:null,receiptRef:null,commands:[]};
let sandbox,before;
try{
  before=snapshot();record.before=before;record.history=protectedHistory();record.admission=admitCurrentRoot();
  sandbox=fs.mkdtempSync('C:/Users/Administrator/AppData/Local/Temp/opencode/gateway-native-public-');
  const binary=copyAdmittedRoot(record.admission,sandbox),trace=path.join(sandbox,'process.jsonl');
  record.binary={path:binary,sha256:sha(fs.readFileSync(binary))};
  const go=record.admission.sdk.find(item=>path.basename(item.path)==='go.exe').path;
  const metadata=await runOwned(go,['version','-m',binary],{cwd:sandbox,env:{...isolatedEnv(sandbox),GOROOT:record.admission.environment.GOROOT,GOTOOLCHAIN:'local',GOWORK:'off',GOPROXY:'off',GOSUMDB:'off'},timeoutMs:15000});
  record.commands.push(metadata);assert(metadata.joined&&!metadata.timedOut&&!metadata.spawnError);assert.equal(metadata.exitCode,0);assert.match(metadata.stdout.split(/\r?\n/u)[0],/:\s+go1\.25\.0$/u);
  const contextFile=path.join(sandbox,'context.json');fs.writeFileSync(contextFile,JSON.stringify({binary,binarySha256:record.binary.sha256,sandbox,trace}),{flag:'wx'});
  const command=[process.execPath,'--test','--test-concurrency=1',path.join(draftRoot,'public/command.test.mjs')];
  const result=await runOwned(command[0],command.slice(1),{cwd:root,env:{...isolatedEnv(sandbox),AIOS_GATEWAY_TEST_CONTEXT:contextFile},timeoutMs:30000});record.commands.push(result);
  record.trace=fs.existsSync(trace)?fs.readFileSync(trace,'utf8').trim().split('\n').filter(Boolean).map(line=>JSON.parse(line)):[];
  assert.equal(record.trace.length,1);assert.equal(record.trace[0].executable,binary);assert.equal(record.trace[0].executableHash,record.binary.sha256);assert.deepEqual(record.trace[0].argv,['cli','model-router','gateway','--dry-run','--json']);assert.equal(record.trace[0].cwd,path.join(sandbox,'workspace'));
  record.workspaceAfter=fs.existsSync(path.join(sandbox,'workspace'))?fs.readdirSync(path.join(sandbox,'workspace')):null;assert(Array.isArray(record.workspaceAfter));
  Object.assign(record,publicOutcome(result,record.trace,record.workspaceAfter));
}catch(error){record.result='INFRA';record.reason=error.message;}
finally{
  try{
    record.after=snapshot();if(before){record.drift=Object.fromEntries(Object.keys(before).map(key=>[key,changes(before[key],record.after[key])]));assert(Object.values(record.drift).every(items=>items.length===0),'Source/test/module drift during capture');}
    if(record.admission){record.admissionAfter=admitCurrentRoot();assert.deepEqual(record.admissionAfter,record.admission);}
    if(record.history)assert.deepEqual(protectedHistory(),record.history);
    if(record.binary)assert.equal(sha(fs.readFileSync(record.binary.path)),record.binary.sha256);
  }catch(error){record.result='INFRA';record.reason='Capture drift: '+error.message;}
  if(sandbox){try{fs.rmSync(sandbox,{recursive:true,force:true});assert(!fs.existsSync(sandbox));record.cleanup={path:sandbox,removed:true,ownership:'Only uniquely created sandbox; exact owned Windows Job joins all descendants'};}catch(error){record.result='INFRA';record.reason='Owned cleanup failed: '+error.message;}}
  else record.cleanup={status:'NOT_CREATED'};
  record.finishedAt=new Date().toISOString();const output=writeExclusive(path.join(planning,prefix+'.json'),record);
  const manifest=writeExclusive(path.join(planning,prefix+'-manifest.json'),{schemaVersion:1,runId,outputs:[output],checker:record.checker,result:record.result,receiptRef:null});
  console.log(JSON.stringify({result:record.result,reason:record.reason,output,manifest,receiptRef:null}));process.exitCode=record.result==='GREEN'?0:record.result==='RED'?1:2;
}
