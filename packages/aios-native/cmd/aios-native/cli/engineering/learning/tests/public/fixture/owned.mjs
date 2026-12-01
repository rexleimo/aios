import fs from 'node:fs';
import path from 'node:path';
import os from 'node:os';
import crypto from 'node:crypto';
import { fileURLToPath } from 'node:url';
import { root,nativeRoot,hash,bind,within,verifyBindings } from '../verification/files.mjs';

export function freshOwned(){const base=process.platform==='win32'?'C:/Users/Administrator/AppData/Local/Temp/opencode':os.tmpdir();
  const directory=fs.mkdtempSync(path.join(base,'learning-native-public-')),token=crypto.randomUUID();
  const owned={directory,token,marker:path.join(directory,'.learning-public-owner.json'),cwd:path.join(directory,'caller cwd Ω'),children:[],copies:[]};
  fs.writeFileSync(owned.marker,JSON.stringify({token,directory,pid:process.pid}),{flag:'wx'});
  for(const n of ['caller cwd Ω','workspace','home','state/appdata','state/local','config','cache','tmp','no-node-path'])fs.mkdirSync(path.join(directory,n),{recursive:true});
  owned.environment={};for(const [k,v]of Object.entries(process.env))if(['SYSTEMROOT','WINDIR'].includes(k.toUpperCase()))owned.environment[k]=v;
  Object.assign(owned.environment,{PATH:path.join(directory,'no-node-path'),HOME:path.join(directory,'home'),USERPROFILE:path.join(directory,'home'),
    APPDATA:path.join(directory,'state/appdata'),LOCALAPPDATA:path.join(directory,'state/local'),XDG_STATE_HOME:path.join(directory,'state'),
    XDG_CONFIG_HOME:path.join(directory,'config'),XDG_CACHE_HOME:path.join(directory,'cache'),AIOS_HOME:path.join(directory,'home/.aios'),
    AIOS_PROJECT_ROOT:path.join(directory,'workspace'),AIOS_JUDGMENT_CONFIG:'./config/judgment.json',TEMP:path.join(directory,'tmp'),TMP:path.join(directory,'tmp'),TMPDIR:path.join(directory,'tmp'),TZ:'UTC',NO_PROXY:'*',HTTP_PROXY:'',HTTPS_PROXY:''});
  fs.writeFileSync(path.join(owned.cwd,'state.txt'),'synthetic 😀\n',{flag:'wx'});
  fs.writeFileSync(path.join(owned.cwd,'questions.json'),JSON.stringify({q:{type:'noul',instructions:'synthetic'}}),{flag:'wx'});
  const guard=fs.readFileSync(new URL('./node-guard.mjs',import.meta.url));owned.guardFile=path.join(directory,'node-guard.mjs');fs.writeFileSync(owned.guardFile,guard,{flag:'wx'});
  owned.fixtureInputs=[bind(path.join(owned.cwd,'state.txt')),bind(path.join(owned.cwd,'questions.json')),bind(owned.guardFile)];
  owned.configFile=path.join(owned.cwd,'config/judgment.json');return owned;
}
export function configSnapshot(owned){try{const b=fs.readFileSync(owned.configFile);return {exists:true,base64:b.toString('base64'),sha256:hash(b)};}catch(e){if(e.code==='ENOENT')return {exists:false};throw e;}}
export function copyBundle(owned,admission){for(const row of [admission.binary,admission.manifest,...admission.dependencies]){
  if(!within(nativeRoot,row.path))throw Error('bundle copy escaped fixed native directory');const target=path.join(owned.directory,'native',path.relative(nativeRoot,row.path));
  if(!within(owned.directory,target))throw Error('owned copy escaped');const b=fs.readFileSync(row.path);if(hash(b)!==row.sha256)throw Error('bundle changed during copy');
  fs.mkdirSync(path.dirname(target),{recursive:true});fs.writeFileSync(target,b,{flag:'wx',mode:0o755});owned.copies.push({...bind(target),source:row.path});}
  const icu=admission.manifest.value.nativeDependencies.icu;owned.environment.AIOS_ICU_LIBRARY_DIR=path.dirname(path.join(owned.directory,'native',icu.manifest));
  owned.binary=path.join(owned.directory,'native',path.basename(admission.binary.path));return owned.binary;
}
export function verifyCopies(owned){verifyBindings(owned.fixtureInputs);verifyBindings(owned.copies);for(const r of owned.copies)if(bind(r.source).sha256!==r.sha256)throw Error('original bundle drift');return owned.copies;}
export async function cleanupOwned(owned){const marker=JSON.parse(fs.readFileSync(owned.marker));
  if(marker.token!==owned.token||marker.directory!==owned.directory||marker.pid!==process.pid)throw Error('cleanup owner marker mismatch');
  const unjoined=owned.children.filter(c=>!c.record.joined);if(unjoined.length){for(const c of unjoined)c.child.kill('SIGKILL');
    return {directory:owned.directory,removed:false,errors:['unjoined owned process; retained root, no replay'],children:owned.children.map(c=>({pid:c.record.pid,joined:c.record.joined}))};}
  fs.rmSync(owned.directory,{recursive:true,force:false});return {directory:owned.directory,removed:!fs.existsSync(owned.directory),errors:[],children:owned.children.map(c=>({pid:c.record.pid,joined:c.record.joined}))};
}
export function nodePublicCommand(){return {executable:process.execPath,script:path.join(root,'scripts/aios.mjs')};}
