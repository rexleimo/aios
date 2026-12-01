// Future permanent maintenance/tests/protocol-check.mjs, GREEN admission only.
// Exact-source Temp execution allows same-package tests without a ninth owner entry.
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import {fileURLToPath} from 'node:url';
import {spawnSync} from 'node:child_process';
import {createHash} from 'node:crypto';
const here=path.dirname(fileURLToPath(import.meta.url));let root=here;
while(!fs.existsSync(path.join(root,'packages/aios-native/go.mod'))){const up=path.dirname(root);if(up===root)throw Error('Source root missing');root=up;}
const source=path.join(root,'packages/aios-native/internal/memory/store/maintenance');
const template=path.join(here,'protocol.go.txt');
const approved=process.platform==='win32'?'C:/Users/Administrator/AppData/Local/Temp/opencode':os.tmpdir();
let temp,exit=2;const result={kind:'memo.storage.private-protocol-admission.v1',implementationSubstitution:false};
const hash=file=>createHash('sha256').update(fs.readFileSync(file)).digest('hex');
const files=dir=>fs.readdirSync(dir,{withFileTypes:true}).flatMap(e=>e.isDirectory()?files(path.join(dir,e.name)):[path.join(dir,e.name)]);
try{
  if(!fs.existsSync(path.join(source,'locks.go')))throw Error('GREEN-only seam unavailable: current native maintenance owner does not exist');
  temp=fs.mkdtempSync(path.join(approved,'memo-storage-test-protocol-'));result.source=files(source).map(f=>({path:path.relative(root,f),sha256:hash(f)}));
  fs.cpSync(path.join(root,'packages/aios-native'),path.join(temp,'packages/aios-native'),{recursive:true});fs.cpSync(path.join(root,'scripts/lib'),path.join(temp,'scripts/lib'),{recursive:true});fs.cpSync(path.join(root,'dist/native/icu'),path.join(temp,'dist/native/icu'),{recursive:true});
  fs.copyFileSync(template,path.join(temp,'packages/aios-native/internal/memory/store/maintenance/protocol_test.go'));
  const env={...process.env,GOTOOLCHAIN:'go1.25.0',AIOS_NO_WORKSPACE_REGISTRY:'1',AIOS_ICU_LIBRARY_DIR:path.join(temp,'dist/native/icu',process.platform==='win32'?'win32-x64':'linux-x64'),TEMP:temp,TMP:temp,TMPDIR:temp};const run=spawnSync('go',['test','-json','-count=1','-timeout=35s','-run','^TestStorage(RepairProtocol|InspectionNumericDTO|DerivedPartialFailure)$','./internal/memory/store/maintenance'],{cwd:path.join(temp,'packages/aios-native'),env,encoding:'utf8',timeout:45000,maxBuffer:16*1024*1024});
  result.run={status:run.status,stdout:run.stdout,stderr:run.stderr,error:run.error?.message};if(run.error||run.status===null)throw Error('Protocol execution infrastructure failure');
  const events=run.stdout.split(/\r?\n/).filter(Boolean).map(l=>JSON.parse(l));const leaves=events.filter(e=>e.Test?.includes('/')&&['pass','fail','skip'].includes(e.Action));if(leaves.length!==31||leaves.some(e=>e.Action==='skip'))throw Error('Protocol leaf admission incomplete');
  result.leaves=leaves;for(const input of result.source)if(hash(path.join(root,input.path))!==input.sha256)throw Error('Source drift');exit=run.status===0?0:1;
}catch(error){result.infrastructureError=error.message;exit=2;}
finally{if(temp){fs.rmSync(temp,{recursive:true,force:true});result.cleaned=!fs.existsSync(temp)};result.exit=exit;console.log(JSON.stringify(result));process.exitCode=exit;}
