// Controls operate on actual calibrated Node records and owned scratch facts only.
import assert from 'node:assert/strict';
import fs from 'node:fs';
import path from 'node:path';
import { bind,load,hash,uniqueRecord,relativeFile,validateActiveInputs,activeCheckerFiles } from './verification/files.mjs';
import { assess,steps,expectedExits } from './verification/contract.mjs';
import { parseGoList } from './verification/closure.mjs';
import { assertFreshBuild,validateProofProjection } from './verification/build.mjs';
import { validateContextStability } from './verification/admission.mjs';
import { freshOwned,cleanupOwned } from './fixture/owned.mjs';

export async function controlFixtures(calibration,built){const observations=[];const observe=(id,body)=>{body();observations.push({id,status:'PASS_CONTROL_ONLY_NOT_NATIVE'});};
 const cwd=calibration.records[0].cwd;
 observe('fixed-json-description-matches-code-not-an-override',()=>{const description=load(new URL('./fixture/scenario.json',import.meta.url));assert.deepEqual(description.steps,steps);assert.deepEqual(description.expectedExits,expectedExits);});
 for(let i=0;i<4;i++)observe(`actual-node-positive-${i}`,()=>assert.equal(assess(i,calibration.records[i],calibration.records[i].configSnapshot,cwd).exitCode,0));
 const altered=(i,change)=>{const r=structuredClone(calibration.records[i]);change(r);return assess(i,r,r.configSnapshot,cwd);};
 observe('wrong-public-exit',()=>assert.equal(altered(3,r=>{r.exitCode=0;}).exitCode,1));
 observe('missing-public-command-not-special-cased',()=>assert.equal(altered(0,r=>{r.exitCode=1;r.stdoutBase64='';r.stderrBase64=Buffer.from('Native CLI command not implemented: judgment\n').toString('base64');}).exitCode,1));
 observe('stderr-disagreement',()=>assert.equal(altered(0,r=>{r.stderrBase64=Buffer.from('unexpected').toString('base64');}).exitCode,1));
 observe('status-created-config',()=>assert.equal(altered(0,r=>{r.configSnapshot.exists=true;}).exitCode,1));
 observe('stored-config-key-order',()=>assert.equal(altered(1,r=>{const o=JSON.parse(Buffer.from(r.configSnapshot.base64,'base64'));r.configSnapshot.base64=Buffer.from(JSON.stringify({vendors:o.vendors,schemaVersion:o.schemaVersion},null,2)+'\n').toString('base64');}).exitCode,1));
 observe('ask-mutated-config',()=>assert.equal(altered(3,r=>{r.configSnapshot.base64=Buffer.from('{}\n').toString('base64');}).exitCode,1));
 observe('stdout-json-key-order',()=>assert.equal(altered(0,r=>{const o=JSON.parse(Buffer.from(r.stdoutBase64,'base64'));r.stdoutBase64=Buffer.from(JSON.stringify(Object.fromEntries(Object.entries(o).reverse()),null,2)+'\n').toString('base64');}).exitCode,1));
 observe('wrong-caller-cwd-config',()=>assert.equal(altered(2,r=>{const o=JSON.parse(Buffer.from(r.stdoutBase64,'base64'));o.path=path.join(path.dirname(cwd),'workspace/config/judgment.json');r.stdoutBase64=Buffer.from(JSON.stringify(o,null,2)+'\n').toString('base64');}).exitCode,1));
 observe('invalid-utf8',()=>assert.equal(altered(0,r=>{r.stdoutBase64=Buffer.from([255]).toString('base64');}).exitCode,1));
 for(const [id,change]of [['timeout',r=>{r.timedOut=true;}],['unjoined',r=>{r.joined=false;}],['spawn-error',r=>{r.infrastructureError={code:'ENOENT'};}]])observe(id,()=>assert.equal(altered(0,change).exitCode,2));
 observe('compiled-json-list-parser',()=>{assert.equal(parseGoList('{"x":"}\\\"{"}\n{"y":2}').length,2);for(const bad of ['{"x":','null','[]','{}garbage'])assert.throws(()=>parseGoList(bad));});
 observe('actual-proof-pointer-consistency',()=>validateProofProjection({...built.proof,proof:path.basename(built.immutableProof.path)},built.proof));
 observe('proof-pointer-drift-rejected',()=>assert.throws(()=>validateProofProjection({...built.proof,proof:path.basename(built.immutableProof.path),observedAt:'synthetic-mutated'},built.proof)));
 observe('actual-executing-checker-files-bound',()=>validateActiveInputs(activeCheckerFiles().map(bind),activeCheckerFiles()));
 observe('executing-copy-not-old-draft-bindings',()=>assert.throws(()=>validateActiveInputs([],activeCheckerFiles())));
 if(built.staleInputs.length)observe('actual-stale-build-rejected-before-execution',()=>assert.throws(()=>assertFreshBuild(built)));
 observe('stale-source-fact-rejected-control-only',()=>assert.throws(()=>assertFreshBuild({...built,staleInputs:[{path:built.inputs[0].path,matchesBuild:false}]})));
 const owned=freshOwned();let cleanup;
 try{
  observe('no-node-path-or-provider-credentials',()=>{assert.deepEqual(fs.readdirSync(owned.environment.PATH),[]);assert.ok(!('NODE_OPTIONS'in owned.environment));assert.ok(!('TYPESAFE_API_KEY'in owned.environment));});
  observe('path-traversal-rejected',()=>assert.throws(()=>relativeFile(owned.directory,'../escape')));
  const a=path.join(owned.directory,'fact-a'),b=path.join(owned.directory,'fact-b');fs.writeFileSync(a,'one',{flag:'wx'});fs.writeFileSync(b,'two',{flag:'wx'});
  const before={bindings:[bind(a)],stageContextReceiptRef:null};
  observe('real-bound-fact-stable',()=>validateContextStability(before,structuredClone(before)));
  observe('real-bound-file-hash-drift',()=>assert.throws(()=>validateContextStability(before,{bindings:[{path:a,sha256:bind(b).sha256}],stageContextReceiptRef:null})));
  observe('receipt-context-drift-rejected',()=>assert.throws(()=>validateContextStability(before,{bindings:before.bindings,stageContextReceiptRef:'receipt:synthetic-control-only'})));
  observe('exclusive-report-file',()=>{assert.throws(()=>fs.writeFileSync(a,'replace',{flag:'wx'}),{code:'EEXIST'});assert.equal(hash(fs.readFileSync(a)),hash('one'));});
 }finally{cleanup=await cleanupOwned(owned);}
 assert.equal(cleanup.removed,true);
 const result={schemaVersion:1,kind:'learning-native.closed-checker-controls.v1',observations,cleanup,actualGoExecuted:false,receiptRef:null,
  valid:true,claim:'ASSERTION_AND_ADMISSION_CONTROLS_ONLY_NO_SYNTHETIC_GO_BUSINESS'};
 return {...result,report:uniqueRecord('controls',result)};
}
