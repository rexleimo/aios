// Scoped design/artifact verifier. No workflow calls, build, live tests or discovery.
import fs from 'node:fs';
import path from 'node:path';
import assert from 'node:assert/strict';
import { spawnSync } from 'node:child_process';
import { artifact,artifactDir,root,sha,json,immutableInputs,requireRuntimeAdmission,source } from './debug-native-test-records.mjs';
import { inventory } from './debug-native-test-cases.mjs';
import { sourceManifest } from './debug-native-test-source-oracle.mjs';
import { parseVerdictText,validateVerdictCompleteness } from '../../../../../../../../../scripts/lib/tooling/skills/verdict-schema.mjs';

const observedAt=new Date().toISOString(),checks=[],command=json(path.join(artifactDir,'debug-native-test-command-ref.json'));
function check(name,fn) {try{checks.push({name,status:'PASS',detail:fn()});}catch(error){checks.push({name,status:'FAIL',error:error.stack});}}
const prefix='debug-native-test-',files=()=>fs.readdirSync(artifactDir).filter(name=>name.startsWith(prefix));
const scripts=files().filter(name=>name.endsWith('.mjs'));
const immutable=immutableInputs();
const pure=json(path.join(artifactDir,'debug-native-test-pure-observations.json'));
const argv=json(path.join(artifactDir,'debug-native-test-cleanup-observations.json'));
const red=json(path.join(artifactDir,'debug-native-test-red-observation.json'));
const layout=json(path.join(artifactDir,'debug-native-test-layout.json'));
const currentInventory=inventory();artifact('debug-native-test-inventory.json',currentInventory);
check('command identity',()=>{
  assert.equal(command.command.activationId,'bd2ec04e-8424-47e6-9b1a-88089cc2d1ce');assert.equal(command.command.stageId,'design-tests');assert.equal(command.command.provider.id,'rex-test-design');
  assert.equal(command.workItemKey,'turn:opencode:anonymous:684015abc5360e36');return command.command.expectedEvidence;
});
check('immutable history',()=>{assert.ok(immutable.every(item=>item.sha256===item.actualSha256));return {uniqueFiles:new Set(immutable.map(item=>item.path)).size,originalDesignArtifacts:15,secondaryAudit:5,authorityAddendum:true,original27:'UNCHANGED_NOT_RERUN'};});
check('exact source fixtures',()=>{
  assert.equal(pure.valid,true);assert.equal(pure.failures.length,0);assert.equal(pure.runtimeAcceptance,'NOT_RUN');
  assert.ok(pure.observations.length>=106);assert.ok(pure.sourceManifest.every(item=>sourceManifest().find(current=>current.path===item.path)?.sha256===item.sha256));
  assert.equal(pure.checkerSha256,sha(fs.readFileSync(path.join(artifactDir,'debug-native-test-pure.mjs'))));return {sourceFiles:pure.sourceManifest.length,observations:pure.observations.length};
});
check('inert argv fixtures and cleanup',()=>{assert.equal(argv.valid,true);assert.equal(argv.observations.length,6);assert.equal(argv.cleanup.removed,true);assert.equal(fs.existsSync(argv.cleanup.path),false);assert.equal(argv.resources.realDiscovery,0);return {observations:6,classification:argv.classification};});
check('actual public RED candidate',()=>{
  assert.equal(red.classification,'PUBLIC_RED_CANDIDATE');assert.equal(red.checkerExitCode,1);assert.deepEqual(red.runs.map(item=>item.exitCode),[0,2]);assert.equal(red.receiptRef,null);
  assert.equal(red.checker.sha256,sha(fs.readFileSync(path.join(artifactDir,'debug-native-test-positive.mjs'))));assert.equal(red.binary.copySha256,red.binary.sha256);
  assert.equal(sha(fs.readFileSync(red.binary.path)),red.binary.sha256);assert.equal(sha(fs.readFileSync(red.binary.manifestPath)),red.binary.manifestSha256);
  assert.equal(red.cleanup.removed,true);assert.equal(fs.existsSync(red.cleanup.path),false);
  for(const run of red.runs){assert.equal(sha(run.stdout),run.stdoutSha256);assert.equal(sha(run.stderr),run.stderrSha256);}
  return {binarySha256:red.binary.sha256,rawExitCodes:[0,2],receiptRef:null,sourceCorrespondence:'NOT_CLAIMED'};
});
check('runnable draft syntax and file budgets',()=>{
  const results=scripts.map(name=>{
    const file=path.join(artifactDir,name),lines=fs.readFileSync(file,'utf8').split(/\r?\n/u).length;
    const raw=spawnSync(process.execPath,['--check',file],{encoding:'utf8',timeout:10000,windowsHide:true,shell:false});
    assert.equal(raw.status,0,`${name}: ${raw.stderr}`);assert.ok(lines<=400,`${name}: ${lines}`);return {name,lines,sha256:sha(fs.readFileSync(file)),exitCode:raw.status};
  });return results;
});
check('runtime default and admission failure guards',()=>{
  const run=spawnSync(process.execPath,[path.join(artifactDir,'debug-native-test-runtime.mjs')],{cwd:root,encoding:'utf8',timeout:15000,windowsHide:true,shell:false});
  assert.equal(run.status,0,run.stderr);const result=JSON.parse(run.stdout);assert.equal(result.status,'NOT_RUN_PARENT_ADMISSION_REQUIRED');assert.equal(result.sockets,0);assert.equal(result.children,0);
  assert.throws(()=>requireRuntimeAdmission(null,'',''),/NOT_RUN_PARENT_RUNTIME_ADMISSION_REQUIRED/u);
  assert.throws(()=>requireRuntimeAdmission(path.join(artifactDir,'debug-native-test-non-parent.json'),'',''),/parent admission path mismatch/u);
  return {rawStdout:run.stdout,rawStderr:run.stderr,exitCode:run.status,admittedRuntime:'NOT_RUN'};
});
check('complete tool mapping and projected permanent budgets',()=>{
  const definitions=json(path.join(artifactDir,'debug-native-design-contract.json')).mcpTools;
  for(const definition of definitions)for(const variant of ['normal','boundary','failure'])assert.ok(currentInventory.cases.some(item=>item.tool===definition.name&&item.variant===variant),`${definition.name}/${variant}`);
  assert.equal(new Set(currentInventory.cases.map(item=>item.id)).size,currentInventory.cases.length);
  assert.ok(layout.debugRootEntries.length<=8);assert.ok(Object.values(layout.directories).every(items=>items.length<=8));assert.ok(Object.values(layout.fileTargets).every(lines=>lines<=400));
  assert.equal(layout.writesAuthorizedNow,false);return {cases:currentInventory.cases.length,tools:definitions.length,rootEntries:layout.debugRootEntries.length,maximumProposedDirectoryEntries:Math.max(...Object.values(layout.directories).map(items=>items.length)),canonicalStandards:'NOT_RUN'};
});
const relative=name=>`artifact:.aios/planning/go-native/${name}`;
const decision={schemaVersion:1,kind:'debug-native.testability-draft.v1',activationId:command.command.activationId,stageId:'design-tests',status:'AWAITING_PARENT_PERMANENT_ADMISSION_AND_REAL_RECEIPT',
  designQuestionsClosed:true,canonicalDecision:null,submissionAllowed:false,normalizerStatus:'INTENTIONALLY_NOT_SUBMITTABLE_WITHOUT_RECEIPT',
  proposedDecision:{kind:'behavior-delta',decisionRef:relative('debug-native-test-testability.json'),redCandidate:{publicEntry:'Actual aios-native debug-hub --port 0, raw stdio JSON-RPC MCP',
    setup:'Hash-check and copy held real native executable into marked approved temp; isolate HOME and CWD; actual capabilities first proves debug absent, so no HTTP service starts. Send exact initialize/initialized/tools-list/get-stats lines and EOF. Remove owned copy/root after exit.',
    command:red.scenarioCommand,expected:'Checker exits 0 only for source-exact debug-hub initialize, all 14 literal tools and actual empty-Store stats, with process exit 0.',
    observed:'Held EB5 capabilities exit 0 omits debug-hub; actual public command exit 2, empty stdout, usage stderr; unchanged positive checker exit 1. Owned temp removed.',
    failureReason:red.failureReason,receiptRef:null}},
  rawObservationRef:relative('debug-native-test-red-observation.json'),binarySha256:red.binary.sha256,checkerSha256:red.checker.sha256,
  prerequisites:['Parent admits exact permanent test/seam/fixture paths under current migration', 'Parent invokes the same frozen public checker through a real Rex receipt command at decide-testability; receipt must match exact command/cwd and be nonzero for RED', 'Parent fills actual receiptRef and validates canonical testability decision before submission; old raw observation is not a receipt', 'Candidate source/build/runtime receipts bind current source, including post-EB5 console changes; no old binary/source equivalence claim'],
  noNewUserApproval:true,reason:'Accepted behavior is observable; pending process/admission evidence does not make acceptance unclear or authorize a synthetic blocked/replan decision.',runtimeAcceptance:'NOT_RUN',receiptsWritten:false,advanced:false};
