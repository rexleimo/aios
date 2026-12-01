// Oracle preload only. Actual scripts/aios.mjs remains the public parser/dispatch.
import fs from 'node:fs';
import path from 'node:path';
import crypto from 'node:crypto';
import net from 'node:net';
import tls from 'node:tls';
import childProcess from 'node:child_process';
import { registerHooks,syncBuiltinESMExports } from 'node:module';
import { fileURLToPath } from 'node:url';

const original={read:fs.readFileSync,write:fs.writeFileSync};
const owned=path.dirname(process.cwd()),script=path.resolve(process.argv[1]||'');
if(path.basename(script)!=='aios.mjs'||path.basename(path.dirname(script))!=='scripts')throw Error('guard requires fixed public Node script');
const root=path.dirname(path.dirname(script)),marker=JSON.parse(original.read(path.join(owned,'.learning-public-owner.json')));
if(marker.directory!==owned)throw Error('Node oracle ownership mismatch');
const attempts=[],loaded=new Map(),writes=[];
const inside=(base,p)=>{const r=path.relative(base,path.resolve(p));return r!== '..'&&!r.startsWith('..'+path.sep)&&!path.isAbsolute(r);};
function deny(kind){return ()=>{attempts.push(kind);throw Error('inert public oracle forbids '+kind);};}
globalThis.fetch=deny('fetch');net.connect=deny('net.connect');net.createConnection=deny('net.createConnection');net.Socket.prototype.connect=deny('Socket.connect');
net.Server.prototype.listen=deny('net.listen');tls.connect=deny('tls.connect');
for(const k of ['spawn','spawnSync','exec','execSync','execFile','execFileSync','fork'])childProcess[k]=deny('child_process.'+k);
for(const k of ['writeFileSync','appendFileSync','mkdirSync','rmSync','unlinkSync','renameSync','copyFileSync']){const fn=fs[k];fs[k]=(...a)=>{
  const targets=k==='renameSync'||k==='copyFileSync'?[a[0],a[1]]:[a[0]];for(const p of targets)if(!inside(owned,p)){attempts.push('outside-owned-write');throw Error('oracle write escaped');}
  writes.push({method:k,paths:targets.map(p=>path.resolve(p))});return fn(...a);};}
for(const k of ['writeFile','appendFile','mkdir','rm','unlink','rename','copyFile']){const fn=fs.promises[k];fs.promises[k]=async(...a)=>{
  const targets=k==='rename'||k==='copyFile'?[a[0],a[1]]:[a[0]];for(const p of targets)if(!inside(owned,p)){attempts.push('outside-owned-write');throw Error('oracle async write escaped');}
  writes.push({method:k,paths:targets.map(p=>path.resolve(p))});return fn(...a);};}
syncBuiltinESMExports();
registerHooks({load(url,context,next){const result=next(url,context);if(url.startsWith('file:')){const p=fileURLToPath(url);const b=original.read(p);loaded.set(p,{path:p,sha256:crypto.createHash('sha256').update(b).digest('hex')});}return result;}});
process.once('exit',()=>original.write(path.join(owned,`guard-${process.pid}.json`),JSON.stringify({attempts,writes,loaded:[...loaded.values()],publicScript:script,root,networkBlocked:true,nestedProcessBlocked:true}),{flag:'wx'}));
