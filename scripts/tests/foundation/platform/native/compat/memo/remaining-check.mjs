import assert from 'node:assert/strict';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import crypto from 'node:crypto';
import { spawn } from 'node:child_process';
import { fileURLToPath } from 'node:url';
import { root } from '../../mcp-client.mjs';

const sha = bytes => crypto.createHash('sha256').update(bytes).digest('hex');
const read = file => JSON.parse(fs.readFileSync(file));
const shaFile = file => sha(fs.readFileSync(file));
const argv = process.argv.slice(2);
assert.equal(argv.length, 6);
assert.equal(argv[0], '--scope'); assert.equal(argv[1], 'testability');
assert.equal(argv[2], '--case'); assert.equal(argv[3], 'MR.C.promote-json-deny.file');
assert.equal(argv[4], '--manifest');
const manifestPath = path.resolve(argv[5]);
const anchor = read(manifestPath);
assert.equal(anchor.kind,'memo.remaining.permanent-checker-cohort.v1');
const selectionPath=manifestPath.replace(/\.json$/u,'.selection.json');
const selectionBytes=fs.readFileSync(selectionPath),selection=JSON.parse(selectionBytes);
assert.equal(selection.kind,'memo.remaining.parent-cohort-selection.v1');
assert.equal(selection.anchor.sha256,shaFile(manifestPath));
const selectedPath=path.resolve(path.dirname(manifestPath),selection.current.file);
assert.equal(shaFile(selectedPath),selection.current.sha256);
const manifest=read(selectedPath);
assert.equal(manifest.kind,'memo.remaining.permanent-checker-cohort.v2');
assert.equal(manifest.lineage.anchor.sha256,selection.anchor.sha256);
assert.equal(manifest.lineage.contract.sha256,selection.contract.sha256);
assert.deepEqual(manifest.fixedPublicCommand,selection.fixedPublicCommand);
assert.equal(manifest.scenario,anchor.scenario);
assert.equal(manifest.oracleArchives[0].sha256,anchor.oracleArchives[0].sha256);
assert.equal(manifest.lineage.refresh.kind,'memo.remaining.parent-cohort-refresh.v1');
assert.equal(manifest.lineage.refresh.automaticGuardRebase,false);
assert.equal(manifest.lineage.refresh.from.sha256,selection.previous.sha256);
assert.equal(shaFile(path.resolve(path.dirname(manifestPath),selection.previous.file)),selection.previous.sha256);
assert.equal(shaFile(path.resolve(path.dirname(manifestPath),selection.contract.file)),selection.contract.sha256);
const admittedSelection={anchor:{path:manifestPath,sha256:shaFile(manifestPath)},selection:{path:selectionPath,sha256:sha(selectionBytes)},current:{path:selectedPath,sha256:shaFile(selectedPath)}};
const records = [];
let owned = '', cleanupSafe = true, nativeProofPending = false, exit = 2, actual = null;
const startedAt = new Date().toISOString();
function verify(file, expected) { assert.equal(shaFile(file), expected, `INFRA: input drift ${file}`); }
function run(executable, args, options = {}) {
  return new Promise(resolve => {
    const began = new Date().toISOString();
    const child = spawn(executable, args, { stdio: ['pipe','pipe','pipe'], windowsHide: true, ...options });
    const out = [], err = [], errors = []; let exited = false, stdoutEnd = false, stderrEnd = false, inputClosed = false;
    child.on('error', error => errors.push(error.message));
    child.stdout.on('data', bytes => out.push(Buffer.from(bytes))); child.stderr.on('data', bytes => err.push(Buffer.from(bytes)));
    child.stdout.on('end', () => { stdoutEnd = true; }); child.stderr.on('end', () => { stderrEnd = true; });
    child.stdin.on('error', error => errors.push(`stdin: ${error.message}`)); child.stdin.on('close', () => { inputClosed = true; });
    child.once('exit', () => { exited = true; });
    child.once('close', (status, signal) => {
      const result = { command:[executable,...args], cwd:options.cwd || process.cwd(), began, ended:new Date().toISOString(), status, signal, errors,
        stdout:Buffer.concat(out).toString('utf8'), stderr:Buffer.concat(err).toString('utf8'), stdoutHex:Buffer.concat(out).toString('hex'), stderrHex:Buffer.concat(err).toString('hex'),
        lifecycle:{originalSpawnObject:true,exitObserved:exited,closeObserved:true,stdoutEnd,stderrEnd,inputClosed,noTimeout:true,noSignal:signal===null,noRecoveredPID:true} };
      result.joined = exited && stdoutEnd && stderrEnd && inputClosed && signal === null && errors.length === 0;
      cleanupSafe &&= result.joined; records.push(result); resolve(result);
    });
    child.stdin.end(options.input || '');
  });
}
function tree(folder) {
  const result = [];
  const walk = dir => {
    if (!fs.existsSync(dir)) return;
    for (const entry of fs.readdirSync(dir,{withFileTypes:true}).sort((a,b)=>a.name.localeCompare(b.name))) {
      const file=path.join(dir,entry.name);
      if(entry.isDirectory())walk(file); else result.push({path:path.relative(folder,file).replaceAll('\\','/'),sha256:shaFile(file)});
    }
  }; walk(folder); return result;
}
function authenticate() {
  const authority=manifest.authoritativeRoot;
  verify(manifestPath,admittedSelection.anchor.sha256);
  verify(selectionPath,admittedSelection.selection.sha256);
  verify(selectedPath,admittedSelection.current.sha256);
  for(const key of ['moduleInputs','moduleAncillaryFiles','guard','compiledInputs']) {
    assert.equal(manifest[key].length,manifest.inventoryCounts[key],'INFRA: declared cohort count '+key);
    assert.equal(new Set(manifest[key].map(row=>row.path)).size,manifest[key].length,'INFRA: duplicate cohort input');
  }
  for(const item of manifest.authenticatedInputs)verify(path.join(authority,item.path),item.sha256);
  for(const item of manifest.guard)verify(path.join(authority,item.path),item.sha256);
  for(const item of manifest.moduleInputs)verify(path.join(root,item.path),item.sha256);
  for(const item of manifest.moduleAncillaryFiles)verify(path.join(root,item.path),item.sha256);
  for(const item of manifest.stagedFiles)verify(path.join(root,item.path),item.sha256);
  for(const item of manifest.harnessInputs)verify(path.join(root,item.path),item.sha256);
  verify(fileURLToPath(import.meta.url),manifest.stagedFiles.find(row=>row.path.endsWith('/remaining-check.mjs')).sha256);
  const expected=[...manifest.moduleInputs,...manifest.moduleAncillaryFiles,...manifest.stagedFiles.filter(row=>row.path.startsWith('packages/'))].map(row=>row.path.slice('packages/aios-native/'.length)).sort();
  assert.deepEqual(tree(path.join(root,'packages/aios-native')).map(row=>row.path).sort(),expected,'INFRA: unadmitted module addition/deletion');
  verify(manifest.go.path,manifest.go.sha256); verify(manifest.node.path,manifest.node.sha256);
  for(const item of manifest.sdkTools)verify(item.path,item.sha256);
  for(const item of manifest.compiledInputs)verify(item.origin==='module'?path.join(root,item.path):item.path,item.sha256);
  for(const item of manifest.icuFiles)verify(path.join(root,item.path),item.sha256);
}
const sourceSeed = `
import fs from 'node:fs'; import path from 'node:path'; import {pathToFileURL} from 'node:url';
const q=JSON.parse(fs.readFileSync(0,'utf8')); const {appendMemoEvent}=await import(pathToFileURL(path.join(q.source,'scripts/lib/memory/memo/storage/events/events-write.mjs')));
const event=await appendMemoEvent({workspaceRoot:q.workspace,storage:'file',text:'needle durable fixture fact',refs:['file:fixture'],runtimeIdentity:{producerType:'agent',principalId:'fixture-writer',agentId:'fixture-writer',role:'assistant',capabilities:[]},env:process.env});
if(event.claimStatus!=='candidate')throw new Error('source public append did not create candidate'); process.stdout.write(JSON.stringify(event)+'\\n');
`;
const receiptRelative='.aios/context-db/governance/memory-candidates.jsonl';
const withoutReceipt = workspace => tree(workspace).filter(row=>row.path!==receiptRelative);
function receiptView(workspace, output, candidate, window) {
  const body=JSON.parse(output); assert.deepEqual(Object.keys(body),['ok','receipt']); assert.equal(body.ok,false);
  const receipt=body.receipt; assert.equal(receipt.decision,'DENY'); assert.equal(receipt.reasonCode,'trusted_authority_unavailable');
  assert.equal(receipt.action,'promote'); assert.equal(receipt.candidateId,candidate.eventId); assert.equal(receipt.kind,'memory.candidate-governance-receipt');
  assert.match(receipt.receiptId,/^[a-f0-9]{8}(?:-[a-f0-9]{4}){3}-[a-f0-9]{12}$/u);
  assert.equal(receipt.receiptRef,`contextdb:governance/memory-candidates.jsonl#${receipt.receiptId}`);
  const at=Date.parse(receipt.at); assert.ok(Number.isFinite(at)&&at>=Date.parse(window[0])&&at<=Date.parse(window[1]));
  const preimage=JSON.stringify({candidateId:candidate.eventId,sourceType:'memo-event',createdAt:candidate.ts,scope:candidate.scope,role:candidate.role,text:candidate.text,refs:candidate.refs,provenance:candidate.provenance,source:{kind:'memo-event',eventId:candidate.eventId}});
  assert.equal(receipt.source.hash,sha(preimage)); assert.equal(JSON.stringify(receipt).includes(candidate.text),false);
  const raw=fs.readFileSync(path.join(workspace,receiptRelative),'utf8');
  assert.equal(raw,JSON.stringify(receipt)+'\n','persisted exact ordered receipt equals emitted receipt');
  return {ok:false,receipt:{...receipt,receiptId:'<NEW-RECEIPT>',receiptRef:'contextdb:governance/memory-candidates.jsonl#<NEW-RECEIPT>',at:'<NEW-TIME>'}};
}
try {
  authenticate();
  // Input counts and hashes come only from this explicitly selected immutable cohort.
  owned=fs.mkdtempSync(path.join(os.tmpdir(),'opencode','memo-remaining-testability-run-'));
  const module=path.join(root,'packages/aios-native'), source=path.join(owned,'source'); fs.mkdirSync(source);
  const inherited={};
  for(const key of ['SystemRoot','SYSTEMROOT','WINDIR','PATH','Path','PATHEXT','ComSpec','COMSPEC','NUMBER_OF_PROCESSORS','PROCESSOR_ARCHITECTURE','LANG','LC_ALL'])if(process.env[key]!==undefined)inherited[key]=process.env[key];
  const env={...inherited,...manifest.buildEnvironment,GOCACHE:path.join(owned,'go-cache'),TMPDIR:owned,TEMP:owned,TMP:owned};
  for(const entry of manifest.oracleArchives) {
    const extracted=await run(manifest.tar,['-xzf',path.join(manifest.authoritativeRoot,entry.path),'-C',source],{cwd:owned,env});
    assert.ok(extracted.joined&&extracted.status===0,`INFRA: extraction ${extracted.stderr}`);
  }
  for(const item of manifest.oracleFiles)verify(path.join(source,item.path),item.sha256);
  const sdk=await run(manifest.go.path,['env','-json','GOVERSION','GOROOT','GOOS','GOARCH'],{cwd:module,env});
  assert.ok(sdk.joined&&sdk.status===0); assert.equal(JSON.parse(sdk.stdout).GOVERSION,'go1.25.0');
  const binary=path.join(owned,process.platform==='win32'?'actual-main.exe':'actual-main');
  const build=await run(manifest.go.path,['build','-mod=readonly','-o',binary,'./cmd/aios-native'],{cwd:module,env});
  assert.ok(build.joined&&build.status===0,`INFRA: main build ${build.stderr}`);
  const metadata=await run(manifest.go.path,['version','-m',binary],{cwd:module,env}); assert.ok(metadata.joined&&metadata.status===0);
  const cohort=path.join(owned,process.platform==='win32'?'remaining-driver.exe':'remaining-driver');
  const compiled=await run(manifest.go.path,['build','-mod=readonly','-o',cohort,'./cmd/aios-native/cli/knowledge/tests/testdata/remaining'],{cwd:module,env});
  assert.ok(compiled.joined&&compiled.status===0,`INFRA: cohort build ${compiled.stderr}`);
  const workspaces=[path.join(owned,'oracle 中文'),path.join(owned,'native 中文')];
  for(const workspace of workspaces)fs.mkdirSync(workspace);
  const sourceEnv={...inherited,TMPDIR:owned,TEMP:owned,TMP:owned,HOME:path.join(owned,'home'),USERPROFILE:path.join(owned,'home'),AIOS_HOME:path.join(owned,'aios-home'),AIOS_IDENTITY_HOME:path.join(owned,'identity'),AIOS_ROOT_DIR:source,AIOS_PROJECT_ROOT:workspaces[0],AIOS_PROJECT_STATE_DIR:'',AIOS_NO_WORKSPACE_REGISTRY:'1',AIOS_MEMO_SUPERSEDE_HINT:'0',WORKSPACE_MEMORY_SPACE:'',AIOS_RUNTIME_IDENTITY:'',AIOS_RUNTIME_PRODUCER_TYPE:'human',AIOS_RUNTIME_CAPABILITIES:'memo:promote-shared',NODE_NO_WARNINGS:'1'};
  for(const key of ['NODE_OPTIONS','NODE_PATH'])delete sourceEnv[key];
  fs.mkdirSync(sourceEnv.HOME);
  const seed=await run(manifest.node.path,['--input-type=module','-e',sourceSeed],{cwd:workspaces[0],env:sourceEnv,input:JSON.stringify({source,workspace:workspaces[0]})});
  assert.ok(seed.joined&&seed.status===0,`INFRA: source public append ${seed.stderr}`);
  const candidate=JSON.parse(seed.stdout); assert.equal(candidate.claimStatus,'candidate');
  fs.cpSync(workspaces[0],workspaces[1],{recursive:true});
  for(const workspace of workspaces) {
    for(const [file,text] of [['keep.txt','unrelated sentinel\n'],['.aios/memo/config.json','{"active":"file"}\n'],['.aios/context-db/sessions/fixture/session-close-memory-candidate.json','{"claimStatus":"candidate","candidateId":"session-close:other","text":"unrelated sidecar"}\n']]) {
      fs.mkdirSync(path.dirname(path.join(workspace,file)),{recursive:true}); fs.writeFileSync(path.join(workspace,file),text);
    }
  }
  const before=workspaces.map(withoutReceipt);
  const args=['memo','candidate','promote',candidate.eventId,'--reason','fixture reason','--json','--workspace'];
  const oracle=await run(manifest.node.path,[path.join(source,'scripts/aios.mjs'),...args,workspaces[0]],{cwd:workspaces[0],env:sourceEnv});
  assert.ok(oracle.joined&&oracle.status===1,'INFRA: expected real source root CLI exit1');
  assert.match(oracle.stderr,/candidate promote denied: trusted_authority_unavailable/u);
  const expected=receiptView(workspaces[0],oracle.stdout,candidate,[oracle.began,oracle.ended]);
  assert.deepEqual(withoutReceipt(workspaces[0]),before[0]);
  const nativeEnv={...sourceEnv,AIOS_PROJECT_ROOT:workspaces[1],AIOS_ROOT_DIR:root,AIOS_ICU_LIBRARY_DIR:path.join(root,'dist/native/icu/win32-x64')};
  for(const key of Object.keys(nativeEnv))if(key.toUpperCase()==='PATH')delete nativeEnv[key]; nativeEnv.PATH=path.join(owned,'no-node-on-path');
  const nativeObservation=path.join(owned,'native-observation.json'),control=path.join(owned,'control.json');
  const controlBytes=Buffer.from(JSON.stringify({Binary:binary,BinarySHA256:shaFile(binary),Workspace:workspaces[1],ResultFile:nativeObservation,Args:['cli',...args,workspaces[1]],Env:Object.entries(nativeEnv).map(([k,v])=>k+'='+v)},null,2)+'\n');
  fs.writeFileSync(control,controlBytes);
  nativeProofPending=true;
  const test=await run(cohort,[control],{cwd:module,env});
  assert.ok(test.joined&&[0,1].includes(test.status),'INFRA: cohort lifecycle/status');
  assert.equal(test.stdout.includes('INFRA:'),false,`INFRA: cohort ${test.stdout}`); assert.equal(test.stderr,'');
  const nativeBytes=fs.readFileSync(nativeObservation),native=JSON.parse(nativeBytes);
  assert.equal(native.controlRawHex,controlBytes.toString('hex'));
  assert.equal(native.controlSHA256,sha(controlBytes));
  assert.equal(native.controlUnchanged,true);
  const archivedControl={path:control,rawHex:controlBytes.toString('hex'),sha256:sha(controlBytes),bytes:controlBytes.length,archivedBeforeDeletionAt:new Date().toISOString()};
  const archivedNative={rawHex:nativeBytes.toString('hex'),sha256:sha(nativeBytes),bytes:nativeBytes.length};
  actual={...(actual||{}),archivedControl,archivedNative,native};
  cleanupSafe &&= native.lifecycleProved;
  nativeProofPending=!native.lifecycleProved;
  assert.equal(native.lifecycleProved,true,'INFRA: native original owner/readers/Wait/Close proof unavailable; leave sandbox');
  assert.equal(native.cancelInvoked,false); assert.equal(native.recoveredPIDSignal,false);
  assert.deepEqual(withoutReceipt(workspaces[1]),before[1],'unexpected canonical/sidecar/state mutation');
  const mismatches=[]; let normalizedNative=null;
  try { normalizedNative=receiptView(workspaces[1],Buffer.from(native.stdoutHex,'hex').toString('utf8'),candidate,[native.startedAt,native.closedAt]); }
  catch(error) { mismatches.push({assertion:'public JSON DENY and persisted matching receipt',message:error.message}); }
  if(normalizedNative&&JSON.stringify(normalizedNative)!==JSON.stringify(expected))mismatches.push({assertion:'full source-governed receipt projection',actual:normalizedNative,expected});
  if(native.termination.ChildExit!==1)mismatches.push({assertion:'public root exit1',actual:native.termination.ChildExit});
  const deniedDiagnostic='candidate promote denied: trusted_authority_unavailable';
  const nativeStderr=Buffer.from(native.stderrHex,'hex').toString('utf8');
  if(nativeStderr!==deniedDiagnostic+'\n')mismatches.push({assertion:'native admitted single domain diagnostic',actual:nativeStderr,expected:deniedDiagnostic+'\n'});
  assert.equal(test.status,mismatches.length?1:0,'INFRA: public cohort/observation classification disagrees');
  assert.ok(mismatches.length===0||test.stdout.includes('CONTRACT_FAILURE:'),'INFRA: failing cohort lacks concrete contract assertion');
  authenticate(); for(const item of manifest.oracleFiles)verify(path.join(source,item.path),item.sha256);
  actual={scenario:argv[3],candidate,source:oracle,expected,actualMain:{path:binary,sha256:shaFile(binary),buildMetadata:metadata.stdout},cohort:{path:cohort,sha256:shaFile(cohort),run:test},native,archivedControl,archivedNative,normalizedNative,mismatches,canonicalAndSidecarUnchanged:true,source946Unchanged:true};
  exit=mismatches.length?1:0;
} catch(error) {
  process.stderr.write(`INFRA: ${error.stack}\n`);
  actual={...(actual||{}),infrastructureError:error.stack}; exit=2;
} finally {
  function persistImmutable(destination,value) {
    const bytes=Buffer.from(JSON.stringify(value,null,2)+'\n');
    const descriptor=fs.openSync(destination,'wx',0o600);
    try { fs.writeFileSync(descriptor,bytes); fs.fsyncSync(descriptor); }
    finally { fs.closeSync(descriptor); }
    const readback=fs.readFileSync(destination);
    assert.ok(readback.equals(bytes),'immutable archive readback mismatch');
    return {path:destination,sha256:sha(readback),bytes:readback.length,completedAt:new Date().toISOString(),durability:{exclusiveCreate:true,fileFsyncCompleted:true,descriptorClosed:true,readbackMatched:true}};
  }
  function finish(runId) {
    const destination=path.join(manifest.authoritativeRoot,manifest.publicObservationPrefix+runId+'.json');
    const proofPath=path.join(manifest.authoritativeRoot,manifest.publicObservationPrefix+runId+'-pre-cleanup.json');
    let preCleanupProof=null,archiveError=null;
    const originalJoined=cleanupSafe&&!nativeProofPending;
    const checkerSHA256=manifest.stagedFiles.find(row=>row.path.endsWith('/remaining-check.mjs')).sha256;
    try {
      const manifestBytes=fs.readFileSync(selectedPath);
      assert.equal(sha(manifestBytes),admittedSelection.current.sha256,'selected cohort changed before archive');
      assert.ok(!owned||!path.resolve(proofPath).startsWith(path.resolve(owned)+path.sep),'proof must survive owned-root deletion');
      const preCleanup={kind:'memo.remaining.pre-cleanup-proof.v1',runId,startedAt,preparedAt:new Date().toISOString(),phase:'BEFORE_CLEANUP',observedExit:exit,
        manifest:{path:selectedPath,sha256:admittedSelection.current.sha256,rawHex:manifestBytes.toString('hex')},
        cohortSelection:admittedSelection,selectionRawHex:selectionBytes.toString('hex'),commandBinding:manifest.fixedPublicCommand,
        checkerSHA256,harnessRoot:root,actual,records,
        cleanupIntent:{owned,originalJoined,nativeProofPending,ownedExists:!!owned&&fs.existsSync(owned)},receipt:null,canonicalSubmission:false};
      preCleanupProof=persistImmutable(proofPath,preCleanup);
    }
    catch(error) { archiveError=error.stack; exit=2; process.stderr.write('INFRA: pre-cleanup archive failed; retain owned root '+owned+'\n'+error.stack+'\n'); }
    const cleanup={owned,attempted:false,startedAt:null,finishedAt:null,removed:false,safe:originalJoined&&!!preCleanupProof,error:null,unprovenRetained:!!owned&&fs.existsSync(owned)};
    if(owned&&originalJoined&&preCleanupProof) {
      cleanup.attempted=true; cleanup.startedAt=new Date().toISOString();
      try { fs.rmSync(owned,{recursive:true,force:true}); cleanup.removed=!fs.existsSync(owned); if(!cleanup.removed)throw new Error('owned root remains after removal'); }
      catch(error) { cleanup.error=error.stack; exit=2; }
      cleanup.finishedAt=new Date().toISOString();
    }
    cleanup.unprovenRetained=!!owned&&fs.existsSync(owned);
    const result={kind:'memo.remaining.public-testability-observation.v1',runId,startedAt,finishedAt:new Date().toISOString(),exit,
      classification:exit===0?'slice-contract-pass':exit===1?'source-backed-behavior-delta':'infrastructure-blocked',
      manifest:{path:selectedPath,sha256:admittedSelection.current.sha256},cohortSelection:admittedSelection,commandBinding:manifest.fixedPublicCommand,
      checkerSHA256,harnessRoot:root,actual,records,preCleanupProof,archiveError,cleanup,
      runtimeLimit:'Natural early CLI only. No cancellation/output/whole-backend acceptance.',receipt:null,canonicalSubmission:false};
    try {
      const finalArchive=persistImmutable(destination,result);
      process.stdout.write(JSON.stringify({status:result.classification,exit,resultFile:destination,sha256:finalArchive.sha256,preCleanupProof,cleanup:result.cleanup})+'\n');
      process.exitCode=exit;
    } catch(error) {
      process.exitCode=2;
      process.stderr.write('INFRA: final record failed; no success claimed. Recover immutable pre-cleanup proof '+JSON.stringify(preCleanupProof)+'; cleanup state '+JSON.stringify(cleanup)+'\n'+error.stack+'\n');
    }
  }
  finish(crypto.randomUUID());
}