artifact('debug-native-test-testability.json',decision);
const evidence={schemaVersion:1,kind:'debug-native.test-design-evidence-draft.v1',activationId:command.command.activationId,stageId:'design-tests',workItemKey:command.workItemKey,submissionStatus:'PARENT_ONLY_DRAFT_NOT_SUBMITTED',
  evidence:[{kind:'test-scope-contract-recorded',refs:[relative('debug-native-test-scope.json')]},{kind:'acceptance-test-mapping-recorded',refs:[relative('debug-native-test-inventory.json'),relative('debug-native-test-mapping.md')]},{kind:'test-seam-recorded',refs:[relative('debug-native-test-seams.md'),relative('debug-native-test-layout.json'),relative('debug-native-test-testability.json'),relative('debug-native-test-red-observation.json')]}],
  runtimeAcceptance:'NOT_RUN',receiptsWritten:false,advanced:false};
check('canonical three evidence drafts',()=>{assert.deepEqual(evidence.evidence.map(item=>item.kind),command.command.expectedEvidence);for(const item of evidence.evidence)for(const ref of item.refs)assert.ok(fs.existsSync(path.join(root,ref.slice('artifact:'.length))));return {kinds:evidence.evidence.map(item=>item.kind),submitted:false};});
artifact('debug-native-test-evidence-draft.json',evidence);
const valid=checks.every(item=>item.status==='PASS');
artifact('debug-native-test-readiness.json',{schemaVersion:1,kind:'debug-native.test-design-readiness.v1',observedAt,activationId:command.command.activationId,workItemKey:command.workItemKey,provider:'rex-test-design',stageId:'design-tests',status:valid?'DESIGN_READY':'DESIGN_VALIDATION_FAILED',designQuestionsClosed:true,
  scopeRef:relative('debug-native-test-scope.json'),mappingRef:relative('debug-native-test-inventory.json'),seamsRef:relative('debug-native-test-seams.md'),testabilityRef:relative('debug-native-test-testability.json'),evidenceDraftRef:relative('debug-native-test-evidence-draft.json'),validationRef:relative('debug-native-test-validation.json'),
  counts:{sourceFixtureObservations:pure.observations.length,inertArgvObservations:argv.observations.length,tools:14,acceptanceCases:currentInventory.cases.length},
  runtimeAcceptance:'NOT_RUN',testability:'AWAITING_PARENT_PERMANENT_ADMISSION_AND_REAL_RECEIPT',implementationAdmitted:false,permanentTestsAdmitted:false,noNewUserApproval:true,
  limitations:['Source and inert-port fixture passes do not establish Go behavior', 'Actual RED is limited to missing native public command, not complete service coverage or a Rex receipt', 'Socket runtime draft and all actual Go narrow-seam/OS tests NOT_RUN; Windows/Linux/macOS full matrix required', 'Embedding export/forwarding disposition remains explicit before package API completion', 'Future candidate whole build binds actual post-EB5 source and dependency/toolchain cohort; held shared binary not rebuilt', 'Root regression stays parent READY_NOT_RUN; unrelated PTY/Memo/Standards evidence not reused'],receiptsWritten:false,submitted:false,advanced:false});
