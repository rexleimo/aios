import fs from 'node:fs';
import path from 'node:path';
import assert from 'node:assert/strict';
import { fileURLToPath,pathToFileURL } from 'node:url';
import { bindCurrentArtifact } from './artifact.mjs';
import { file,hash } from '../fixtures/public-status/snapshot.mjs';
import { runOwned } from '../fixtures/public-status/process.mjs';

export function currentArtifact(root){
 const alias=JSON.parse(fs.readFileSync(path.join(root,'.aios/planning/go-native/native-go125-build.json')));
 assert.match(alias.proof,/^native-go125-build-[a-zA-Z0-9-]+\.json$/);
 const proof=JSON.parse(fs.readFileSync(path.join(root,'.aios/planning/go-native',alias.proof)));
 assert(Array.isArray(proof.inputs)&&proof.inputs.length<=10000,'bounded parent production inventory required');
 for(const item of proof.inputs){assert(typeof item.path==='string'&&!path.isAbsolute(item.path)&&!item.path.split(/[\\/]/).includes('..'));assert(item.path.startsWith('packages/aios-native/')||['.aios/planning/go-native/build-go125.mjs','.aios/planning/go-native/native-test-environment.mjs'].includes(item.path),'unexpected parent production input scope');assert.match(item.sha256,/^[a-f0-9]{64}$/);}
 const result=bindCurrentArtifact(root);
 assert.notEqual(result.proof.file,'.aios/planning/go-native/native-go125-build-20261127194412935-eb5b0c70d572.json','held EB5 proof is stale; parent must publish a new repaired artifact');
 const items=result.productionInputs;assert(items.length>5);assert.equal(new Set(items.map(row=>row.path)).size,items.length);
 for(const row of items){assert(!path.isAbsolute(row.path)&&!row.path.split(/[\\/]/).includes('..'));assert.equal(file(root,row.path).sha256,row.sha256);}
 for(const name of ['main.go','commands.go','cli/dispatch.go'])assert(items.some(row=>row.path==='packages/aios-native/cmd/aios-native/'+name),'actual public main closure missing '+name);
 return result;
}
export async function copyRuntime(root,binding,owned){
 const directory=path.join(owned.directory,'runtime');fs.mkdirSync(directory);
 const binary=path.join(directory,path.basename(binding.binary.file));fs.copyFileSync(path.join(root,binding.binary.file),binary,fs.constants.COPYFILE_EXCL);fs.chmodSync(binary,0o755);
 const manifest=path.join(directory,'capabilities.json');fs.copyFileSync(path.join(root,binding.manifest.file),manifest,fs.constants.COPYFILE_EXCL);
 const dependency=binding.manifest.value.nativeDependencies?.icu;assert(dependency,'CLI ICU dependency must be bound');
 const prepare='packages/aios-native/cmd/prepare-icu/prepare.mjs';
 const {inspectICU}=await import(pathToFileURL(path.join(root,prepare)).href);
 const sourceDirectory=path.dirname(path.join(root,'dist/native',dependency.manifest));
 const bundle=inspectICU(sourceDirectory);assert.equal(bundle.manifestSha256,dependency.manifestSha256);
 const destination=path.join(directory,'icu');fs.mkdirSync(destination);
 const dependencies=[];
 for(const entry of [{name:'manifest.json'},...Object.values(bundle.files)]){
  assert.equal(path.basename(entry.name),entry.name);const source=path.join(sourceDirectory,entry.name),target=path.join(destination,entry.name),bytes=fs.readFileSync(source);
  fs.writeFileSync(target,bytes,{flag:'wx'});dependencies.push({source,target,sha256:hash(bytes)});
 }
 inspectICU(destination);
 for(const relative of [prepare,'packages/aios-native/cmd/prepare-icu/archive.mjs','packages/aios-native/cmd/prepare-icu/manifest.json'])dependencies.push({source:path.join(root,relative),sha256:file(root,relative).sha256});
 assert.equal(hash(fs.readFileSync(binary)),binding.binary.sha256);
 return {binary,directory,icu:destination,dependencies,manifest};
}
const escaped=value=>value.replace(/[A-Z]/g,char=>'!'+char.toLowerCase());
function copyRegularTree(source,target,budget={files:0,bytes:0}){
 const stat=fs.lstatSync(source);assert(!stat.isSymbolicLink(),'unbound module cache symlink');
 if(stat.isDirectory()){fs.mkdirSync(target,{recursive:true});for(const name of fs.readdirSync(source))copyRegularTree(path.join(source,name),path.join(target,name),budget);}
 else{assert(stat.isFile());assert(++budget.files<=100000&&(budget.bytes+=stat.size)<=2*1024**3,'offline module cache fixture bound exceeded');fs.mkdirSync(path.dirname(target),{recursive:true});fs.copyFileSync(source,target,fs.constants.COPYFILE_EXCL);}
}
export async function productionClosure(root,binding,owned,baseEnv,records){
 const cache=path.join(owned.directory,'go-mod-cache'),tmp=path.join(owned.directory,'go-tmp');fs.mkdirSync(cache);fs.mkdirSync(tmp);
 const env={...baseEnv,GOROOT:binding.sdk.facts.GOROOT,GOTOOLCHAIN:'local',CGO_ENABLED:'0',GOWORK:'off',GOFLAGS:'-mod=readonly',GOPROXY:'off',GOSUMDB:'off',
  GOCACHE:path.join(owned.directory,'go-cache'),GOMODCACHE:cache,GOTMPDIR:tmp,GOPATH:path.join(owned.directory,'gopath'),GOOS:binding.sdk.facts.GOHOSTOS,GOARCH:binding.sdk.facts.GOHOSTARCH};
 const cwd=path.join(root,'packages/aios-native');
 async function command(args){const row=await runOwned(owned,binding.sdk.path,args,cwd,env,60000);records.push(row);assert.equal(row.signal,null);assert.equal(row.exitCode,0,'offline SDK infrastructure command failed: '+row.stderr);return row.stdout;}
 assert.match(await command(['version']),/^go version go1\.25\.0 /);
 const mod=JSON.parse(await command(['mod','edit','-json']));assert.equal(mod.Module.Path,'github.com/rexleimo/aios/packages/aios-native');
 const cacheBindings=[];
 for(const item of mod.Require){
  const key=escaped(item.Path)+'@'+escaped(item.Version),source=path.join(binding.sdk.facts.GOMODCACHE,key),target=path.join(cache,key);copyRegularTree(source,target);
  const metadata=path.join('cache/download',escaped(item.Path),'@v');
  for(const suffix of ['.mod','.info','.ziphash']){const name=escaped(item.Version)+suffix,original=path.join(binding.sdk.facts.GOMODCACHE,metadata,name),destination=path.join(cache,metadata,name);assert(fs.existsSync(original),'offline dependency cache metadata unavailable');fs.mkdirSync(path.dirname(destination),{recursive:true});fs.copyFileSync(original,destination,fs.constants.COPYFILE_EXCL);cacheBindings.push({source:original,target:destination,sha256:hash(fs.readFileSync(original))});}
 }
 await command(['mod','verify']);
 async function inspect(){
  const raw=await command(['list','-mod=readonly','-deps','-json','./cmd/aios-native']);
  const packages=raw.trim().split(/\r?\n(?=\{\r?\n)/u).map(value=>JSON.parse(value));
  const names=new Set(['packages/aios-native/go.mod','packages/aios-native/go.sum','packages/aios-native/build.mjs','.aios/planning/go-native/build-go125.mjs','.aios/planning/go-native/native-test-environment.mjs']);
  const dependencies=new Map();
  for(const pkg of packages)for(const key of ['GoFiles','CgoFiles','CFiles','CXXFiles','HFiles','SFiles','SysoFiles','EmbedFiles'])for(const name of pkg[key]??[]){
   const absolute=path.join(pkg.Dir,name);
   if(pkg.Module?.Main){const relative=path.relative(root,absolute).replaceAll('\\','/');assert(!relative.startsWith('../'));names.add(relative);}
   else{const source=absolute.startsWith(cache+path.sep)?path.join(binding.sdk.facts.GOMODCACHE,path.relative(cache,absolute)):absolute;const sha256=hash(fs.readFileSync(absolute));assert.equal(hash(fs.readFileSync(source)),sha256);dependencies.set(source,{source,target:absolute,sha256});}
  }
  const inputs=[...names].sort().map(relative=>({path:relative,sha256:file(root,relative).sha256}));
  assert.deepEqual(inputs,[...binding.productionInputs].sort((a,b)=>a.path<b.path?-1:1),'actual current main closure differs from immutable parent proof');
  return {inputs,dependencies:[...dependencies.values()].sort((a,b)=>a.source<b.source?-1:1),packageCount:packages.length};
 }
 const before=await inspect();
 const sdkDirectory=path.join(binding.sdk.facts.GOROOT,'pkg/tool',binding.sdk.facts.GOHOSTOS+'_'+binding.sdk.facts.GOHOSTARCH);
 const sdkInputs=[binding.sdk.path,...fs.readdirSync(sdkDirectory).map(name=>path.join(sdkDirectory,name)),path.join(binding.sdk.facts.GOROOT,'VERSION')].filter(name=>fs.statSync(name).isFile()).map(source=>({source,sha256:hash(fs.readFileSync(source))}));
 return {before,cacheBindings,sdkInputs,async verify(){assert.deepEqual(await inspect(),before);for(const item of [...cacheBindings,...sdkInputs,...before.dependencies]){assert.equal(hash(fs.readFileSync(item.source)),item.sha256);if(item.target)assert.equal(hash(fs.readFileSync(item.target)),item.sha256);}}};
}
