import assert from 'node:assert/strict';
import fs from 'node:fs';
import { bind,verifyBindings,uniqueRecord,root } from '../verification/files.mjs';
import { assess,steps } from '../verification/contract.mjs';
import { freshOwned,configSnapshot,verifyCopies,cleanupOwned,nodePublicCommand } from '../fixture/owned.mjs';
import { runNodeStep } from '../fixture/capture.mjs';

export async function calibrateNodePublic(){const owned=freshOwned(),records=[],assessments=[],source=new Map();let cleanup,error;
 const node=bind(nodePublicCommand().executable);
 try{for(let index=0;index<steps.length;index++){
   const run=await runNodeStep(owned,index);run.configSnapshot=configSnapshot(owned);records.push(run);
   assert.ok(run.guardAudit,'Node guard audit missing; raw capture retained');
   assert.deepEqual(run.guardAudit.attempts,[],'Node oracle attempted prohibited outbound/process/write');
   for(const input of run.guardAudit.loaded){const actual=bind(input.path);assert.equal(actual.sha256,input.sha256,'loaded Node module drift');source.set(input.path,actual);}
   const result=assess(index,run,run.configSnapshot,owned.cwd);assessments.push(result);assert.equal(result.exitCode,0,result.message||result.classification);
  }
  verifyCopies(owned);verifyBindings([...source.values()]);assert.equal(bind(node.path).sha256,node.sha256);
 }catch(e){error={name:e.name,message:e.message};}
 finally{cleanup=await cleanupOwned(owned);}
 const result={schemaVersion:1,kind:'learning-native.actual-node-public-calibration.v1',root,observedAt:new Date().toISOString(),
  valid:!error&&cleanup.removed,records,assessments,nodeExecutable:node,loadedSourceBindings:[...source.values()].sort((a,b)=>a.path.localeCompare(b.path)),
  cleanup,error:error||null,actualNodePublicRoute:true,actualGoExecuted:false,networkAttempts:records.flatMap(r=>r.guardAudit?.attempts||[]),
  nativeLearningPass:false,receiptRef:null,claim:'REFERENCE_CALIBRATION_ONLY_NOT_NATIVE_EXECUTION'};
 const report=uniqueRecord('node-calibration',result);if(!result.valid)throw Object.assign(Error('Node public calibration failed'),{report});return {...result,report};
}
