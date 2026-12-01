// Test-only exact-source shadow loader, used only by fixed Node public status oracle.
import fs from 'node:fs';
import fsp from 'node:fs/promises';
import path from 'node:path';
import crypto from 'node:crypto';
import assert from 'node:assert/strict';
import { fileURLToPath,pathToFileURL } from 'node:url';
import { createRequire,registerHooks,syncBuiltinESMExports } from 'node:module';
import net from 'node:net';
import http from 'node:http';
import https from 'node:https';
import tls from 'node:tls';
import dns from 'node:dns';
import childProcess from 'node:child_process';
import http2 from 'node:http2';
import dgram from 'node:dgram';

const config=JSON.parse(fs.readFileSync(new URL('./shadow-config.json',import.meta.url)));
const {sourceRoot,shadowRoot,ownedRoot}=config;
assert.deepEqual(process.argv.slice(2),['plan','status','--json']);
assert.equal(path.resolve(process.argv[1]),path.join(shadowRoot,'scripts/aios.mjs'));
const original={read:fs.readFileSync.bind(fs),exists:fs.existsSync.bind(fs),stat:fs.statSync.bind(fs),lstat:fs.lstatSync.bind(fs),mkdir:fs.mkdirSync.bind(fs),write:fs.writeFileSync.bind(fs),append:fs.appendFileSync.bind(fs)};
const trace=path.join(ownedRoot,'node-closure.jsonl'),seen=new Set();
function log(value){original.append(trace,JSON.stringify(value)+'\n');}
function sourceFor(value){
 let candidate=value;if(candidate instanceof URL)candidate=fileURLToPath(candidate);if(typeof candidate!=='string')return null;
 const absolute=path.resolve(candidate);if(!absolute.startsWith(shadowRoot+path.sep))return null;
 return {absolute,relative:path.relative(shadowRoot,absolute),source:path.join(sourceRoot,path.relative(shadowRoot,absolute))};
}
function ensure(value){
 const row=sourceFor(value);if(!row||original.exists(row.absolute)||!original.exists(row.source))return;
 const stat=original.lstat(row.source);assert(!stat.isSymbolicLink(),'oracle source symlink requires explicit admission');
 if(stat.isDirectory()){original.mkdir(row.absolute,{recursive:true});return;}
 assert(stat.isFile());const bytes=original.read(row.source);original.mkdir(path.dirname(row.absolute),{recursive:true});original.write(row.absolute,bytes,{flag:'wx'});
 if(!seen.has(row.relative)){seen.add(row.relative);log({event:'copied-source',path:row.relative.replaceAll('\\','/'),sha256:crypto.createHash('sha256').update(bytes).digest('hex'),bytes:bytes.length});}
}
function packages(file){let dir=path.dirname(file);while(dir.startsWith(shadowRoot)){ensure(path.join(dir,'package.json'));if(dir===shadowRoot)break;dir=path.dirname(dir);}}
for(const name of ['readFileSync','existsSync','statSync','lstatSync','accessSync']){
 const implementation=fs[name].bind(fs);fs[name]=function(value,...args){ensure(value);return implementation(value,...args);};
}
for(const name of ['readFile','stat','lstat','access']){
 const implementation=fsp[name].bind(fsp);fsp[name]=async function(value,...args){ensure(value);return implementation(value,...args);};
}
const deny=()=>{log({event:'forbidden-network-or-child-process'});throw Object.assign(new Error('fixed public status oracle forbids network and child processes'),{code:'ORACLE_OUTBOUND_DENIED'});};
for(const [object,names] of [[net,['connect','createConnection','createServer']],[http,['request','get','createServer']],[https,['request','get','createServer']],[tls,['connect','createServer']],[dns,['lookup','resolve','resolve4','resolve6']],[http2,['connect','createServer','createSecureServer']],[dgram,['createSocket']],[childProcess,['spawn','spawnSync','exec','execSync','execFile','execFileSync','fork']]])for(const name of names)object[name]=deny;
for(const name of ['lookup','resolve','resolve4','resolve6'])dns.promises[name]=deny;
net.Socket.prototype.connect=deny;net.Server.prototype.listen=deny;globalThis.fetch=deny;
syncBuiltinESMExports();
registerHooks({resolve(specifier,context,next){
 let parentURL=context.parentURL;
 if(parentURL?.startsWith('file:')){const row=sourceFor(new URL(parentURL));if(row){
  // CommonJS resolves against its actual parent filename, independently of context.parentURL.
  if(specifier.startsWith('.'))for(const candidate of [specifier,specifier+'.js',specifier+'.json',path.join(specifier,'index.js')])ensure(path.resolve(path.dirname(row.absolute),candidate));
  parentURL=pathToFileURL(row.source).href;
 }}
 if(specifier.startsWith('file:')){const row=sourceFor(new URL(specifier));if(row)specifier=pathToFileURL(row.source).href;}
 let resolved;
 try{resolved=next(specifier,{...context,parentURL});}
 catch(error){
  if(!parentURL?.startsWith('file:')||!['MODULE_NOT_FOUND','ERR_MODULE_NOT_FOUND'].includes(error.code))throw error;
  // Resolve a CommonJS dependency from its exact original parent; execute its copied bytes only.
  const target=createRequire(parentURL).resolve(specifier);
  resolved={url:target.startsWith('node:')?target:pathToFileURL(target).href,shortCircuit:true};
 }
 if(!resolved.url.startsWith('file:'))return resolved;
 let source=fileURLToPath(resolved.url);const existing=sourceFor(source);if(existing)source=existing.source;
 assert(source.startsWith(sourceRoot+path.sep),'oracle dependency escapes actual project source/deps');
 const shadow=path.join(shadowRoot,path.relative(sourceRoot,source));packages(shadow);ensure(shadow);
 log({event:'resolved-module',path:path.relative(sourceRoot,source).replaceAll('\\','/'),format:resolved.format});
 return {...resolved,url:pathToFileURL(shadow).href};
}});
