import { createHash, createHmac, randomBytes } from 'node:crypto';
import { spawn } from 'node:child_process';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { setTimeout as delay } from 'node:timers/promises';
import { repoRoot, locateProjectRoot } from '../../../../lib/data/capability.mjs';
import { resolveWorkspace } from '../../../../lib/config/workspaces.mjs';

const starting = new Map();
const known = new Map();
const alive = pid => {
  if (!Number.isSafeInteger(pid) || pid<1) return false;
  try { process.kill(pid,0); return true; } catch (e) { return e.code==='EPERM'; }
};

async function workspace(key, readOnly) {
  if (key==='current') return fs.realpathSync(repoRoot());
  if (typeof key!=='string'||!/^[a-f0-9]{12}$/.test(key)) return null;
  const cached=known.get(key);
  if (readOnly && cached?.until>Date.now()) return cached.path;
  const result=await resolveWorkspace({key,rootDir:repoRoot()});
  if (!result.ok) return null;
  const project=fs.realpathSync(result.workspace.path);
  known.set(key,{path:project,until:Date.now()+30000});
  return project;
}

function descriptor(dir,project) {
  try {
    const {pid,port,project:root}=JSON.parse(fs.readFileSync(path.join(dir,'owner.json'),'utf8'));
    if (!alive(pid) || root!==project || !Number.isInteger(port) || port<=0 || port>65535) return;
    if (String(pid)!==fs.readFileSync(path.join(dir,'instance','pid'),'utf8')) return;
    const key=fs.readFileSync(path.join(dir,'auth-token'),'utf8').trim();
    if (!key) return;
    return {base:'http://127.0.0.1:'+port,key};
  } catch { return; }
}

async function ensureHost(project,dir,pluginRoot) {
  const previous=descriptor(dir,project);
  if (previous) return previous;
  const lock=path.join(dir,'instance');
  const root=locateProjectRoot() || repoRoot();
  const script=path.join(root,'scripts','lib','bot','runtime','desk','host.mjs');
  if(!fs.existsSync(script)) throw new Error('missing-runtime');
  const env={...process.env};
  for (const name of ['AIOS_UI_TOKEN','AIOS_UI_PORT','NODE_OPTIONS','NODE_CHANNEL_FD','NEXT_PRIVATE_WORKER']) delete env[name];
  const child=spawn(process.execPath,[script,project,dir,pluginRoot],{
    env,cwd:os.homedir(),stdio:'ignore',detached:true,windowsHide:true,
  });
  let failed=false;
  child.on('error',()=>{failed=true;});
  child.unref();
  for(let attempt=0;attempt<170&&!failed;attempt++){
    await delay(100);
    const result=descriptor(dir,project);
    if(result) return result;
    if(child.exitCode && !fs.existsSync(lock)) break;
  }
  throw new Error('desk-unavailable');
}

export async function desktopRequest(key,command) {
  const project=await workspace(key,command.action==='state');
  if(!project) return {status:404,body:{error:'invalid-workspace'}};
  const root=process.env.AIOS_DESK_HOME || path.join(os.homedir(),'.aios','bot');
  const dir=path.join(root,'desks',createHash('sha256').update(project).digest('hex').slice(0,24));
  if(!starting.has(dir)) starting.set(dir,ensureHost(project,dir,root).finally(()=>starting.delete(dir)));
  const {base,key:token}=await starting.get(dir);
  const nonce=randomBytes(18).toString('hex');
  const probe=await fetch(base+'/health?challenge='+nonce,{cache:'no-store',redirect:'error',signal:AbortSignal.timeout(5000)});
  const signature=createHmac('sha256',token).update(nonce).digest('hex');
  if(!probe.ok || (await probe.json()).proof!==signature) throw new Error('unexpected-service');
  const response=await fetch(base+'/api/desk',{
    method:'POST',cache:'no-store',redirect:'error',signal:AbortSignal.timeout(45000),
    headers:{authorization:'Bearer '+token,'content-type':'application/json'},
    body:JSON.stringify(command),
  });
  return {status:response.status,body:await response.json()};
}
