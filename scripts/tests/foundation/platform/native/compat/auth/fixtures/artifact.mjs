// Selector-only fixtures authenticate synthetic bytes. They never prove that a
// declared service/command exists in Go; actual process acceptance is separate.
import {createHash} from 'node:crypto';
import {mkdirSync,mkdtempSync,readFileSync,rmSync,writeFileSync} from 'node:fs';
import os from 'node:os';
import path from 'node:path';

export const unavailable='Native Auth runtime unavailable; build or update the native runtime.';
export const sha256=value=>createHash('sha256').update(value).digest('hex');
export const nativeName=process.platform==='win32'?'aios-native.exe':'aios-native';
export const temporaryRoot=()=>process.platform==='win32'?'C:/Users/Administrator/AppData/Local/Temp/opencode':os.tmpdir();

export function ownedRoot(t,prefix='aios-auth-install-'){
  const root=mkdtempSync(path.join(temporaryRoot(),prefix));
  t.after(()=>rmSync(root,{recursive:true,force:true}));return root;
}

export function authenticateArtifact(root,{bytes,services=['auth'],commands=['cred'],...extra}={}){
  const directory=path.join(root,'dist','native'),binary=path.join(directory,nativeName);
  mkdirSync(directory,{recursive:true});
  if(bytes!==undefined)writeFileSync(binary,bytes,{mode:0o755});
  const declaration={schemaVersion:1,runtime:'aios-native',services,commands,binarySha256:sha256(readFileSync(binary)),...extra};
  const manifest=path.join(directory,'capabilities.json');
  writeFileSync(manifest,JSON.stringify(declaration));
  return {binary,directory,manifest,declaration,synthetic:true};
}

export function installSelectorArtifact(root,options={}){
  return authenticateArtifact(root,{bytes:'synthetic Auth selector fixture; not executable acceptance',...options});
}

export function declaredDependency(artifact,{services=['auth'],commands=[],payload='owned synthetic dependency'}={}){
  const bundle=path.join(artifact.directory,'dependency');mkdirSync(bundle,{recursive:true});
  const file=path.join(bundle,'payload.bin');writeFileSync(file,payload);
  const value={files:{payload:{name:'payload.bin',sha256:sha256(payload)}}};
  const raw=JSON.stringify(value),manifest=path.join(bundle,'manifest.json');writeFileSync(manifest,raw);
  const declaration={services,commands,manifest:'dependency/manifest.json',manifestSha256:sha256(raw)};
  return {bundle,file,manifest,value,raw,declaration};
}
