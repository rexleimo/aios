// Read actual parent build facts only. Never invokes Go, a builder or a native file.
import fs from 'node:fs';
import path from 'node:path';
import assert from 'node:assert/strict';
import { root,planning,nativeRoot,binaryFile,load,bind,relativeFile,equalFacts } from './files.mjs';

export const buildDriverPaths=[
 '.aios/planning/go-native/build-go125.mjs','.aios/planning/go-native/native-test-environment.mjs','packages/aios-native/build.mjs',
 'packages/aios-native/cmd/prepare-icu/prepare.mjs','packages/aios-native/cmd/prepare-icu/archive.mjs','packages/aios-native/cmd/prepare-icu/manifest.json',
];
export function validateProofProjection(pointer,proof){const {proof:ignored,...projection}=pointer;assert.deepEqual(projection,proof,'immutable proof/pointer mismatch');}
export function assertFreshBuild(built){assert.equal(built.staleInputs.length,0,'fresh current-source parent build required');}
export function inspectRootBuild(){
 const pointerFile=path.join(planning,'native-go125-build.json'),pointer=load(pointerFile);
 assert.match(pointer.proof,/^native-go125-build-[0-9]+-[a-f0-9]{12}\.json$/);
 const proofFile=path.join(planning,pointer.proof),proof=load(proofFile),{proof:ignored,...projection}=pointer;
 validateProofProjection(pointer,proof);assert.deepEqual(proof.drift,[]);
 assert.deepEqual(proof.env,{GOTOOLCHAIN:'go1.25.0',CGO_ENABLED:'0',GOWORK:'off'});
 assert.equal(proof.verificationEnvironment.GOVERSION,'go1.25.0');
 assert.equal(proof.verificationEnvironment.GOHOSTOS,({win32:'windows',linux:'linux',darwin:'darwin'})[process.platform]);
 assert.equal(proof.verificationEnvironment.GOHOSTARCH,({x64:'amd64',arm64:'arm64'})[process.arch]);
 assert.equal(proof.records.length,2);assert.ok(proof.records.every(r=>r.exitCode===0&&!r.error));
 assert.deepEqual(proof.records[0].args,['version']);assert.match(proof.records[0].stdout,/^go version go1\.25\.0 /);
 assert.deepEqual(proof.records[1].args,['packages/aios-native/build.mjs']);assert.equal(path.resolve(proof.records[1].cwd),root);
 const inputs=proof.inputs.map(r=>{assert.match(r.sha256,/^[a-f0-9]{64}$/);const actual=bind(relativeFile(root,r.path));return {...actual,expectedSha256:r.sha256,matchesBuild:actual.sha256===r.sha256};});
 assert.equal(new Set(inputs.map(r=>r.path)).size,inputs.length);
 for(const p of ['packages/aios-native/go.mod','packages/aios-native/go.sum',...buildDriverPaths.slice(0,3),
  'packages/aios-native/cmd/aios-native/main.go','packages/aios-native/cmd/aios-native/commands.go','packages/aios-native/cmd/aios-native/cli/dispatch.go'])assert.ok(inputs.some(r=>r.path===path.join(root,p)),`build input missing: ${p}`);
 const manifestFile=path.join(nativeRoot,'capabilities.json'),manifest=load(manifestFile),binary=bind(binaryFile);
 assert.match(proof.artifact.binarySha256,/^[a-f0-9]{64}$/);assert.equal(binary.sha256,proof.artifact.binarySha256);assert.equal(manifest.binarySha256,binary.sha256);
 assert.deepEqual(manifest,proof.artifact.manifest);assert.equal(manifest.schemaVersion,1);assert.equal(manifest.runtime,'aios-native');
 assert.ok(Array.isArray(manifest.commands)&&manifest.commands.includes('cli')&&manifest.commands.includes('capabilities'));
 assert.ok(Array.isArray(manifest.services));
 const dependencies=[];assert.ok(manifest.nativeDependencies&&typeof manifest.nativeDependencies==='object'&&!Array.isArray(manifest.nativeDependencies));
 for(const declaration of Object.values(manifest.nativeDependencies)){
  assert.ok(Array.isArray(declaration.services));assert.ok(declaration.commands===undefined||Array.isArray(declaration.commands));
  const filename=relativeFile(nativeRoot,declaration.manifest),fact=bind(filename);assert.equal(fact.sha256,declaration.manifestSha256);dependencies.push(fact);
  const metadata=load(filename);assert.ok(metadata.files&&typeof metadata.files==='object'&&!Array.isArray(metadata.files)&&Object.keys(metadata.files).length);
  for(const entry of Object.values(metadata.files)){assert.ok(typeof entry.name==='string'&&entry.name&&!/[/\\:\0]/.test(entry.name)&&!['.','..'].includes(entry.name));
   const payload=bind(path.join(path.dirname(filename),entry.name));assert.equal(payload.sha256,entry.sha256);dependencies.push(payload);}
 }
 assert.equal(new Set(dependencies.map(r=>r.path)).size,dependencies.length);
 const icu=manifest.nativeDependencies.icu;assert.ok(icu&&icu.commands.includes('cli'),'actual CLI ICU dependency missing');
 const pins=load(path.join(root,'packages/aios-native/cmd/prepare-icu/manifest.json')),target=`${process.platform}-${process.arch}`,pin=pins.targets[target];assert.ok(pin,'pinned ICU target unavailable');
 const expectedFiles=Object.fromEntries(Object.entries(pin.files).map(([role,r])=>[role,{name:r.name,sha256:r.sha256}]));
 const expected={schemaVersion:pins.schemaVersion,platform:target,icu:pins.icu,unicode:pins.unicode,data:pins.data,cldr:pins.cldr,symbolSuffix:pins.symbolSuffix,
  archiveSha256:pin.sha256,sourceArchiveSha256:pins.source.sha256,files:expectedFiles};
 assert.deepEqual(load(relativeFile(nativeRoot,icu.manifest)),expected,'prepared ICU differs from source pins');
 const sdkRoot=proof.verificationEnvironment.GOROOT;assert.ok(path.isAbsolute(sdkRoot));
 const sdkExecutable=bind(path.join(sdkRoot,'bin',process.platform==='win32'?'go.exe':'go'));
 return {pointer:bind(pointerFile),immutableProof:bind(proofFile),proof,inputs,staleInputs:inputs.filter(r=>!r.matchesBuild),binary,
  manifest:{...bind(manifestFile),value:manifest},dependencies,sdkExecutable,buildDrivers:buildDriverPaths.map(p=>bind(path.join(root,p))),
  status:inputs.some(r=>!r.matchesBuild)?'STALE_SOURCE_NO_EXECUTION':'SOURCE_MATCHES_PROOF_NOT_EXECUTION_ADMISSION'};
}
