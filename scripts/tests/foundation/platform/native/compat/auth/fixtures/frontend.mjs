import assert from 'node:assert/strict';
import {spawn} from 'node:child_process';
import {copyFile,mkdir,readFile} from 'node:fs/promises';
import path from 'node:path';
import {fileURLToPath} from 'node:url';
import {authenticateArtifact,nativeName,ownedRoot,sha256,unavailable} from './artifact.mjs';
import {root as projectRoot} from '../../../mcp-client.mjs';

function safe(condition,message){assert.ok(condition,message);}

export async function run(executable,args,{cwd,env=process.env}={}){
  const child=spawn(executable,args,{cwd,env,windowsHide:true,stdio:['ignore','pipe','pipe']});
  let stdout='',stderr='',spawnError=false;
  child.stdout.on('data',chunk=>stdout+=chunk);child.stderr.on('data',chunk=>stderr+=chunk);
  child.on('error',()=>{spawnError=true;});
  const timer=setTimeout(()=>child.kill(),20000);
  const code=await new Promise(resolve=>child.on('close',resolve));clearTimeout(timer);
  safe(!spawnError,'Owned test process could not start');return {code,stdout,stderr};
}

export async function stageFrontend(t){
  const root=ownedRoot(t,'aios-auth-frontend-');
  for(const relative of ['scripts/aios-cred.mjs','scripts/lib/foundation/platform/native-runtime.mjs']){
    const destination=path.join(root,relative);await mkdir(path.dirname(destination),{recursive:true});await copyFile(path.join(projectRoot,relative),destination);
  }
  const frontend=path.join(root,'scripts','aios-cred.mjs');
  const env={...process.env,HOME:root,USERPROFILE:root,TEMP:root,TMP:root};
  for(const name of Object.keys(env))if(name.startsWith('AIOS_CRED_'))delete env[name];
  return {root,frontend,env,invoke:args=>run(process.execPath,[frontend,...args],{cwd:root,env})};
}

export async function installForwarder(t){
  const staged=await stageFrontend(t),binary=path.join(staged.root,'dist','native',nativeName);
  await mkdir(path.dirname(binary),{recursive:true});
  const source=fileURLToPath(new URL('./forwarder.go',import.meta.url));
  const built=await run('go',['build','-o',binary,source],{cwd:staged.root,env:{...process.env,GOTOOLCHAIN:'go1.25.0',CGO_ENABLED:'0',GOWORK:'off',GOFLAGS:'-mod=readonly'}});
  safe(built.code===0,'Synthetic literal-argv fixture did not compile');
  const artifact=authenticateArtifact(staged.root);return {...staged,artifact,synthetic:true};
}

export async function verifyRealFrontend(t,{binary,expectedSha256}){
  safe(process.platform!=='darwin','Actual credential CLI job requires Windows/Linux; Darwin Keychain needs separate clean authorized job');
  safe(typeof binary==='string'&&path.isAbsolute(binary)&&/^[0-9a-f]{64}$/.test(expectedSha256||''),'Actual native job requires explicit absolute binary and SHA256');
  safe(sha256(await readFile(binary))===expectedSha256,'Parent native artifact hash changed');
  const staged=await stageFrontend(t),destination=path.join(staged.root,'dist','native',nativeName);
  await mkdir(path.dirname(destination),{recursive:true});await copyFile(binary,destination);
  await copyFile(path.join(path.dirname(binary),'capabilities.json'),path.join(path.dirname(destination),'capabilities.json'));
  const manifest=JSON.parse(await readFile(path.join(path.dirname(destination),'capabilities.json'),'utf8'));
  safe(manifest.binarySha256===expectedSha256&&manifest.services.includes('auth')&&manifest.commands.includes('cred'),'Actual artifact lacks bound Auth+cred capability');
  const cases=[
    {args:['set','jimeng','default','synthetic-operator-value'],stderr:`error: macOS Keychain is unavailable on this platform.\n`},
    {args:['get','jimeng'],stderr:`error: macOS Keychain is unavailable on this platform.\n`},
    {args:['list'],stderr:`error: macOS Keychain is unavailable on this platform.\n`},
    {args:['delete','jimeng'],stderr:`error: macOS Keychain is unavailable on this platform.\n`},
    {args:['set-username','jimeng','synthetic-username'],stderr:`error: macOS Keychain is unavailable on this platform.\n`},
    {args:[],stderr:'error: unknown subcommand: undefined\nUsage: aios cred <set|get|list|delete|set-username>\n'},
    {args:['other'],stderr:'error: unknown subcommand: other\nUsage: aios cred <set|get|list|delete|set-username>\n'},
    ...[['set','<site> <account> <password>'],['get','<site> [account]'],['delete','<site> [account]'],['set-username','<site> <username>']].map(([name,usage])=>({args:[name],stderr:`error: Usage: aios cred ${name} ${usage}\n`})),
  ];
  for(const item of cases){
    const direct=await run(destination,['cred',...item.args],{cwd:staged.root,env:staged.env});
    const frontend=await staged.invoke(item.args);
    safe(direct.code===1&&direct.stdout===''&&direct.stderr===item.stderr,'Actual native CLI expected status/output differs');
    safe(frontend.code===direct.code&&frontend.stdout===direct.stdout&&frontend.stderr===direct.stderr,'Standalone frontend did not exactly propagate native output/status');
  }
  safe(sha256(await readFile(binary))===expectedSha256,'Source native artifact changed during copy-only acceptance');
  return {root:staged.root,binary:destination,binarySha256:expectedSha256,cases:cases.length,fiveVerbs:true,platformFactory:'honest-unavailable',sourceBinaryUnchanged:true};
}

export const unavailableStderr=`error: ${unavailable}\n`;
