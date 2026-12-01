import fs from 'node:fs';
import path from 'node:path';
import assert from 'node:assert/strict';
import { fileURLToPath } from 'node:url';
import { freshRoot } from '../fixtures/public-status/owned.mjs';
import { isolatedEnvironment } from '../fixtures/public-status/environment.mjs';
import { runOwned } from '../fixtures/public-status/process.mjs';
import { file,hash,tree,rootFrom,exclusive,errorRecord } from '../fixtures/public-status/snapshot.mjs';
import { currentArtifact,copyRuntime,productionClosure } from './current.mjs';
import { assertStatus } from './assertions.mjs';

export async function runPublicChecker(){
 const root=rootFrom(path.dirname(fileURLToPath(import.meta.url))),report={kind:'aios.workflow-native.fixed-public-native-run.v1',caseId:'WF-PUBLIC-STATUS-001',startedAt:new Date().toISOString(),status:'INFRASTRUCTURE',commands:[],receipt:null};
 let owned,binding,runtime,closure,guard,observation,exitCode=2;
 const controls='.aios/planning/go-native/workflow-native-permanent-parent-admission.json';
 function verifyControls(){for(const row of [...guard.inputs,...guard.permanentMirrors])assert.equal(file(root,row.path).sha256,row.sha256,'checker/frozen contract or permanent-admission input drift: '+row.path);}
 try{
  assert.equal(process.argv.length,2,'fixed public checker accepts no arguments');
  assert(['win32','linux'].includes(process.platform),'platform runner is not admitted');
  report.controlsBefore=file(root,controls);guard=JSON.parse(fs.readFileSync(path.join(root,controls)));verifyControls();
  const contract=JSON.parse(fs.readFileSync(new URL('../expect/status.json',import.meta.url)));
  assert.deepEqual(contract.args,['cli','plan','status','--json'],'the public status command is closed');
  report.nodeBefore={path:process.execPath,sha256:hash(fs.readFileSync(process.execPath)),version:process.version};
  const calibrated=JSON.parse(fs.readFileSync(path.join(root,contract.calibration.file)));assert.equal(file(root,contract.calibration.file).sha256,contract.calibration.sha256);assert.equal(calibrated.status,'PASS');
  assert.equal(calibrated.observation.process.stdout,contract.stdout);assert.equal(calibrated.observation.process.exitCode,contract.exitCode);assert.deepEqual(calibrated.observation.filesBefore,calibrated.observation.filesAfter);
  report.bindingBefore=binding=currentArtifact(root); // Stale EB5 refuses before any native invocation.
  owned=await freshRoot();const workspace=path.join(owned.directory,'workspace');fs.mkdirSync(workspace);
  const env=isolatedEnvironment(owned.directory,workspace);
  runtime=await copyRuntime(root,binding,owned);env.AIOS_ICU_LIBRARY_DIR=runtime.icu;env.AIOS_ROOT_DIR=runtime.directory;
  closure=await productionClosure(root,binding,owned,env,report.commands);report.currentProductionClosure=closure.before;report.SDKInputs=closure.sdkInputs;report.moduleMetadata=closure.cacheBindings;
  const metadata=await runOwned(owned,binding.sdk.path,['version','-m',runtime.binary],owned.directory,{...env,GOROOT:binding.sdk.facts.GOROOT,GOTOOLCHAIN:'local'},20000);report.commands.push(metadata);assert.equal(metadata.exitCode,0);assert.match(metadata.stdout.split(/\r?\n/)[0],/:\s+go1\.25\.0$/);
  const caps=await runOwned(owned,runtime.binary,['capabilities'],workspace,env,10000);report.commands.push(caps);assert.equal(caps.exitCode,0);const publicCaps=JSON.parse(caps.stdout);
  for(const key of ['runtime','schemaVersion','commands','services'])assert.deepEqual(publicCaps[key],binding.manifest.value[key],'actual binary capability identity '+key);
  report.nativeNodeExcludedFromPATH=fs.readdirSync(env.PATH).length===0;assert(report.nativeNodeExcludedFromPATH);
  const before=tree(owned.directory);assert.deepEqual(tree(workspace),[],'fixture workspace must be empty immediately before fixed status');
  observation=await runOwned(owned,runtime.binary,contract.args,workspace,env,20000);report.commands.push(observation);
  observation.filesBefore=before;observation.filesAfter=tree(owned.directory);report.observation=observation;
  if(observation.signal!==null)throw Object.assign(new Error('native public process signalled'),{code:'PROCESS_SIGNAL'});
  try{assertStatus(observation,contract);report.status='PASS';exitCode=0;}
  catch(error){report.status='BEHAVIOR_FAILURE';report.failure=errorRecord(error);exitCode=1;}
 }catch(error){report.status='INFRASTRUCTURE';report.infrastructure=errorRecord(error);if(error.observation)report.failedProcess=error.observation;exitCode=2;}
 finally{
  try{
   if(guard){verifyControls();assert.deepEqual(file(root,controls),report.controlsBefore);}
   if(report.nodeBefore)assert.equal(hash(fs.readFileSync(process.execPath)),report.nodeBefore.sha256);
   if(binding){report.bindingAfter=currentArtifact(root);assert.deepEqual(report.bindingAfter,binding);}
   if(closure){await closure.verify();report.closureAndSDKAfterMatched=true;}
   if(runtime){assert.equal(hash(fs.readFileSync(runtime.binary)),binding.binary.sha256);assert.equal(hash(fs.readFileSync(runtime.manifest)),binding.manifest.sha256);for(const item of runtime.dependencies){assert.equal(hash(fs.readFileSync(item.source)),item.sha256);if(item.target)assert.equal(hash(fs.readFileSync(item.target)),item.sha256);}report.runtimeAndICUAfterMatched=true;}
  }catch(error){report.status='INFRASTRUCTURE';report.postcheck=errorRecord(error);exitCode=2;}
  if(owned)try{report.cleanup=await owned.cleanup();}catch(error){report.status='INFRASTRUCTURE';report.cleanupError={...errorRecord(error),report:error.report};exitCode=2;}
  report.exitCode=exitCode;report.finishedAt=new Date().toISOString();const artifact=exclusive(root,'native-run',report);
  console.log(JSON.stringify({status:report.status,exitCode,caseId:report.caseId,artifact,cleanupRemoved:report.cleanup?.removed}));process.exitCode=exitCode;
 }
}
