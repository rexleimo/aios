import path from 'node:path';
import assert from 'node:assert/strict';
import { planning,inputManifestFile,activationId,workItemKey,load,bind,equalFacts,verifyBindings } from './files.mjs';
import { inspectRootBuild,assertFreshBuild } from './build.mjs';
import { validateClosure } from './closure.mjs';

const uuid='[a-f0-9]{8}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{12}';
function namedCapture(name,kind){assert.match(name,new RegExp(`^learning-native-public-${kind}-${uuid}\\.json$`));return path.join(planning,name);}
export function validateCaptureIdentity(capture,built){
 assert.equal(capture.authority,'parent');assert.equal(capture.status,'FINAL_COMPILED_CAPTURE_WITH_LOCAL_FIXTURE_PERMISSION');
 assert.equal(capture.workItemKey,workItemKey);assert.equal(capture.activationId,activationId);assert.equal(capture.stageId,'decide-testability');
 equalFacts([bind(inputManifestFile)],[capture.checkerInputs]);
 equalFacts([bind(path.join(planning,'learning-native-public-history-freeze.json'))],[capture.historyFreeze]);
 equalFacts([built.pointer,built.immutableProof,built.binary,built.manifest],capture.artifactBindings);
 equalFacts(built.inputs,capture.productionInputs);equalFacts(built.dependencies,capture.nativeDependencies);
 assert.deepEqual(capture.fixturePermissions,{copyActualRootBundle:true,executeCopiedNativeOnly:true,syntheticHomeStateAndCallerCwd:true,noNodeInNativePath:true,
  noNetworkBrowserProviderOrCosts:true,noBuildOrCutover:true});
 assert.equal(capture.greenReceiptRequiredBeforeFirstRun,false);
 assert.ok(capture.stageContextReceiptRef===null||/^receipt:[a-zA-Z0-9._-]+$/.test(capture.stageContextReceiptRef));
}
export function bindExecutionAdmission(){
 const built=inspectRootBuild();assertFreshBuild(built);
 const pointerFile=path.join(planning,'learning-native-public-parent-admission.json'),pointer=load(pointerFile);assert.equal(pointer.authority,'parent');
 const captureFile=namedCapture(pointer.capture,'capture');assert.equal(bind(captureFile).sha256,pointer.sha256);
 const capture=load(captureFile);validateCaptureIdentity(capture,built);
 const closureFile=namedCapture(capture.compiledClosure.path,'closure');assert.equal(bind(closureFile).sha256,capture.compiledClosure.sha256);
 const closure=load(closureFile),facts=validateClosure(closure,built);
 const contextFile=namedCapture(capture.commandContext.path,'command-context');assert.equal(bind(contextFile).sha256,capture.commandContext.sha256);
 const context=load(contextFile);assert.equal(context.authority,'parent');assert.equal(context.workItemKey,workItemKey);
 assert.equal(context.command.activationId,activationId);assert.equal(context.command.capabilityId,'software.testing.design');assert.equal(context.command.stageId,'decide-testability');
 assert.equal(context.command.provider.id,'rex-test-design');assert.equal(context.source,'actual-independent-public-command');
 const publicOutput=namedCapture(path.basename(context.publicCommandOutput.path),'command-output');assert.equal(path.resolve(context.publicCommandOutput.path),publicOutput);
 assert.equal(bind(publicOutput).sha256,context.publicCommandOutput.sha256);
 const actual=load(publicOutput);assert.equal(actual.workItemKey,workItemKey);
 for(const key of ['activationId','capabilityId','stageId'])assert.equal(actual.command[key],context.command[key]);assert.equal(actual.command.provider.id,'rex-test-design');
 return {...built,...facts,capture:bind(captureFile),admissionPointer:bind(pointerFile),closure:bind(closureFile),commandContext:bind(contextFile),publicCommandOutput:bind(context.publicCommandOutput.path),
  stageContextReceiptRef:capture.stageContextReceiptRef};
}
export function executionBindings(a){const rows=[a.pointer,a.immutableProof,a.binary,a.manifest,...a.inputs,...a.dependencies,...a.buildDrivers,a.sdkExecutable,
 a.capture,a.admissionPointer,a.closure,a.commandContext,a.publicCommandOutput,...a.compiled,...a.sdk],unique=new Map();
 for(const row of rows){if(unique.has(row.path)&&unique.get(row.path).sha256!==row.sha256)throw Error('conflicting source facts');unique.set(row.path,row);}return [...unique.values()].sort((x,y)=>x.path.localeCompare(y.path));}
export function validateContextStability(before,after){equalFacts(before.bindings,after.bindings);assert.equal(after.stageContextReceiptRef,before.stageContextReceiptRef,'receipt context drift');}
export function verifyAdmissionStable(before){verifyBindings(before.bindings);const after=bindExecutionAdmission();equalFacts(executionBindings(after),before.bindings);
 assert.equal(after.stageContextReceiptRef,before.stageContextReceiptRef,'receipt context drift');return after;}
