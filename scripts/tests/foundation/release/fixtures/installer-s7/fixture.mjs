import fs from 'node:fs';
import path from 'node:path';
import os from 'node:os';
import crypto from 'node:crypto';
import assert from 'node:assert/strict';
import {spawnSync} from 'node:child_process';
export const ps='C:/Windows/System32/WindowsPowerShell/v1.0/powershell.exe';
export const installer=path.join(process.cwd(),'scripts/aios-install.ps1');
const quote=s=>"'"+s.replaceAll("'","''")+"'";
export function put(root,rel,value){const f=path.join(root,rel);fs.mkdirSync(path.dirname(f),{recursive:true});fs.writeFileSync(f,value);return f;}
export function inventory(root){
 const rows=[];
 function walk(dir){for(const e of fs.readdirSync(dir,{withFileTypes:true})){const f=path.join(dir,e.name),relative=path.relative(root,f).replaceAll('\\','/');if(e.isDirectory()){rows.push({path:relative,directory:true});walk(f);}else rows.push({path:relative,sha256:crypto.createHash('sha256').update(fs.readFileSync(f)).digest('hex')});}}
 walk(root);return rows.sort((a,b)=>a.path.localeCompare(b.path));
}
export function fixture({scenario='success',existing=true,shipped=false,oneLiner=false}={}){
 const root=fs.mkdtempSync(path.join(os.tmpdir(),'aios-s7-public-')),pkg=path.join(root,'package/aios'),install=path.join(root,'installed'),asset=path.join(root,'aios.zip');
 put(pkg,'VERSION','synthetic-candidate\n');
 put(pkg,'scripts/install-contextdb-shell.ps1',scenario==='postinstall-error'?"throw 'synthetic post-install failure'\n":"[IO.File]::WriteAllText((Join-Path (Split-Path -Parent $PSScriptRoot) 'postinstall.txt'), 'ran')\n");
 if(shipped)put(pkg,'.aios/shipped.txt','replace-this-preserved-destination');
 if(existing){
  put(install,'.aios/memo/user.json','{"user":"edits"}');
  put(install,'.browser-profiles/user.txt','original-user-bytes!');
  put(install,'mcp-server/.browser-profiles/hidden/.state','hidden-data');
  put(install,'config/browser-profiles.json','{"profile":"user"}');
  put(install,'old-runtime.txt','old');
  fs.mkdirSync(path.join(install,'.aios/empty'),{recursive:true});
  put(install,'.aios/空 [literal].txt','unicode-content');
 }
 const before=existing?inventory(install):[];
 const env={...process.env,TEMP:root,TMP:root,PSModuleAnalysisCachePath:path.join(root,'module-cache'),AIOS_SKIP_UI:'1'};
 const zip=spawnSync(ps,['-NoProfile','-NonInteractive','-Command',`Compress-Archive -LiteralPath ${quote(pkg)} -DestinationPath ${quote(asset)} -Force`],{env,encoding:'utf8',timeout:20000,windowsHide:true});assert.equal(zip.status,0,zip.stderr);
 const result=spawnSync(ps,['-NoProfile','-NonInteractive','-ExecutionPolicy','Bypass','-File',path.join(import.meta.dirname,'invoke.ps1'),'-Installer',installer,'-InstallDir',install,'-Asset',asset,'-Scenario',scenario,...(oneLiner?['-OneLiner']:[])],{cwd:root,env,encoding:'utf8',timeout:30000,windowsHide:true,maxBuffer:2*1024*1024});
 assert.ok(!result.error,result.error?.message);
 const retired=fs.readdirSync(root).filter(n=>n.startsWith('installed.retired-')).map(n=>path.join(root,n));
 const captured={scenario,root,install,asset,retired,before,status:result.status,stdout:result.stdout,stderr:result.stderr};
 fs.writeFileSync(path.join(root,'observation.json'),JSON.stringify(captured,null,2)+'\n');
 console.log(JSON.stringify({scenario,root,status:result.status,retired:retired.length,stdout:result.stdout,stderr:result.stderr}));
 return captured;
}
export function assertRecovery(r){
 assert.notEqual(r.status,0,'restore failure must exit nonzero');assert.equal(r.retired.length,1,'recovery tree retained');
 assert.deepEqual(inventory(r.retired[0]),r.before,'ALL original bytes and empty/hidden directories retained');
 const text=r.stdout+r.stderr;assert.match(text,/phase=restore/);assert.ok(text.includes(r.retired[0]),'public recovery location');
 assert.doesNotMatch(text,/\[ok\] Installed AIOS|this install is complete/);assert.equal(fs.existsSync(path.join(r.install,'postinstall.txt')),false,'postinstall not reached');assert.match(text,/S7_FIXTURE_FAULT=True/);
}
