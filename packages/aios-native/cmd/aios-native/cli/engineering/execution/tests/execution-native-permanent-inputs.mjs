// Read-only dynamic Go1.25 build/closure/runtime/SDK preflight. Never builds or executes native.
import fs from 'node:fs';
import path from 'node:path';
import {root,dir,prefix,json,observe,filesUnder,verifyEntries,hash} from './execution-native-permanent-io.mjs';

export const dynamicProof=dir+'/native-go125-build.json';
const metadata=['packages/aios-native/go.mod','packages/aios-native/go.sum','packages/aios-native/build.mjs',
  'packages/aios-native/cmd/aios-native/main.go','packages/aios-native/cmd/aios-native/commands.go'];
const sdkAliases=['scripts/ctx-agent.mjs','scripts/ctx-agent.sh','scripts/ctx-agent-core.mjs',
  'scripts/lib/foundation/platform/native-runtime.mjs'];
const decisions=[dir+'/learning-native-design-add.md',dir+'/team-native-parent-lifetime-decision.md',
  dir+'/execution-native-parent-test-design-admission.json',dir+'/requirements-entire-backend.json'];
export function currentInputs({includeSDK=true}={}) {
  const failures=[],build=json(dynamicProof),dynamic=observe(dynamicProof);
  const proofName=build.proof;
  if(typeof proofName!=='string'||!/^native-go125-build-\d+-[a-f0-9]{12}\.json$/u.test(proofName))failures.push('missing immutable parent production-closure proof');
  let immutable=null;
  if(failures.length===0){immutable=observe(dir+'/'+proofName);const saved=json(immutable.path),{proof,...body}=build;
    if(JSON.stringify(saved)!==JSON.stringify(body))failures.push('dynamic and immutable parent build differ');}
  if(build.env?.GOTOOLCHAIN!=='go1.25.0'||build.verificationEnvironment?.GOVERSION!=='go1.25.0'||build.env?.GOWORK!=='off')failures.push('Go1.25/GOWORK proof mismatch');
  if(!Array.isArray(build.inputs)||build.inputs.length===0||!Array.isArray(build.records)||build.records.length<2||build.records.some(x=>x.exitCode!==0||x.error)||build.drift?.length!==0)failures.push('parent build records/closure not successful');
  for(const file of metadata)if(!build.inputs?.some(x=>x.path===file))failures.push('required production/module input omitted: '+file);
  const unsafe=(build.inputs||[]).find(x=>typeof x.path!=='string'||path.isAbsolute(x.path)||x.path.split('/').includes('..')||!/^([a-f0-9]{64})$/u.test(x.sha256||''));
  if(unsafe)throw new Error('unsafe production-closure entry');
  const drift=verifyEntries(build.inputs||[]);if(drift.length)failures.push('current production closure differs from parent build');
  const binary='dist/native/'+(process.platform==='win32'?'aios-native.exe':'aios-native'),capFile='dist/native/capabilities.json';
  const cap=json(capFile),runtime=[observe(binary),observe(capFile)];
  if(cap.schemaVersion!==1||cap.runtime!=='aios-native'||!cap.commands?.includes('cli')||cap.binarySha256!==runtime[0].sha256||build.artifact?.binarySha256!==runtime[0].sha256||JSON.stringify(cap)!==JSON.stringify(build.artifact?.manifest))failures.push('binary/capabilities/build identity mismatch');
  for(const declaration of Object.values(cap.nativeDependencies||{})) {
    if(typeof declaration.manifest!=='string'||path.isAbsolute(declaration.manifest)||declaration.manifest.split('/').includes('..'))throw new Error('unsafe native dependency manifest');
    const file='dist/native/'+declaration.manifest,item=observe(file);runtime.push(item);
    if(item.sha256!==declaration.manifestSha256)failures.push('native dependency manifest hash mismatch: '+file);
    const payload=json(file);
    if(!payload.files||Object.keys(payload.files).length===0)throw new Error('empty native dependency files');
    for(const member of Object.values(payload.files)) {
      if(typeof member.name!=='string'||!member.name||/[\\/:\0]/u.test(member.name)||member.name==='.'||member.name==='..')throw new Error('unsafe native dependency name');
      const entry=observe(path.posix.join(path.posix.dirname(file),member.name));runtime.push(entry);
      if(entry.sha256!==member.sha256)failures.push('native dependency payload hash mismatch: '+entry.path);
    }
  }
  if(!cap.nativeDependencies?.icu)failures.push('declared ICU runtime proof absent');
  const SDK=includeSDK?filesUnder(build.verificationEnvironment.GOROOT):[];
  if(includeSDK&&(!SDK.length||!SDK.some(x=>x.path.endsWith('/VERSION'))))failures.push('Go SDK inventory absent');
  const moduleInventory=filesUnder(path.join(root,'packages/aios-native')).filter(x=>!/(?:^|\/)tests?\//u.test(x.path)&&!x.path.endsWith('_test.go'));
  const localCode=fs.readdirSync(path.join(root,dir)).filter(name=>name.startsWith('execution-native-permanent-')&&name.endsWith('.mjs')).sort().map(name=>observe(dir+'/'+name));
  const auth={nativeEnv:'closed allowlist, isolated home/appdata/temp/workspace; no inherited provider/credential/config keys',
    code:localCode,aliases:sdkAliases.map(observe),parentDecisions:decisions.map(observe),
    node:{executable:process.execPath,...observe(process.execPath)},platform:process.platform,arch:process.arch,
    osEssentials:process.platform==='win32'?['cmd.exe','WindowsPowerShell/v1.0/powershell.exe'].map(name=>observe(path.join(process.env.SystemRoot,'System32',name))):[observe(fs.realpathSync('/bin/sh'))]};
  return {schemaVersion:1,status:failures.length?'INFRA_NOT_READY':'INPUTS_CURRENT',failures,drift,dynamic,immutable,
    binary,build,productionInputs:build.inputs,moduleInventory,runtime,SDK,sdkRoot:build.verificationEnvironment.GOROOT,auth,
    seals:{dynamicProof:dynamic.sha256,production:hash(JSON.stringify(build.inputs)),module:hash(JSON.stringify(moduleInventory)),runtime:hash(JSON.stringify(runtime)),SDK:hash(JSON.stringify(SDK)),auth:hash(JSON.stringify(auth))}};
}
export function compareInputs(before,after) {
  return [...after.failures,...Object.keys(before.seals).filter(key=>before.seals[key]!==after.seals[key]).map(key=>'before/after '+key+' changed')];
}
export function copyRuntime(inputs,owned) {
  const install=path.join(owned.directory,'install');
  for(const entry of inputs.runtime){const target=path.join(install,entry.path);fs.mkdirSync(path.dirname(target),{recursive:true});fs.copyFileSync(path.join(root,entry.path),target);
    if(observe(target).sha256!==entry.sha256)throw new Error('runtime copy hash mismatch: '+entry.path);}
  return {install,binary:path.join(install,inputs.binary)};
}
