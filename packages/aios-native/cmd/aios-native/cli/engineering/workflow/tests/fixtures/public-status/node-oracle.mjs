import fs from 'node:fs';
import path from 'node:path';
import assert from 'node:assert/strict';
import { fileURLToPath,pathToFileURL } from 'node:url';
import { isolatedEnvironment } from './environment.mjs';
import { runOwned } from './process.mjs';
import { file,hash,tree } from './snapshot.mjs';

export async function calibrateNode(root,owned){
 const shadow=path.join(owned.directory,'source'),workspace=path.join(owned.directory,'workspace');
 fs.mkdirSync(path.join(shadow,'scripts'),{recursive:true});fs.mkdirSync(workspace);
 const seeds=['scripts/aios.mjs','package.json','VERSION'];
 for(const relative of seeds){const target=path.join(shadow,relative);fs.mkdirSync(path.dirname(target),{recursive:true});fs.writeFileSync(target,fs.readFileSync(path.join(root,relative)),{flag:'wx'});}
 const loader=path.join(owned.directory,'node-loader.mjs');
 fs.copyFileSync(fileURLToPath(new URL('./node-loader.mjs',import.meta.url)),loader,fs.constants.COPYFILE_EXCL);
 fs.writeFileSync(path.join(owned.directory,'shadow-config.json'),JSON.stringify({sourceRoot:root,shadowRoot:shadow,ownedRoot:owned.directory}),{flag:'wx'});
 const env=isolatedEnvironment(owned.directory,workspace),before=tree(workspace),stateBefore=tree(env.HOME);
 // Node permission model confines all writes. No package manager, init, child or network.
 const args=['--permission','--allow-fs-read='+root,'--allow-fs-read='+owned.directory,'--allow-fs-read='+process.execPath,'--allow-fs-write='+owned.directory,'--import',pathToFileURL(loader).href,path.join(shadow,'scripts/aios.mjs'),'plan','status','--json'];
 const processResult=await runOwned(owned,process.execPath,args,workspace,env,45000);
 const closureFile=path.join(owned.directory,'node-closure.jsonl');
 const trace=fs.existsSync(closureFile)?fs.readFileSync(closureFile,'utf8').trim().split(/\r?\n/).filter(Boolean).map(line=>JSON.parse(line)):[];
 const sources=new Map(seeds.map(relative=>[relative,file(root,relative)]));
 for(const row of trace.filter(row=>row.event==='copied-source'))sources.set(row.path,{path:row.path,sha256:row.sha256,bytes:row.bytes});
 const inputs=[...sources.values()].sort((a,b)=>a.path<b.path?-1:1);
 for(const item of inputs)assert.equal(file(root,item.path).sha256,item.sha256,'source changed during exact-source oracle: '+item.path);
 const result={process:processResult,filesBefore:before,filesAfter:tree(workspace),stateBefore,stateAfter:tree(env.HOME),inputs,trace,node:{path:process.execPath,sha256:hash(fs.readFileSync(process.execPath)),version:process.version},sandbox:{writePermissionRoot:owned.directory,syntheticHome:env.HOME,workspace,networkAndChildProcessesDenied:true},actualPublicRoute:'scripts/aios.mjs -> Commander/parsePlanArgs -> createAiosDispatch(plan) -> runPlanCommand(status)',nativeExecution:false,receipt:null};
 if(processResult.exitCode!==0){const error=Object.assign(new Error('actual Node public calibration process failed: '+processResult.stderr.slice(0,600)),{code:'NODE_ORACLE_INFRASTRUCTURE',observation:result});throw error;}
 assert.equal(processResult.signal,null);assert.equal(processResult.stderr,'');
 assert.deepEqual(JSON.parse(processResult.stdout),{active:null});assert.deepEqual(result.filesAfter,before);assert.deepEqual(result.stateAfter,stateBefore);
 assert(!trace.some(row=>row.event==='forbidden-network-or-child-process'));
 return result;
}
