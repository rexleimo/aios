import assert from 'node:assert/strict';
import fs from 'node:fs';
import path from 'node:path';
import { spawnSync } from 'node:child_process';
import { fileURLToPath, pathToFileURL } from 'node:url';
import { NativeMemoClient } from '../client.mjs';
import { createMemoProjections } from '../adapters/projections.mjs';

const executable=process.argv[2],frozen=process.env.AIOS_MEMO_ORACLE_ROOT;
assert.ok(executable&&frozen);
if(process.platform!=='win32'&&process.getuid?.()===0)throw new Error('BLOCKED: permission fixture requires effective Windows DACL or an unprivileged POSIX token');
const root=fs.mkdtempSync(path.join(process.env.TEMP,'memo-permission-'));
const source=await import(pathToFileURL(path.join(frozen,'scripts/lib/memory/memo/care/hygiene.mjs')));
const acl=fileURLToPath(new URL('./file-denial.ps1',import.meta.url));
function permission(file,mode){
  if(process.platform==='win32'){
    const result=spawnSync('powershell',['-NoProfile','-File',acl,file,mode],{windowsHide:true,encoding:'utf8',timeout:10000});
    assert.equal(result.error,undefined);assert.equal(result.status,0,result.stderr);
  }else fs.chmodSync(file,mode==='deny'?0o444:0o644);
}
let assertions=0;const observations=[];
try{
  for(const mode of ['source-api','native-api','source-cli','native-cli']){
    const workspace=path.join(root,mode),folder=path.join(workspace,'.aios/context-db/sessions/live');fs.mkdirSync(folder,{recursive:true});
    const live=path.join(folder,'l2-events.jsonl'),control=path.join(folder,'write-control');fs.writeFileSync(live,'old1\nold2\nkeep\n');fs.writeFileSync(control,'control');
    const env={...process.env,AIOS_PROJECT_ROOT:workspace,AIOS_HOME:path.join(workspace,'home'),AIOS_PROJECT_STATE_DIR:'',AIOS_NO_WORKSPACE_REGISTRY:'1'};
    const client=new NativeMemoClient({executable,cwd:workspace,environment:env});
    const native=createMemoProjections(client,{sourceRoot:frozen}).namespace('care/hygiene.mjs');
    let denied=false;
    try{
      permission(control,'deny');permission(live,'deny');
      assert.throws(()=>fs.writeFileSync(control,'forbidden'),error=>['EPERM','EACCES'].includes(error.code));assertions++;
      const invoke=async()=>{
        if(mode.endsWith('api'))return(mode.startsWith('source')?source:native).rotateSessionEvents(workspace,{maxEvents:1,now:new Date('2026-01-02T00:00:00.000Z'),env});
        const result=spawnSync(mode.startsWith('source')?process.execPath:executable,mode.startsWith('source')?[path.join(frozen,'scripts/aios.mjs'),'memo','hygiene','--rotate-events','--max-events','1','--json','--workspace',workspace]:['cli','memo','hygiene','--rotate-events','--max-events','1','--json','--workspace',workspace],{cwd:workspace,env,encoding:'utf8',timeout:15000,windowsHide:true});
        assert.equal(result.error,undefined);assert.equal(result.signal,null);return result;
      };
      let failure,value;
      try{value=await invoke()}catch(error){if(mode.endsWith('cli'))throw error;failure={name:error.name,message:error.message,own:{...error}};denied=true}
      if(mode.endsWith('cli')){assert.equal(value.status,1);failure={status:value.status,stderr:value.stderr};denied=true}
      assert.equal(denied,true);assert.equal(fs.readFileSync(live,'utf8'),'old1\nold2\nkeep\n');assertions+=2;
      const archives=()=>fs.readdirSync(folder).filter(name=>/^l2-events\.archive-.*\.jsonl$/u.test(name));
      assert.equal(archives().length,1);assert.equal(fs.readFileSync(path.join(folder,archives()[0]),'utf8'),'old1\nold2\n');assertions+=2;
      permission(live,'restore');permission(control,'restore');
      const retry=await invoke();if(mode.endsWith('cli'))assert.equal(retry.status,0,retry.stderr);
      assert.equal(fs.readFileSync(live,'utf8'),'keep\n');assert.equal(archives().sort().map(name=>fs.readFileSync(path.join(folder,name),'utf8')).join(''),'old1\nold2\nold1\nold2\n');assertions+=2;
      observations.push({mode,realDenial:true,archiveAppendedBeforeLiveFailure:true,livePreserved:true,retrySucceeded:true,failure});
    }finally{
      for(const file of [live,control])if(fs.existsSync(file+'.fixture-dacl')||process.platform!=='win32')permission(file,'restore');
      await client.dispose();
    }
  }
}finally{fs.rmSync(root,{recursive:true,force:true})}
console.log(JSON.stringify({status:'PASS',scenario:'MR.OS.permission-archive-write-failure',platform:process.platform,assertions,observations,canonicalReceipt:false}));