const verdict=`VERDICT:\nretry_budget: 3 remaining: 3\nFILES_REVIEWED:\n${scripts.map(name=>`  - .aios/planning/go-native/${name}: lines 1-${fs.readFileSync(path.join(artifactDir,name),'utf8').split(/\r?\n/u).length} (artifact draft only)`).join('\n')}\n  - packages/debug-hub/src/{storage,mcp,api,server,cli,events}.ts: authenticated full ranges (read-only)\nCHECKS:\n  - node .aios/planning/go-native/debug-native-test-pure.mjs: ${pure.valid?'PASS':'FAIL'} (${pure.observations.length} exact-source observations)\n  - node .aios/planning/go-native/debug-native-test-cleanup-fixtures.mjs: ${argv.valid?'PASS':'FAIL'} (6 inert argv observations; Go discovery NOT_RUN)\n  - node .aios/planning/go-native/debug-native-test-positive.mjs: EXPECTED_RED (checker exit ${red.checkerExitCode}; actual native command exit 2)\n  - node .aios/planning/go-native/debug-native-test-runtime.mjs: PASS (admission guard, no service)\n  - node --check <each listed artifact .mjs>: ${checks.find(item=>item.name==='runnable draft syntax and file budgets')?.status}\n  - node .aios/planning/go-native/debug-native-test-validate.mjs: ${valid?'PASS':'FAIL'}\n${checks.map(item=>`  - ${item.name}: ${item.status}`).join('\n')}\n  - Go builds/tests, doctor, root regression and live socket/runtime acceptance: NOT_RUN (outside admitted stage)\nCODE:\n  > assert.equal(command.command.stageId,'design-tests');\n  > Current positive checker expected exit 0; actual checker exit 1, public native command exit 2.\nVALIDATION:\n  ${valid?'APPROVED':'REJECTED'} — score: ${valid?'1.0':'0'}, complete: ${valid}, missing: ${JSON.stringify(checks.filter(item=>item.status==='FAIL').map(item=>item.name))}\n  Scope: test-design artifacts only; runtime and canonical testability receipt remain unaccepted.\n`;
fs.writeFileSync(path.join(artifactDir,'debug-native-test-verdict.txt'),verdict);
const verdictValidation=validateVerdictCompleteness(parseVerdictText(verdict));
check('four-section verdict',()=>{assert.equal(verdictValidation.approved,true);return verdictValidation;});
const artifactFacts=files().filter(name=>name!=='debug-native-test-validation.json').map(name=>{const raw=fs.readFileSync(path.join(artifactDir,name));return {path:path.relative(root,path.join(artifactDir,name)).replaceAll('\\','/'),sha256:sha(raw),bytes:raw.length};});
const validation={schemaVersion:1,kind:'debug-native.test-design-validation.v1',observedAt,activationId:command.command.activationId,checks,immutableInputs:immutable,artifacts:artifactFacts,
  validatorSource:source('scripts/lib/tooling/skills/verdict-schema.mjs',[[39,126]]),verdictValidation,valid:valid&&verdictValidation.approved,
  resources:{realSocketFixtures:0,realDiscovery:0,realGoBuilds:0,servicesStarted:0,ownedTemporaryRoots:[red.cleanup,argv.cleanup]},historicalSourceObservations:27,historicalObservationsRerun:false,
  runtimeAcceptance:'NOT_RUN',receiptsWritten:false,submitted:false,advanced:false};
artifact('debug-native-test-validation.json',validation);
console.log(JSON.stringify({valid:validation.valid,checks:checks.map(item=>({name:item.name,status:item.status,...(item.error?{error:item.error}:{})})),acceptanceCases:currentInventory.cases.length,sourceObservations:pure.observations.length,inertArgvObservations:argv.observations.length,tools:14,historicalUniqueFiles:new Set(immutable.map(item=>item.path)).size,artifacts:artifactFacts.length,runtimeAcceptance:'NOT_RUN',receiptRef:null}));
if(!validation.valid)process.exitCode=1;
