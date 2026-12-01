import fs from 'node:fs';
import path from 'node:path';
import crypto from 'node:crypto';
import assert from 'node:assert/strict';

export const hash=bytes=>crypto.createHash('sha256').update(bytes).digest('hex');
export function rootFrom(start){
 let current=path.resolve(start);
 while(!fs.existsSync(path.join(current,'packages/aios-native/go.mod'))){const parent=path.dirname(current);assert.notEqual(parent,current,'repository root unavailable');current=parent;}
 return current;
}
export function file(root,relative){const absolute=path.resolve(root,relative);assert(absolute.startsWith(path.resolve(root)+path.sep));const stat=fs.lstatSync(absolute);assert(stat.isFile()&&!stat.isSymbolicLink(),'regular bound file required: '+relative);const bytes=fs.readFileSync(absolute);return {path:relative,sha256:hash(bytes),bytes:bytes.length};}
export function tree(root){
 const rows=[];
 function visit(dir){for(const entry of fs.readdirSync(dir,{withFileTypes:true}).sort((a,b)=>a.name<b.name?-1:1)){const absolute=path.join(dir,entry.name),relative=path.relative(root,absolute).replaceAll('\\','/'),stat=fs.lstatSync(absolute);assert(!stat.isSymbolicLink(),'unowned symlink in observation');if(stat.isDirectory()){rows.push({path:relative,type:'directory',mode:stat.mode});visit(absolute);}else{assert(stat.isFile());rows.push({path:relative,type:'file',mode:stat.mode,sha256:hash(fs.readFileSync(absolute)),bytes:stat.size});}}}
 visit(root);return rows;
}
export function exclusive(root,label,value){
 assert(/^[a-z0-9-]+$/.test(label));const bytes=Buffer.from(JSON.stringify(value,null,2)+'\n'),id=crypto.randomUUID();
 const relative='.aios/planning/go-native/workflow-native-public-'+label+'-'+id+'-'+hash(bytes).slice(0,12)+'.json';
 fs.writeFileSync(path.join(root,relative),bytes,{flag:'wx'});return {...file(root,relative),runId:id};
}
export function errorRecord(error){return {name:error.name,code:error.code??null,message:error.message};}
