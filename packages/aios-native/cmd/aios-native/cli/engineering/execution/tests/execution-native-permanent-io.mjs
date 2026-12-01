// Bounded checker IO. No product, workflow or runtime imports.
import fs from 'node:fs';
import path from 'node:path';
import crypto from 'node:crypto';

export const root=process.cwd(),dir='.aios/planning/go-native',prefix=dir+'/execution-native-permanent-';
export const approved='C:/Users/Administrator/AppData/Local/Temp/opencode';
export const hash=bytes=>crypto.createHash('sha256').update(bytes).digest('hex');
export function observe(file) {
  const absolute=path.resolve(root,file),stat=fs.lstatSync(absolute);
  if(!stat.isFile()||stat.isSymbolicLink())throw new Error('regular non-link input required: '+file);
  const bytes=fs.readFileSync(absolute);return {path:file,bytes:bytes.length,sha256:hash(bytes)};
}
export const json=file=>JSON.parse(fs.readFileSync(path.resolve(root,file),'utf8'));
export function write(name,value) {
  if(!/^[a-z0-9-]+\.(?:json|md)$/u.test(name))throw new Error('invalid owned artifact suffix');
  fs.writeFileSync(path.join(root,prefix+name),typeof value==='string'?value:JSON.stringify(value,null,2)+'\n');
}
export function exclusiveRecord(kind,value) {
  const file=prefix+kind+'-'+crypto.randomUUID()+'.json';
  fs.writeFileSync(path.join(root,file),JSON.stringify(value,null,2)+'\n',{flag:'wx'});return file;
}
export function own() {
  const directory=fs.mkdtempSync(path.join(approved,'execution-native-permanent-')),nonce=crypto.randomUUID();
  fs.writeFileSync(path.join(directory,'.owner.json'),JSON.stringify({kind:'execution-public-owned',nonce,pid:process.pid}),{mode:0o600,flag:'wx'});
  return {directory,nonce,pid:process.pid};
}
export function removeOwned(owned) {
  if(!path.resolve(owned.directory).startsWith(path.resolve(approved)+path.sep)||!path.basename(owned.directory).startsWith('execution-native-permanent-'))throw new Error('foreign cleanup refused');
  const marker=json(path.join(owned.directory,'.owner.json'));
  if(marker.nonce!==owned.nonce||marker.pid!==process.pid)throw new Error('owner nonce/PID mismatch');
  fs.rmSync(owned.directory,{recursive:true,force:true});return !fs.existsSync(owned.directory);
}
export function filesUnder(directory) {
  if(!fs.existsSync(directory))return [];
  return fs.readdirSync(directory,{withFileTypes:true}).sort((a,b)=>a.name.localeCompare(b.name)).flatMap(item=>{
    const file=path.join(directory,item.name);
    if(item.isSymbolicLink())throw new Error('linked input refused: '+file);
    return item.isDirectory()?filesUnder(file):[observe(path.relative(root,file).replaceAll('\\','/'))];
  });
}
export function frozenHistory() {
  return fs.readdirSync(path.join(root,dir)).filter(name=>/^(?:execution-native-(?:audit|design|test)-|workflow-native-audit-)/u.test(name))
    .sort().map(name=>observe(dir+'/'+name));
}
export function verifyEntries(entries) {
  return entries.flatMap(item=>{try{return observe(item.path).sha256===item.sha256?[]:[{path:item.path,reason:'hash changed'}];}
    catch(error){return [{path:item.path,reason:error.message}];}});
}
export const delay=ms=>new Promise(resolve=>setTimeout(resolve,ms));
