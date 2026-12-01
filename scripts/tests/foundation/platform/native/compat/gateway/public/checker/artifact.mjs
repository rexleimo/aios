import assert from 'node:assert/strict';
import fs from 'node:fs';
import path from 'node:path';
import { bind,filesUnder,planning,root,sha } from '../../support/bindings.mjs';

export function inside(base,relative){
  assert.equal(typeof relative,'string');assert(!path.isAbsolute(relative));
  const target=path.resolve(base,relative);assert(target.startsWith(path.resolve(base)+path.sep),'Path escapes admitted owner');
  assert(!fs.lstatSync(target).isSymbolicLink(),'Symlink not admitted');return target;
}
export function validateBuild(pointer,proof,read){
  assert.match(pointer.proof,/^native-go125-build-[0-9]+-[a-f0-9]{12}\.json$/u);
  const {proof:ignored,...projected}=pointer;assert.deepEqual(projected,proof);
  assert.deepEqual(proof.drift,[]);assert.equal(proof.verificationEnvironment.GOVERSION,'go1.25.0');
  assert.equal(proof.verificationEnvironment.GOHOSTOS,'windows');assert.equal(proof.verificationEnvironment.GOHOSTARCH,'amd64');
  assert.deepEqual(proof.env,{GOTOOLCHAIN:'go1.25.0',CGO_ENABLED:'0',GOWORK:'off'});
  assert.equal(proof.records.length,2);for(const record of proof.records){assert.equal(record.exitCode,0);assert(!record.error);}
  assert.deepEqual(proof.records[0].args,['version']);assert.equal(proof.records[0].stdout.trim(),'go version go1.25.0 windows/amd64');
  assert.deepEqual(proof.records[1].args,['packages/aios-native/build.mjs']);assert.equal(path.resolve(proof.records[1].cwd),root);
  const seen=new Set();for(const input of proof.inputs){assert(!seen.has(input.path));seen.add(input.path);assert.equal(sha(read(input.path)),input.sha256,'Fresh production input drift: '+input.path);}
  for(const file of ['go.mod','go.sum','cmd/aios-native/main.go','cmd/aios-native/commands.go','cmd/aios-native/console_windows.go','cmd/aios-native/cli/dispatch.go'])assert(seen.has('packages/aios-native/'+file),'Production root closure incomplete: '+file);
  assert(proof.inputScope.includes('Go list -deps'),'Actual production dependency-closure proof required');
}
export function admitCurrentRoot(){
  assert.equal(process.platform,'win32','Actual non-Windows artifact/owner runner not admitted');assert.equal(process.arch,'x64');
  const pointerFile=path.join(planning,'native-go125-build.json'),pointer=JSON.parse(fs.readFileSync(pointerFile));
  assert.match(pointer.proof,/^native-go125-build-[0-9]+-[a-f0-9]{12}\.json$/u);
  const proofFile=inside(planning,pointer.proof),proof=JSON.parse(fs.readFileSync(proofFile));
  validateBuild(pointer,proof,relative=>fs.readFileSync(inside(root,relative)));
  const binary=bind('dist/native/aios-native.exe'),manifestFile=path.join(root,'dist/native/capabilities.json'),manifest=JSON.parse(fs.readFileSync(manifestFile));
  assert.equal(binary.sha256,proof.artifact.binarySha256);assert.equal(binary.sha256,manifest.binarySha256);assert.deepEqual(manifest,proof.artifact.manifest);
  const dependencies=[];
  for(const dependency of Object.values(manifest.nativeDependencies??{})){
    const file=inside(path.join(root,'dist/native'),dependency.manifest),entry=bind(file);assert.equal(entry.sha256,dependency.manifestSha256);dependencies.push(entry);
    const data=JSON.parse(fs.readFileSync(file));assert(data.files&&Object.keys(data.files).length);
    for(const asset of Object.values(data.files)){assert.equal(path.basename(asset.name),asset.name);const binding=bind(inside(path.dirname(file),asset.name));assert.equal(binding.sha256,asset.sha256);dependencies.push(binding);}
  }
  const sdkRoot=proof.verificationEnvironment.GOROOT;assert(path.isAbsolute(sdkRoot));
  const sdk=[path.join(sdkRoot,'bin/go.exe'),...filesUnder(path.join(sdkRoot,'pkg/tool/windows_amd64'))].map(file=>{const bytes=fs.readFileSync(file);return {path:file,sha256:sha(bytes),bytes:bytes.length};});
  assert(sdk.some(item=>path.basename(item.path)==='compile.exe'));assert(sdk.some(item=>path.basename(item.path)==='link.exe'));
  const node={path:process.execPath,sha256:sha(fs.readFileSync(process.execPath)),version:process.version};
  return {kind:'FRESH_DYNAMIC_PARENT_ROOT_PRODUCTION_CLOSURE',binary,manifest:bind(manifestFile),pointer:bind(pointerFile),proof:bind(proofFile),inputs:proof.inputs.map(item=>bind(item.path)),dependencies,sdk,node,environment:proof.verificationEnvironment,sourceScope:proof.inputScope};
}
export function copyAdmittedRoot(admission,sandbox){
  for(const item of [admission.binary,admission.manifest,...admission.dependencies]){
    const relative=path.relative(path.join(root,'dist/native'),path.join(root,item.path));assert(!path.isAbsolute(relative)&&!relative.startsWith('..'));
    const target=path.join(sandbox,relative);fs.mkdirSync(path.dirname(target),{recursive:true});fs.writeFileSync(target,fs.readFileSync(path.join(root,item.path)),{flag:'wx'});assert.equal(sha(fs.readFileSync(target)),item.sha256);
  }
  return path.join(sandbox,'aios-native.exe');
}
