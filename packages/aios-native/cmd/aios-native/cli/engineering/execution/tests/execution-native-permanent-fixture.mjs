// Closed fake Codex plus live descendant. No AIOS business, model/network/credential access.
import fs from 'node:fs';
import path from 'node:path';
import {spawn} from 'node:child_process';
import {once} from 'node:events';
import crypto from 'node:crypto';
import {fileURLToPath,pathToFileURL} from 'node:url';
import {hash,delay} from './execution-native-permanent-io.mjs';

export const prompt='synthetic managed single-turn fixture';
export const reply='SYNTHETIC_REPLY:EXEC_NATIVE_PUBLIC_SINGLE_V1';
function context() {
  const directory=process.env.EXEC_PUBLIC_ROOT,nonce=process.env.EXEC_PUBLIC_NONCE;
  if(!directory||!nonce||!path.basename(directory).startsWith('execution-native-permanent-'))throw new Error('owned closed fixture context required');
  const marker=JSON.parse(fs.readFileSync(path.join(directory,'.owner.json'),'utf8'));
  if(marker.nonce!==nonce)throw new Error('fixture nonce mismatch');return {directory,nonce};
}
async function waitFile(file,nonce,ms) {
  const until=Date.now()+ms;
  do{if(fs.existsSync(file)){if(JSON.parse(fs.readFileSync(file,'utf8')).nonce!==nonce)throw new Error('fixture release/stop nonce mismatch');return;}await delay(30);}while(Date.now()<until);
  throw new Error('fixture release timeout');
}
export async function clientMain() {
  const {directory,nonce}=context(),invocationId=crypto.randomUUID();
  fs.writeFileSync(path.join(directory,'invocation-'+invocationId+'.json'),JSON.stringify({nonce,invocationId,pid:process.pid,argv:process.argv.slice(2)}),{flag:'wx',mode:0o600});
  const stdin=fs.readFileSync(0);
  fs.writeFileSync(path.join(directory,'client.stdin.bin'),stdin,{flag:'wx',mode:0o600});
  // Windows libuv otherwise attaches its own kill-on-close job to Node's child.
  // DETACHED_PROCESS is not BREAKAWAY_FROM_JOB: the native owner's outer Job still applies.
  // POSIX stays in the inherited process group so the real owner can join it.
  const leaf=spawn(process.execPath,[path.join(directory,'owned-leaf.mjs')],{env:process.env,stdio:['ignore','ignore','ignore','ipc'],windowsHide:true,detached:process.platform==='win32'});
  const [ready]=await once(leaf,'message');
  if(ready.nonce!==nonce||ready.pid!==leaf.pid)throw new Error('leaf readiness mismatch');
  const record={schemaVersion:1,nonce,invocationId,pid:process.pid,ppid:process.ppid,leafPid:leaf.pid,argv:process.argv.slice(2),cwd:process.cwd(),
    stdinBytes:stdin.length,stdinSHA256:hash(stdin),marker:process.env.EXEC_PUBLIC_MARKER,stdout:reply,stderr:'',
    PATH:process.env.PATH,workspace:process.env.AIOS_WORKSPACE_ROOT};
  fs.writeFileSync(path.join(directory,'.client.pending'),JSON.stringify(record),{flag:'wx',mode:0o600});
  fs.renameSync(path.join(directory,'.client.pending'),path.join(directory,'client.json'));
  await waitFile(path.join(directory,'release.json'),nonce,15000);
  fs.writeFileSync(path.join(directory,'client.stdout.bin'),reply,{flag:'wx',mode:0o600});
  leaf.disconnect();leaf.unref();process.stdout.write(reply); // Native owner must join the surviving descendant.
}
export async function leafMain() {
  const {directory,nonce}=context();process.send({nonce,pid:process.pid});
  try{await waitFile(path.join(directory,'stop.json'),nonce,45000);}catch(error){
    fs.writeFileSync(path.join(directory,'leaf-self-deadline.json'),JSON.stringify({nonce,reason:error.message}),{flag:'wx'});
  }
}
export function stage(owned) {
  const directory=owned.directory;
  for(const name of ['bin','workspace','caller','home','appdata','local'])fs.mkdirSync(path.join(directory,name));
  const fixture=path.join(directory,'execution-native-permanent-fixture.mjs'),io=path.join(directory,'execution-native-permanent-io.mjs');
  fs.copyFileSync(fileURLToPath(import.meta.url),fixture);fs.copyFileSync(fileURLToPath(new URL('./execution-native-permanent-io.mjs',import.meta.url)),io);
  const uri=JSON.stringify(pathToFileURL(fixture).href);
  fs.writeFileSync(path.join(directory,'codex-client.mjs'),`import {clientMain} from ${uri};await clientMain();\n`);
  fs.writeFileSync(path.join(directory,'owned-leaf.mjs'),`import {leafMain} from ${uri};await leafMain();\n`);
  fs.writeFileSync(path.join(directory,'bin/codex.cmd'),`@echo off\r\n"${process.execPath}" "${path.join(directory,'codex-client.mjs')}" %*\r\n`);
  fs.writeFileSync(path.join(directory,'bin/codex'),`#!${process.execPath}\nimport {clientMain} from ${uri};await clientMain();\n`,{mode:0o700});
  let osPath;
  if(process.platform==='win32')osPath=path.join(process.env.SystemRoot,'System32');
  else{osPath=path.join(directory,'os-essential');fs.mkdirSync(osPath);fs.copyFileSync(fs.realpathSync('/bin/sh'),path.join(osPath,'sh'));}
  const env={PATH:path.join(directory,'bin')+path.delimiter+osPath,PATHEXT:'.COM;.EXE;.BAT;.CMD',
    HOME:path.join(directory,'home'),USERPROFILE:path.join(directory,'home'),APPDATA:path.join(directory,'appdata'),LOCALAPPDATA:path.join(directory,'local'),
    TEMP:directory,TMP:directory,TMPDIR:directory,AIOS_PROJECT_ROOT:path.join(directory,'workspace'),AIOS_WORKSPACE_ROOT:path.join(directory,'workspace'),
    AIOS_PROJECT_STATE_DIR:path.join(directory,'workspace/.aios'),AIOS_CODEMAP_AUTO_INSTALL:'0',AIOS_INTERCEPTION_LOG:'0',
    EXEC_PUBLIC_ROOT:directory,EXEC_PUBLIC_NONCE:owned.nonce,EXEC_PUBLIC_MARKER:'closed-synthetic-codex-v1'};
  if(process.platform==='win32'){env.SystemRoot=process.env.SystemRoot;env.WINDIR=process.env.SystemRoot;env.COMSPEC=path.join(osPath,'cmd.exe');}
  return {env,fixture,caller:path.join(directory,'caller'),workspace:path.join(directory,'workspace'),directory,
    args:['cli','ctx-agent','--agent','codex-cli','--workspace',path.join(directory,'workspace'),'--route','single','--prompt',prompt,
      '--no-bootstrap','--no-checkpoint','--no-continuity-summary']};
}
