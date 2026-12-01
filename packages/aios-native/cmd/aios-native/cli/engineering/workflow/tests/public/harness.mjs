// Permanent destination: internal/engineering/workflow/tests/public/harness.mjs
import fs from 'node:fs';
import path from 'node:path';
import os from 'node:os';
import crypto from 'node:crypto';
import assert from 'node:assert/strict';
import { spawnSync } from 'node:child_process';
import { fileURLToPath,pathToFileURL } from 'node:url';

const sha=raw=>crypto.createHash('sha256').update(raw).digest('hex');
export function configuration(){
 const binary=process.env.AIOS_WORKFLOW_TEST_BINARY,proofFile=process.env.AIOS_WORKFLOW_TEST_BUILD_PROOF,sourceRoot=process.env.AIOS_WORKFLOW_TEST_SOURCE_ROOT;
 assert(binary&&proofFile&&sourceRoot,'HARNESS_PREREQUISITE: parent-admitted actual Go binary, build proof and source root required; missing prerequisites are not RED');
 assert(path.isAbsolute(binary)&&path.isAbsolute(proofFile)&&path.isAbsolute(sourceRoot));
 const proof=JSON.parse(fs.readFileSync(proofFile,'utf8'));
 assert.equal(sha(fs.readFileSync(binary)),proof.artifact?.binarySha256,'HARNESS_PREREQUISITE: binary/proof mismatch');
 assert.equal(proof.artifact?.manifest?.binarySha256,proof.artifact?.binarySha256,'HARNESS_PREREQUISITE: manifest/proof mismatch');
 assert(Array.isArray(proof.records)&&proof.records.length>=2&&proof.records.every(row=>row.exitCode===0&&!row.error),'HARNESS_PREREQUISITE: successful canonical production build records required');
 assert.deepEqual(proof.drift,[],'HARNESS_PREREQUISITE: build source drift');
 assert(Array.isArray(proof.inputs)&&proof.inputs.length,'HARNESS_PREREQUISITE: production input proof missing');
 for(const item of proof.inputs)assert.equal(sha(fs.readFileSync(path.join(sourceRoot,item.path))),item.sha256,'HARNESS_PREREQUISITE: source epoch mismatch '+item.path);
 for(const suffix of ['/cmd/aios-native/main.go','/cmd/aios-native/commands.go','/cmd/aios-native/cli/dispatch.go'])assert(proof.inputs.some(item=>item.path.endsWith(suffix)),'HARNESS_PREREQUISITE: actual main/CLI not bound');
 return {binary,sourceRoot,proof};
}
export function workspace(t){
 const dir=fs.mkdtempSync(path.join(os.tmpdir(),'aios-workflow-public-'));
 t.after(()=>fs.rmSync(dir,{recursive:true,force:true}));return dir;
}
export function invoke(root,args,options={}){
 const {binary,sourceRoot}=configuration();
 const loader=fileURLToPath(new URL('../fixtures/no-node-business.mjs',import.meta.url));
 const result=spawnSync(binary,['cli',...args],{cwd:root,encoding:'utf8',windowsHide:true,timeout:20000,maxBuffer:16*1024*1024,env:{...process.env,AIOS_PROJECT_ROOT:root,AIOS_ROOT_DIR:sourceRoot,NODE_OPTIONS:'--import='+pathToFileURL(loader).href,...options.env},input:options.input??''});
 assert(!result.error,'HARNESS_PROCESS_FAILURE: '+result.error?.message);assert.equal(result.signal,null);
 return result;
}
export function json(result,exit=0){assert.equal(result.status,exit,result.stderr);return JSON.parse(result.stdout);}
export function seed(root,value){
 const file=path.join(root,'.aios/planning/active.json');fs.mkdirSync(path.dirname(file),{recursive:true});
 fs.writeFileSync(file,typeof value==='string'?value:JSON.stringify(value)+'\n');return file;
}
export function tree(root){
 const result={};function visit(dir){for(const entry of fs.readdirSync(dir,{withFileTypes:true})){const absolute=path.join(dir,entry.name),rel=path.relative(root,absolute).replaceAll('\\','/');if(entry.isDirectory()){result[rel+'/']='directory';visit(absolute);}else if(entry.isFile())result[rel]=sha(fs.readFileSync(absolute));else result[rel]='other';}}
 visit(root);return result;
}
export function plan(root,...args){return invoke(root,['plan',...args]);}
export function start(root,id='public-scope'){
 return json(plan(root,'start','--title','Observable workflow fixture','--work-item',id,'--json'));
}
export const legacyPlan=version=>({schemaVersion:version,title:'Legacy',objective:'Keep public behavior',status:'active',relativePath:'docs/plans/legacy.md',createdAt:'2026-11-27T00:00:00.000Z',tasks:[{id:'one',title:'One',status:'pending'}],evidence:[],retained:{unicode:'\ud800',large:9007199254740992}});
