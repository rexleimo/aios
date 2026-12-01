// Artifact and owned-temp boundary; no product workflow APIs.
import fs from 'node:fs';
import path from 'node:path';
import crypto from 'node:crypto';

export const root=process.cwd();
export const artifactDir=path.join(root,'.aios/planning/go-native');
export const tempBase='C:/Users/Administrator/AppData/Local/Temp/opencode';
export const sha=value=>crypto.createHash('sha256').update(value).digest('hex');
export const json=file=>JSON.parse(fs.readFileSync(file,'utf8'));
export function artifact(name,value) {
  if(!/^debug-native-test-[a-z0-9-]+\.json$/u.test(name)||['debug-native-test-command-ref.json','debug-native-test-runtime-admission.json'].includes(name))throw Error('artifact write boundary');
  const file=path.join(artifactDir,name);fs.writeFileSync(file,`${JSON.stringify(value,null,2)}\n`);return file;
}
export function source(file,ranges) {
  const raw=fs.readFileSync(path.join(root,file));const lines=raw.toString('utf8').split(/\r?\n/u);
  return {path:file,sha256:sha(raw),bytes:raw.length,observedAt:new Date().toISOString(),ranges:(ranges||[[1,lines.length]]).map(([from,to])=>({from,to,sha256:sha(lines.slice(from-1,to).join('\n'))}))};
}
export function immutableInputs() {
  const previous=json(path.join(artifactDir,'debug-native-design-validation.json'));
  const priorSources=json(path.join(artifactDir,'debug-native-design-sources.json'));
  const entries=[...previous.artifacts,...priorSources.frozenAudit];
  const admission=json(path.join(artifactDir,'debug-native-parent-design-admission.json'));
  entries.push({path:'.aios/planning/go-native/debug-native-design-validation.json',sha256:admission.designValidationSHA256});
  const authority=json(path.join(artifactDir,'debug-native-design-cleanup-authority-validation.json'));
  entries.push(authority.addendum,authority.verifier);
  for(const name of ['debug-native-design-validation.json','debug-native-design-cleanup-authority-addendum.md','debug-native-design-cleanup-authority-check.mjs','debug-native-design-cleanup-authority-validation.json','debug-native-parent-design-admission.json','debug-native-test-command-ref.json']) {
    const file=path.join(artifactDir,name);entries.push({path:path.relative(root,file).replaceAll('\\','/'),sha256:sha(fs.readFileSync(file))});
  }
  return entries.map(item=>({path:item.path,sha256:item.sha256,actualSha256:sha(fs.readFileSync(path.join(root,item.path)))}));
}
export function ownedTemp() {
  const directory=fs.mkdtempSync(path.join(tempBase,'debug-native-test-'));
  fs.writeFileSync(path.join(directory,'.owner'),'bd2ec04e-8424-47e6-9b1a-88089cc2d1ce');
  return directory;
}
export function removeOwned(directory) {
  if(path.dirname(path.resolve(directory))!==path.resolve(tempBase)||!path.basename(directory).startsWith('debug-native-test-')||fs.readFileSync(path.join(directory,'.owner'),'utf8')!=='bd2ec04e-8424-47e6-9b1a-88089cc2d1ce')throw Error('owned temp cleanup boundary');
  fs.rmSync(directory,{recursive:true,force:true});return !fs.existsSync(directory);
}
export function safeChildEnv(home) {
  const env={};for(const name of ['PATH','Path','SystemRoot','SYSTEMROOT','WINDIR','ComSpec','COMSPEC','PATHEXT'])if(process.env[name]!==undefined)env[name]=process.env[name];
  return {...env,HOME:home,USERPROFILE:home,TEMP:home,TMP:home,TMPDIR:home,NO_PROXY:'*',HTTP_PROXY:'',HTTPS_PROXY:'',TZ:'UTC'};
}
export function requireRuntimeAdmission(admissionPath,binaryHash,sourceHash,dependencyHash) {
  if(!admissionPath)throw Error('NOT_RUN_PARENT_RUNTIME_ADMISSION_REQUIRED');
  const permitted=path.join(artifactDir,'debug-native-test-runtime-admission.json');
  if(path.resolve(admissionPath)!==permitted)throw Error('parent admission path mismatch');
  const value=json(permitted);
  if(value.authority!=='parent'||value.workItemKey!=='turn:opencode:anonymous:684015abc5360e36'||value.permanentTestsAdmitted!==true||value.localFixtureSocketsAdmitted!==true||value.binarySha256!==binaryHash||value.sourceManifestSha256!==sourceHash||!String(value.receiptRef||'').startsWith('receipt:'))throw Error('NOT_RUN_INVALID_PARENT_RUNTIME_ADMISSION');
  if(dependencyHash&&value.oracleDependencySha256!==dependencyHash)throw Error('NOT_RUN_ORACLE_DEPENDENCY_ADMISSION_MISMATCH');
  return value;
}
