// Closed entry. No caller-supplied binary, phase, payload, expected result or env override.
import fs from 'node:fs';
import path from 'node:path';
import { fileURLToPath } from 'node:url';
import assert from 'node:assert/strict';
import { root,planning,inputManifestFile,activationId,workItemKey,load,bind,verifyBindings,verifyOwnInputs,verifyHistory,uniqueRecord } from './verification/files.mjs';
import { bindExecutionAdmission,executionBindings,verifyAdmissionStable } from './verification/admission.mjs';
import { assess,assessCapabilities } from './verification/contract.mjs';
import { freshOwned,copyBundle,verifyCopies,configSnapshot,cleanupOwned } from './fixture/owned.mjs';
import { runNativeStep,runCapabilities } from './fixture/capture.mjs';

export async function checkActualPublic(){const record={schemaVersion:1,kind:'learning-native.closed-public-run.v1',activationId,workItemKey,stageId:'decide-testability',
 startedAt:new Date().toISOString(),classification:'NOT_RUN_PARENT_CAPTURE_REQUIRED',exitCode:2,commands:[],actualGoExecuted:false,
 fullAcceptance:'192_SCENARIOS_641_EXPORT_DECLARATIONS_REQUIRED_NOT_RUN',receiptRef:null,testabilityDecision:null,cleanup:{created:false,removed:true}};
 let owned,ownInputs,history,bound;
 try{
  assert.equal(process.argv.length,2,'closed checker accepts no arguments');assert.equal(path.resolve(process.cwd()),root,'fixed ROOT cwd required');
  ownInputs=verifyOwnInputs();history=load(path.join(planning,'learning-native-public-history-freeze.json'));verifyHistory(history);
  const calPointer=load(path.join(planning,'learning-native-public-calibration.json'));assert.equal(bind(calPointer.report.path).sha256,calPointer.report.sha256);
  const calibration=load(calPointer.report.path);assert.equal(calibration.valid,true);assert.equal(calibration.actualNodePublicRoute,true);
  assert.equal(calibration.actualGoExecuted,false);assert.deepEqual(calibration.networkAttempts,[]);assert.equal(calibration.cleanup.removed,true);
  verifyBindings(calibration.loadedSourceBindings);verifyBindings([calibration.nodeExecutable]);
  for(let i=0;i<4;i++)assert.equal(assess(i,calibration.records[i],calibration.records[i].configSnapshot,calibration.records[i].cwd).exitCode,0,'independent Node public calibration drift');
  const admission=bindExecutionAdmission();bound={bindings:executionBindings(admission),stageContextReceiptRef:admission.stageContextReceiptRef};verifyBindings(bound.bindings);
  record.before={bindings:bound.bindings,stageContextReceiptRef:bound.stageContextReceiptRef,checkerInputs:bind(inputManifestFile)};
  owned=freshOwned();record.cleanup={created:true,removed:false,directory:owned.directory};copyBundle(owned,admission);record.copyBefore=verifyCopies(owned);
  assert.deepEqual(fs.readdirSync(owned.environment.PATH),[]);record.nativePathExcludesNode=true;record.fixture={cwd:owned.cwd,projectRoot:owned.environment.AIOS_PROJECT_ROOT,
   configOverride:owned.environment.AIOS_JUDGMENT_CONFIG,stateInput:owned.fixtureInputs[0],questionsInput:owned.fixtureInputs[1]};
  record.actualGoExecuted=true;const caps=await runCapabilities(owned);record.commands.push(caps);record.capabilitiesAssessment=assessCapabilities(caps,admission.manifest.value);
  if(record.capabilitiesAssessment.exitCode!==0){record.exitCode=2;record.classification=record.capabilitiesAssessment.classification;}
  else{
   record.assessments=[];
   for(let i=0;i<4;i++){const run=await runNativeStep(owned,i);run.configSnapshot=configSnapshot(owned);record.commands.push(run);
    const result=assess(i,run,run.configSnapshot,owned.cwd);record.assessments.push(result);record.exitCode=result.exitCode;record.classification=result.classification;if(result.exitCode!==0)break;}
   if(record.assessments.length===4&&record.assessments.every(r=>r.exitCode===0)){record.exitCode=0;record.classification='PUBLIC_DISABLED_JUDGMENT_VERTICAL_PASS';}
  }
 }catch(e){record.exitCode=2;record.classification=record.actualGoExecuted?'INFRASTRUCTURE':'NOT_RUN_SOURCE_BUILD_OR_PARENT_CAPTURE';record.error={name:e.name,code:e.code,message:e.message};}
 finally{
  try{if(history)verifyHistory(history);if(ownInputs)verifyOwnInputs();if(bound){verifyAdmissionStable(bound);record.after={stable:true,bindings:bound.bindings,stageContextReceiptRef:bound.stageContextReceiptRef};}
   if(owned){record.copyAfter=verifyCopies(owned);assert.deepEqual(fs.readdirSync(owned.environment.PATH),[]);}}
  catch(e){record.exitCode=2;record.classification='INFRASTRUCTURE_INPUT_OR_RECEIPT_DRIFT';record.stabilityError=e.message;}
  try{if(owned)record.cleanup={created:true,...await cleanupOwned(owned)};if(!record.cleanup.removed||record.cleanup.errors?.length){record.exitCode=2;record.classification='INFRASTRUCTURE_CLEANUP';}}
  catch(e){record.exitCode=2;record.classification='INFRASTRUCTURE_CLEANUP';record.cleanupError=e.message;}
  record.endedAt=new Date().toISOString();record.closedChecker={cwd:process.cwd(),args:process.argv.slice(1)};
  const output=uniqueRecord('run',record);console.log(JSON.stringify({classification:record.classification,exitCode:record.exitCode,actualGoExecuted:record.actualGoExecuted,
   output,cleanup:record.cleanup,fullAcceptance:record.fullAcceptance,testabilityDecision:null,receiptRef:null}));
 }
 return record.exitCode;
}
if(process.argv[1]&&path.resolve(process.argv[1])===fileURLToPath(import.meta.url)){
 try{process.exitCode=await checkActualPublic();}catch(e){console.error(JSON.stringify({classification:'INFRASTRUCTURE_REPORT_WRITE',message:e.message}));process.exitCode=2;}
}
