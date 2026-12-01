// Closed future receipt entry. No CLI knobs. Current session does not execute it.
import fs from 'node:fs';
import path from 'node:path';
import crypto from 'node:crypto';

const root=process.cwd(),prefix='.aios/planning/go-native/execution-native-permanent-';
process.exitCode=2;
let record={schemaVersion:1,kind:'closed-public-native-observation',observedAt:new Date().toISOString(),
  receiptRef:null,typedTestability:null,scope:'one fixed real public single-turn scenario; all 22/66 remain REQUIRED_NOT_RUN',
  actualNativeExecuted:false,exitCode:2,infrastructure:[]},owned=null,io=null,inputs=null;
try {
  if(process.argv.length!==2)throw new Error('closed checker accepts no arguments');
  io=await import('./execution-native-permanent-io.mjs');
  const api=await import('./execution-native-permanent-inputs.mjs');
  const {stage}=await import('./execution-native-permanent-fixture.mjs');
  const scenario=await import('./execution-native-permanent-scenario.mjs');
  const freeze=io.json(prefix+'freeze.json'),admission=io.json(prefix+'parent-admission.json');
  record.authorizationBefore=[io.observe(prefix+'freeze.json'),io.observe(prefix+'parent-admission.json')];
  if(admission.schemaVersion!==1||admission.kind!=='execution-public-checker-admission'||admission.permanentTestsAdmitted!==true||admission.executionAuthorized!==true||
    admission.activationId!=='6af82e49-49ea-48de-9809-115dbe3f10a7'||admission.stageId!=='decide-testability'||admission.freezeSHA256!==io.observe(prefix+'freeze.json').sha256)throw new Error('parent permanent/current-stage execution admission required');
  if(io.verifyEntries([...freeze.code,...freeze.history,freeze.contract,freeze.controls,...freeze.rawControlRecords]).length)throw new Error('checker/fixture/control/history freeze changed');
  inputs=api.currentInputs();record.inputsBefore=inputs;
  if(inputs.failures.length)throw new Error(inputs.failures.join('; '));
  if(admission.immutableBuildProofSHA256!==inputs.immutable.sha256||admission.nativeBinarySHA256!==inputs.runtime[0].sha256||
    admission.moduleInventorySHA256!==inputs.seals.module||admission.sdkInventorySHA256!==inputs.seals.SDK||
    admission.runtimeInventorySHA256!==inputs.seals.runtime||admission.sourceClosureSHA256!==inputs.seals.production||admission.authInventorySHA256!==inputs.seals.auth)throw new Error('parent production cohort admission mismatch');
  const names=['io','inputs','ownership','fixture','scenario','checker'];
  const permanent='packages/aios-native/cmd/aios-native/cli/engineering/execution/tests/';
  for(const name of names){const from=io.observe(prefix+name+'.mjs'),to=io.observe(permanent+'execution-native-permanent-'+name+'.mjs');if(from.sha256!==to.sha256)throw new Error('permanent public seam differs: '+name);record.authorizationBefore.push(to);}
  owned=io.own();const fixture=stage(owned),copy=api.copyRuntime(inputs,owned);
  record.fixtureInputs=io.filesUnder(owned.directory);record.runtimeCopy=copy;
  record.environment=fixture.env;record.actualNativeExecuted=true;
  const actual=await scenario.exercisePublic(copy.binary,fixture,owned);record.actual=actual;
  record.violations=scenario.assertScenario(actual,fixture,owned);record.exitCode=scenario.classify(actual,record.violations);
  const after=api.currentInputs();record.inputsAfter=after;
  const drift=[...api.compareInputs(inputs,after),...io.verifyEntries([...freeze.history,...record.authorizationBefore,freeze.contract,freeze.controls,...freeze.rawControlRecords]).map(x=>'held/auth input changed: '+x.path)];if(drift.length){record.infrastructure.push(...drift);record.exitCode=2;}
  record.authorizationAfter=record.authorizationBefore.map(item=>io.observe(item.path));
  record.runtimeCopyAfter=inputs.runtime.map(item=>io.observe(path.join(copy.install,item.path)));
  for(let i=0;i<inputs.runtime.length;i++)if(record.runtimeCopyAfter[i].sha256!==inputs.runtime[i].sha256)throw new Error('copied native runtime changed during scenario');
  const expectedRuntime=new Set(record.runtimeCopyAfter.map(item=>item.path));
  const unexpectedRuntime=io.filesUnder(copy.install).filter(item=>!expectedRuntime.has(path.resolve(root,item.path)));
  if(unexpectedRuntime.length){record.actual.forbiddenEffects.push(...unexpectedRuntime);record.violations=scenario.assertScenario(record.actual,fixture,owned);if(record.exitCode!==2)record.exitCode=scenario.classify(record.actual,record.violations);}
  record.rawOwnedFiles=io.filesUnder(owned.directory);
} catch(error){record.infrastructure.push(error.message);record.exitCode=2;}
finally {
  if(inputs&&!record.inputsAfter&&io){try{const api=await import('./execution-native-permanent-inputs.mjs');record.inputsAfter=api.currentInputs();record.infrastructure.push(...api.compareInputs(inputs,record.inputsAfter));}catch(error){record.infrastructure.push('after-input guard: '+error.message);}record.exitCode=2;}
  if(owned&&io){try{
    record.rawCaptures={};for(const file of ['native.stdout.bin','native.stderr.bin','client.stdin.bin','client.stdout.bin']){const target=path.join(owned.directory,file);if(fs.existsSync(target))record.rawCaptures[file]=fs.readFileSync(target).toString('base64');}
    record.rawOwnedFiles??=io.filesUnder(owned.directory);
    if(record.actualNativeExecuted&&record.actual?.cleanupSafe!==true)throw new Error('owned-resource join proof absent; preserve owned Temp, no replay');
    record.ownedTempRemoved=io.removeOwned(owned);
  }catch(error){record.infrastructure.push('cleanup: '+error.message);record.ownedTempRemoved=false;record.ownedResidue=owned.directory;record.exitCode=2;}}
  record.classification=record.exitCode===0?'REAL_NATIVE_POSITIVE_OBSERVED':record.exitCode===1?'REAL_PUBLIC_BEHAVIOR_FAILURE':'INFRASTRUCTURE_OR_ADMISSION_NOT_READY';
  // Builtin-only fallback records import failures as infrastructure even if helper module cannot load.
  const file=prefix+'raw-'+crypto.randomUUID()+'.json';
  try{fs.writeFileSync(path.join(root,file),JSON.stringify(record,null,2)+'\n',{flag:'wx'});
    console.log(JSON.stringify({classification:record.classification,exitCode:record.exitCode,actualNativeExecuted:record.actualNativeExecuted,record:file,receiptRef:null}));
    process.exitCode=record.exitCode;
  }catch(error){console.error('Infrastructure: exclusive raw evidence write failed: '+error.message);process.exitCode=2;}
}
