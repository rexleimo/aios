import path from 'node:path';
import assert from 'node:assert/strict';
import { root,binaryFile,bind,hash,within,relativeFile,equalFacts } from './files.mjs';

export function parseGoList(text){const result=[];let start=-1,depth=0,quoted=false,escaped=false;
 for(let i=0;i<text.length;i++){const c=text[i];if(quoted){if(escaped)escaped=false;else if(c==='\\')escaped=true;else if(c==='"')quoted=false;continue;}
  if(c==='"'){if(depth===0)throw Error('package JSON object required');quoted=true;continue;}
  if(c==='{'){if(depth++===0)start=i;}else if(c==='}'){if(depth===0)throw Error('unmatched package close');if(--depth===0){result.push(JSON.parse(text.slice(start,i+1)));start=-1;}}
  else if(depth===0&&!/\s/.test(c))throw Error('non-object package-list bytes');}
 if(depth||quoted||!result.length)throw Error('incomplete compiled package list');return result;}
export function validateClosure(closure,built){
 assert.equal(closure.authority,'parent');equalFacts([built.immutableProof],[closure.immutableBuildProof]);assert.deepEqual(closure.sdkFacts,built.proof.verificationEnvironment);
 const listing=closure.packageList;assert.equal(path.resolve(listing.executable),built.sdkExecutable.path);
 assert.deepEqual(listing.args,['list','-mod=readonly','-deps','-json','./cmd/aios-native']);assert.equal(path.resolve(listing.cwd),path.join(root,'packages/aios-native'));
 assert.equal(listing.exitCode,0);assert.ok(!listing.error);assert.equal(hash(listing.stdout),listing.stdoutSha256);
 const packages=parseGoList(listing.stdout),selected=new Set(),mainSelected=new Set();
 assert.ok(packages.some(p=>p.Name==='main'&&p.ImportPath==='github.com/rexleimo/aios/packages/aios-native/cmd/aios-native'));
 for(const pkg of packages){assert.ok(!pkg.Error&&!(pkg.DepsErrors||[]).length&&!pkg.Incomplete);
  const allowed=pkg.Module?.Main?path.join(root,'packages/aios-native'):pkg.Standard?closure.sdkFacts.GOROOT:closure.sdkFacts.GOMODCACHE;
  assert.ok(path.isAbsolute(pkg.Dir)&&within(allowed,pkg.Dir),`compiled package outside actual roots: ${pkg.ImportPath}`);
  for(const key of ['GoFiles','CgoFiles','CFiles','CXXFiles','HFiles','SFiles','SysoFiles','EmbedFiles'])for(const name of pkg[key]||[]){const p=relativeFile(pkg.Dir,name);selected.add(p);if(pkg.Module?.Main)mainSelected.add(p);}}
 const compiled=[...selected].sort().map(bind);equalFacts(compiled,closure.before);equalFacts(compiled,closure.after);
 const metadata=new Set([...built.buildDrivers.map(r=>r.path),path.join(root,'packages/aios-native/go.mod'),path.join(root,'packages/aios-native/go.sum')]);
 equalFacts([...mainSelected].map(bind),built.inputs.filter(r=>!metadata.has(r.path)));
 equalFacts(built.dependencies,closure.nativeBefore);equalFacts(built.dependencies,closure.nativeAfter);
 equalFacts(built.buildDrivers,closure.buildDriverBefore);equalFacts(built.buildDrivers,closure.buildDriverAfter);
 const suffix=process.platform==='win32'?'.exe':'',toolDir=closure.sdkFacts.GOHOSTOS+'_'+closure.sdkFacts.GOHOSTARCH;
 const sdkRequired=['VERSION',`bin/go${suffix}`,...['compile','link','asm'].map(n=>`pkg/tool/${toolDir}/${n}${suffix}`)];
 const sdk=closure.sdkBefore.map(r=>{assert.ok(within(closure.sdkFacts.GOROOT,r.path));return bind(r.path);});equalFacts(sdk,closure.sdkBefore);equalFacts(sdk,closure.sdkAfter);
 for(const p of sdkRequired)assert.ok(sdk.some(r=>r.path===path.join(closure.sdkFacts.GOROOT,p)),`missing actual SDK component ${p}`);
 const m=closure.binaryMetadata;assert.equal(path.resolve(m.executable),built.sdkExecutable.path);assert.deepEqual(m.args,['version','-m',binaryFile]);
 assert.equal(m.exitCode,0);assert.ok(!m.error);assert.equal(hash(m.stdout),m.stdoutSha256);assert.match(m.stdout.split(/\r?\n/)[0],/:\s+go1\.25\.0$/);
 assert.ok(m.stdout.includes('github.com/rexleimo/aios/packages/aios-native/cmd/aios-native'));
 return {compiled,sdk,packageCount:packages.length};
}
