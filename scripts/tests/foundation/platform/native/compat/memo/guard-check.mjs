import assert from 'node:assert/strict';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import crypto from 'node:crypto';
import {spawnSync} from 'node:child_process';
import {fileURLToPath} from 'node:url';
import {root} from '../../mcp-client.mjs';

const directory=path.dirname(fileURLToPath(import.meta.url));
const module=path.join(root,'packages/aios-native');
const go=process.env.AIOS_TRANSPORT_INPUT_GO||'go';
const sha=file=>crypto.createHash('sha256').update(fs.readFileSync(file)).digest('hex');
const records=[];
const startedAt=new Date().toISOString();
let actualGoStdout='',actualGoStderr='',emittedStderr='';
function writeStderr(text){emittedStderr+=text;process.stderr.write(text);}
function persistPublicRun(summary){
  const runId=crypto.randomUUID(),summaryLine=JSON.stringify(summary)+'\n';
  const stdout=actualGoStdout+summaryLine;
  const digest=text=>crypto.createHash('sha256').update(text,'utf8').digest('hex');
  const observation={kind:'memo.guard.public-run.v1',runId,startedAt,finishedAt:new Date().toISOString(),cwd:process.cwd(),candidate:'node scripts/tests/foundation/platform/native/compat/memo/guard-check.mjs',checkerSha256:sha(fileURLToPath(import.meta.url)),actualGoStdout,actualGoStderr,stderr:emittedStderr,summary,stdoutSha256:digest(stdout),stderrSha256:digest(emittedStderr),actualGoStdoutSha256:digest(actualGoStdout),actualGoStderrSha256:digest(actualGoStderr),stdoutBytes:Buffer.byteLength(stdout,'utf8'),stderrBytes:Buffer.byteLength(emittedStderr,'utf8'),source:{before:summary.sourceBefore,after:summary.sourceAfter,unchanged:summary.sourceUnchanged},cleanup:{ownedTempRemoved:summary.ownedTempRemoved}};
  const destination=path.join(root,'.aios/planning/go-native','memo-guard-ci-public-run-'+runId+'.json');
  fs.writeFileSync(destination,JSON.stringify(observation,null,2)+'\n',{flag:'wx',mode:0o600});
}
let owned='',exit=2,sourceBefore=[],sourceAfter=[];
function run(args,timeout=90000,env=process.env){
  const start=Date.now(),r=spawnSync(go,args,{cwd:module,env,encoding:'utf8',windowsHide:true,timeout,maxBuffer:64*1024*1024});
  const record={command:[go,...args],cwd:module,status:r.status,error:r.error?.message,signal:r.signal,stdout:r.stdout||'',stderr:r.stderr||'',ms:Date.now()-start};records.push(record);
  assert.ok(!r.error&&!r.signal,record.error||record.signal);return record;
}
function objects(text){return text.trim().split(/\r?\n(?=\{)/u).map(raw=>JSON.parse(raw));}
function compilerInputs(env){
  const listed=run(['list','-mod=readonly','-deps','-test','-json','./cmd/aios-native','./cmd/aios-native/cli/knowledge/tests/storage-repair'],90000,env);
  assert.equal(listed.status,0,listed.stderr);const inputs=new Set(['packages/aios-native/go.mod','packages/aios-native/go.sum']);
  for(const pkg of objects(listed.stdout)){
    if(!pkg.Dir)continue;const relative=path.relative(root,pkg.Dir);
    if(!relative.replaceAll('\\','/').startsWith('packages/aios-native/'))continue;
    for(const key of ['GoFiles','CgoFiles','CFiles','HFiles','SFiles','SysoFiles','EmbedFiles'])for(const name of pkg[key]||[]){
      const actual=path.resolve(pkg.Dir,name),relativeFile=path.relative(root,actual).replaceAll('\\','/');
      // go list -test also emits SDK-generated _testmain.go in the compiler
      // cache. It is not a repository module input or product substitution.
      if(relativeFile.startsWith('packages/aios-native/'))inputs.add(relativeFile);
    }
  }
  return [...inputs].sort().map(relative=>({path:relative,sha256:sha(path.join(root,relative))}));
}
try{
  const inventory=JSON.parse(fs.readFileSync(path.join(directory,'guard-inventory.json'))),cases=JSON.parse(fs.readFileSync(path.join(directory,'guard-cases.json')));
  assert.equal(inventory.kind,'memo.guard.public-regression-inventory.v1');assert.equal(cases.length,2);
  assert.equal(inventory.originalLeaves.length,37);assert.equal(inventory.guardLeaves.length,2);assert.equal(inventory.expected.length,41);
  for(const fixture of inventory.frozenFixtures)assert.equal(sha(path.join(root,fixture.path)),fixture.sha256,'frozen fixture changed '+fixture.path);
  const ownBefore=sha(fileURLToPath(import.meta.url)),inventoryBefore=sha(path.join(directory,'guard-inventory.json'));
  owned=fs.mkdtempSync(path.join(os.tmpdir(),'aios-memo-guard-check-'));
  const env={...process.env,GOTOOLCHAIN:'local',GOWORK:'off',GOFLAGS:'-mod=readonly',CGO_ENABLED:'0',GOPROXY:'off',GOSUMDB:'off',MEMO_STORAGE_REPAIR_BINARY:'',TMPDIR:owned,TEMP:owned,TMP:owned};
  const sdk=run(['env','-json','GOROOT','GOVERSION','GOHOSTOS','GOHOSTARCH'],30000,env);assert.equal(sdk.status,0,sdk.stderr);
  const facts=JSON.parse(sdk.stdout),version=/^go(\d+)\.(\d+)(?:\.|$)/u.exec(facts.GOVERSION);assert.ok(version&&(+version[1]>1||+version[1]===1&&+version[2]>=25),'installed Go1.25+ required');
  sourceBefore=compilerInputs(env);
  const listed=run(['test','-mod=readonly','-list','.','./cmd/aios-native/cli/knowledge/tests/storage-repair'],120000,env);assert.equal(listed.status,0,listed.stderr);assert.equal(listed.stderr,'');
  const topTests=listed.stdout.split(/\r?\n/u).filter(line=>/^Test[A-Za-z0-9_]+$/u.test(line)).sort();assert.deepEqual(topTests,inventory.parents.toSorted(),'top-level selection omission');
  const actual=run(['test','-mod=readonly','-json','-count=1','-timeout=150s','-run','^(TestMemoRepairRegression|TestMemoRepairGuardLinks)$','./cmd/aios-native/cli/knowledge/tests/storage-repair'],240000,env);
  actualGoStdout=actual.stdout;actualGoStderr=actual.stderr;
  process.stdout.write(actual.stdout);if(actual.stderr)writeStderr(actual.stderr);
  assert.equal(actual.stderr,'','fixture/compiler/cleanup emitted diagnostics');assert.ok([0,1].includes(actual.status),'unexpected Go test exit');
  const events=actual.stdout.split(/\r?\n/u).filter(Boolean).map(line=>JSON.parse(line));
  assert.ok(!events.some(e=>e.Action==='output'&&e.Output?.includes('INFRA:')),'fixture/compiler/permission/cleanup infrastructure failure');
  const starts=events.filter(e=>e.Test&&e.Action==='run').map(e=>e.Test),terminal=events.filter(e=>e.Test&&['pass','fail','skip'].includes(e.Action));
  assert.equal(new Set(starts).size,starts.length);assert.equal(new Set(terminal.map(e=>e.Test)).size,terminal.length);
  assert.deepEqual(starts.toSorted(),inventory.expected.toSorted());assert.deepEqual(terminal.map(e=>e.Test).toSorted(),inventory.expected.toSorted());assert.ok(!terminal.some(e=>e.Action==='skip'),'skipped contract');
  for(const id of ['TestMemoRepairRegression',...inventory.originalLeaves])assert.equal(terminal.find(e=>e.Test===id)?.Action,'pass','original37/control failure '+id);
  for(const id of inventory.guardLeaves)for(const backend of ['oracle','public','main'])assert.equal(events.filter(e=>e.Test===id&&e.Action==='output'&&e.Output.includes('EVIDENCE backend='+backend+' ')).length,1,'missing public backend '+id+' '+backend);
  const failures=terminal.filter(e=>e.Action==='fail'),guardFailures=failures.filter(e=>inventory.guardLeaves.includes(e.Test));
  assert.ok(failures.every(e=>e.Test==='TestMemoRepairGuardLinks'||inventory.guardLeaves.includes(e.Test)),'unexpected failing test');
  for(const failure of guardFailures)assert.ok(events.some(e=>e.Test===failure.Test&&e.Action==='output'&&e.Output.includes('CONTRACT_FAILURE:')),'guard failed without an observed public contract assertion');
  assert.equal(actual.status,guardFailures.length?1:0);assert.equal(failures.some(e=>e.Test==='TestMemoRepairGuardLinks'),guardFailures.length>0);
  sourceAfter=compilerInputs(env);assert.deepEqual(sourceAfter,sourceBefore,'actual compiler input drift');
  for(const fixture of inventory.frozenFixtures)assert.equal(sha(path.join(root,fixture.path)),fixture.sha256,'fixture drift '+fixture.path);
  assert.equal(sha(fileURLToPath(import.meta.url)),ownBefore);assert.equal(sha(path.join(directory,'guard-inventory.json')),inventoryBefore);
  const leaked=fs.readdirSync(owned).filter(name=>name.startsWith('aios-memo-repair-main-'));assert.deepEqual(leaked,[],'owned TestMain binary directory leaked');
  exit=guardFailures.length?1:0;
}catch(error){writeStderr('INFRA: '+error.stack+'\n');exit=2;}
finally{
  if(owned){try{fs.rmSync(owned,{recursive:true,force:true});assert.equal(fs.existsSync(owned),false);}catch(error){writeStderr('INFRA: checker cleanup: '+error.stack+'\n');exit=2;}}
  const summary={kind:'memo.guard.public-regression-result.v1',exit,meaning:exit===0?'all-positive-contracts-pass':exit===1?'existing-directory-link-public-contract-failure':'infrastructure-or-unexpected-control-failure',sourceBefore,sourceAfter,sourceUnchanged:JSON.stringify(sourceBefore)===JSON.stringify(sourceAfter),records:records.map(r=>({...r,stdout:r.command.includes('-json')&&r.command.includes('-deps')?'[compiler inventory parsed]':r.command.includes('-json')&&r.command.includes('test')?'[raw Go JSON emitted above]':r.stdout})),ownedTempRemoved:!owned||!fs.existsSync(owned),rootBinaryUsed:false,productSubstitution:false};
  try{persistPublicRun(summary);}catch(error){
    writeStderr('INFRA: public run observation write: '+error.stack+'\n');
    exit=2;summary.exit=2;summary.meaning='infrastructure-or-unexpected-control-failure';
  }
  process.stdout.write(JSON.stringify(summary)+'\n');
}
process.exitCode=exit;
