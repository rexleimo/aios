import assert from 'node:assert/strict';
import {existsSync,mkdirSync,readFileSync,rmSync,writeFileSync} from 'node:fs';
import path from 'node:path';
import test from 'node:test';
import {resolveAuthRuntime} from '../../../../../../lib/foundation/platform/native-runtime.mjs';
import {buildAuthToolsMcpServer} from '../../../../../../lib/tooling/components/browser/mcp/mcp-server-builders.mjs';
import {buildManagedCodexConfig,syncCodexHomeConfig} from '../../../../../../lib/clients/native/distribution/emitters/codex-config.mjs';
import {readTomlEntries} from '../../../../../../lib/clients/mcp/formats/toml-editor.mjs';
import {migrateOneMcpJsonFile} from '../../../../../../lib/tooling/components/browser/mcp/mcp-migration.mjs';
import {migrateOneMcpOpencodeJson} from '../../../../../../lib/tooling/components/browser/mcp/formats/mcp-opencode.mjs';
import {migrateOneMcpToml} from '../../../../../../lib/tooling/components/browser/mcp/formats/mcp-toml.mjs';
import {installSelectorArtifact,declaredDependency,ownedRoot,unavailable,sha256} from './fixtures/artifact.mjs';
import {installForwarder,stageFrontend,unavailableStderr,verifyRealFrontend} from './fixtures/frontend.mjs';

const entries=raw=>readTomlEntries(raw,['mcp_servers']).entries;
function assertUnavailable(root){
  for(const build of [()=>resolveAuthRuntime(root),()=>buildAuthToolsMcpServer(root),()=>buildManagedCodexConfig({rootDir:root})]){
    assert.throws(build,error=>error.message===unavailable);
  }
}

test('D5 selector: both builders preserve Auth route/env/default CDP/no cwd and browser mode independence',t=>{
  const root=ownedRoot(t),artifact=installSelectorArtifact(root);
  mkdirSync(path.join(root,'config'),{recursive:true});
  writeFileSync(path.join(root,'config','browser-profiles.json'),JSON.stringify({profiles:{default:{cdpUrl:'https://configured.example.invalid/gateway?route=kept'}}}));
  writeFileSync(path.join(root,'config','settings.json'),' {"browser":{"mcp":"none"}}');
  const env={BROWSER_USE_CDP_URL:'https://override.example.invalid/tunnel',CUSTOM_AUTH_VALUE:'用户 <>&',AIOS_CRED_JIMENG_USERNAME:'synthetic-username'};
  const built=buildAuthToolsMcpServer(root,{env});
  assert.deepEqual(built,{type:'stdio',command:artifact.binary,args:['auth'],startupTimeoutSec:30,env});
  assert.equal(Object.hasOwn(built,'cwd'),false);
  const managed=entries(buildManagedCodexConfig({rootDir:root,existingAuth:{env}}))['aios-auth-tools'];
  assert.deepEqual(managed,{type:'stdio',command:artifact.binary,args:['auth'],startup_timeout_sec:30,env});
  for(const value of [buildAuthToolsMcpServer(root),entries(buildManagedCodexConfig({rootDir:root}))['aios-auth-tools']]){
    assert.equal(value.env.BROWSER_USE_CDP_URL,'https://configured.example.invalid/gateway?route=kept');assert.equal(Object.hasOwn(value,'cwd'),false);
  }
  const target=path.join(root,'project.json');writeFileSync(target,JSON.stringify({mcpServers:{'aios-auth-tools':{command:'old-auth',env}}}));
  const before=readFileSync(target,'utf8'),planned=migrateOneMcpJsonFile(target,root,{mode:'none'});
  assert.equal(readFileSync(target,'utf8'),before,'builder preview must be read-only');
  const parsed=JSON.parse(planned.nextRaw);assert.equal(parsed.mcpServers['mcp-browser-use'],undefined);
  assert.equal(parsed.mcpServers['aios-auth-tools'].command,artifact.binary);assert.deepEqual(parsed.mcpServers['aios-auth-tools'].env,env);
  writeFileSync(path.join(root,'config','browser-profiles.json'),JSON.stringify({profiles:{default:{cdpPort:9456}}}));
  assert.equal(buildAuthToolsMcpServer(root).env.BROWSER_USE_CDP_URL,'http://127.0.0.1:9456');
});

test('D5 selector: absent/stale/malformed/wrong-hash/incomplete artifacts fail closed with exact error',async t=>{
  const cases={
    'absent binary':artifact=>rmSync(artifact.binary),
    'absent manifest':artifact=>rmSync(artifact.manifest),
    'malformed manifest':artifact=>writeFileSync(artifact.manifest,'{invalid'),
    'null manifest':artifact=>writeFileSync(artifact.manifest,'null'),
    'wrong runtime':artifact=>({...artifact.declaration,runtime:'other'}),
    'wrong schema':artifact=>({...artifact.declaration,schemaVersion:2}),
    'wrong hash':artifact=>({...artifact.declaration,binarySha256:'0'.repeat(64)}),
    'replaced binary':artifact=>writeFileSync(artifact.binary,'replaced bytes'),
    'missing auth':artifact=>({...artifact.declaration,services:['shell','memory']}),
    'missing cred':artifact=>({...artifact.declaration,commands:['contextdb']}),
    'missing commands':artifact=>({...artifact.declaration,commands:undefined}),
    'invalid commands':artifact=>({...artifact.declaration,commands:'cred'}),
    'invalid services':artifact=>({...artifact.declaration,services:'auth'}),
    'invalid dependencies':artifact=>({...artifact.declaration,nativeDependencies:[]}),
  };
  for(const [name,mutate] of Object.entries(cases))await t.test(name,t=>{
    const root=ownedRoot(t),artifact=installSelectorArtifact(root),declaration=mutate(artifact);
    if(declaration&&typeof declaration==='object')writeFileSync(artifact.manifest,JSON.stringify(declaration));
    assertUnavailable(root);
  });
});

test('D5 selector: dependencies covering Auth service OR cred command require authenticated manifest and payload',async t=>{
  for(const coverage of [{services:['auth'],commands:[]},{services:['other'],commands:['cred']}]){
    for(const defect of ['none','missing manifest','changed manifest','missing payload','changed payload','malformed payload manifest','escaped manifest','bad payload name'])await t.test(`${coverage.services[0]}/${coverage.commands.join(',')||'-'} ${defect}`,t=>{
      const root=ownedRoot(t),artifact=installSelectorArtifact(root),dependency=declaredDependency(artifact,coverage);
      if(defect==='missing manifest')rmSync(dependency.manifest);
      if(defect==='changed manifest')writeFileSync(dependency.manifest,dependency.raw+'\n');
      if(defect==='missing payload')rmSync(dependency.file);
      if(defect==='changed payload')writeFileSync(dependency.file,'modified');
      if(defect==='escaped manifest')dependency.declaration.manifest='../outside.json';
      if(defect==='malformed payload manifest'||defect==='bad payload name'){
        const raw=defect==='malformed payload manifest'?'{}':JSON.stringify({files:{payload:{name:'../payload.bin',sha256:sha256('owned synthetic dependency')}}});
        writeFileSync(dependency.manifest,raw);dependency.declaration.manifestSha256=sha256(raw);
      }
      writeFileSync(artifact.manifest,JSON.stringify({...artifact.declaration,nativeDependencies:{owned:dependency.declaration}}));
      if(defect==='none')assert.equal(buildAuthToolsMcpServer(root).command,artifact.binary);else assertUnavailable(root);
    });
  }
});

test('D5 Codex sync: actual Temp config write preserves Auth env and is byte-idempotent',async t=>{
  const root=ownedRoot(t),artifact=installSelectorArtifact(root),home=path.join(root,'home'),target=path.join(home,'config.toml');
  mkdirSync(home,{recursive:true});
  const env={BROWSER_USE_CDP_URL:'https://existing.example.invalid/cdp?path=kept',CUSTOM_AUTH:'keep 用户 <>&',AIOS_CRED_JIMENG_USERNAME:'synthetic-user'};
  writeFileSync(target,['model = "human-model"','[mcp_servers.aios-auth-tools]','command = "old-auth"','args = ["old"]','[mcp_servers.aios-auth-tools.env]',...Object.entries(env).map(([key,value])=>`${key} = ${JSON.stringify(value)}`),'[mcp_servers.personal]','command = "keep-personal"',''].join('\n'));
  const first=await syncCodexHomeConfig({rootDir:root,env:{CODEX_HOME:home}});assert.equal(first.status,'updated');
  const text=readFileSync(target,'utf8'),auth=entries(text)['aios-auth-tools'];
  assert.equal(auth.command,artifact.binary);assert.deepEqual(auth.args,['auth']);assert.deepEqual(auth.env,env);
  assert.match(text,/model = "human-model"/);assert.equal(entries(text).personal.command,'keep-personal');
  assert.equal((text.match(/^\[mcp_servers\.aios-auth-tools\]$/gm)||[]).length,1);
  assert.equal((await syncCodexHomeConfig({rootDir:root,env:{CODEX_HOME:home}})).status,'reused');
  assert.equal(readFileSync(target,'utf8'),text);
});

test('D5 Codex sync: unavailable artifact leaves existing configuration bytes unchanged',async t=>{
  for(const defect of ['absent','stale','malformed','missing cred'])await t.test(defect,async t=>{
    const root=ownedRoot(t),artifact=installSelectorArtifact(root),home=path.join(root,'home'),target=path.join(home,'config.toml');
    mkdirSync(home,{recursive:true});const before='# user bytes\r\nmodel = "keep"\r\n';writeFileSync(target,before);
    if(defect==='absent')rmSync(artifact.binary);if(defect==='stale')writeFileSync(artifact.binary,'changed');
    if(defect==='malformed')writeFileSync(artifact.manifest,'{invalid');
    if(defect==='missing cred')writeFileSync(artifact.manifest,JSON.stringify({...artifact.declaration,commands:[]}));
    await assert.rejects(syncCodexHomeConfig({rootDir:root,env:{CODEX_HOME:home}}),error=>error.message===unavailable);
    assert.equal(readFileSync(target,'utf8'),before);assert.equal(existsSync(`${target}.tmp.${process.pid}`),false);
  });
});

test('D5 whole writer: unbuilt Auth refuses OpenCode/TOML migration without changing configuration bytes',async t=>{
  for(const [format,migrate,before] of [['json',migrateOneMcpOpencodeJson,'{ "theme": "keep", "mcp": {} }\r\n'],['toml',migrateOneMcpToml,'# human config\r\nmodel = "keep"\r\n']])await t.test(format,t=>{
    const root=ownedRoot(t),target=path.join(root,`config.${format}`);writeFileSync(target,before);
    assert.throws(()=>migrate(target,root),error=>error.message===unavailable);
    assert.equal(readFileSync(target,'utf8'),before);
    const absent=path.join(root,`absent.${format}`);
    assert.throws(()=>migrate(absent,root),error=>error.message===unavailable);
    assert.equal(existsSync(absent),false);
  });
});

test('D5 frontend: missing/stale/malformed/incomplete artifact fails before any Python fallback',async t=>{
  // Deliberately keep the host PATH. A Python installation must not turn an
  // unavailable Go artifact into success or a different fallback diagnostic.
  for(const defect of ['absent','absent manifest','stale','wrong hash','malformed','missing cred','missing auth'])await t.test(defect,async t=>{
    const staged=await stageFrontend(t),artifact=installSelectorArtifact(staged.root);
    if(defect==='absent')rmSync(artifact.binary);
    if(defect==='absent manifest')rmSync(artifact.manifest);
    if(defect==='stale')writeFileSync(artifact.binary,'modified');
    if(defect==='malformed')writeFileSync(artifact.manifest,'{invalid');
    if(defect==='wrong hash')writeFileSync(artifact.manifest,JSON.stringify({...artifact.declaration,binarySha256:'0'.repeat(64)}));
    if(defect==='missing cred')writeFileSync(artifact.manifest,JSON.stringify({...artifact.declaration,commands:[]}));
    if(defect==='missing auth')writeFileSync(artifact.manifest,JSON.stringify({...artifact.declaration,services:[]}));
    const result=await staged.invoke(['get','jimeng']);
    assert.ok(result.code===1&&result.stdout===''&&result.stderr===unavailableStderr,'Frontend did not fail closed with exact empty-stdout diagnostic');
  });
});

test('D5 frontend: synthetic executable proves literal argv/stdout/stderr/status forwarding only',async t=>{
  const staged=await installForwarder(t),syntheticSecret='synthetic-password-中文-\"\\\n$()`;&|';
  for(const args of [['set','jimeng',' spaced account ',syntheticSecret],['get','jimeng',''],['list'],['delete','jimeng','custom'],['set-username','jimeng','用户 <>&']]){
    const result=await staged.invoke(args);let forwarded;
    try{forwarded=JSON.parse(result.stdout);}catch{assert.fail('Forwarder did not return JSON argv');}
    assert.ok(result.code===17&&result.stderr==='synthetic-forwarder-stderr\n'&&JSON.stringify(forwarded)===JSON.stringify(['cred',...args]),'Literal argv or stream/status forwarding differed');
  }
});

// Explicit test artifact precondition. With no parent build/hash, only the
// selector/forwarding facets above run; reports keep real integration PENDING.
if(process.env.AIOS_AUTH_TEST_NATIVE_BINARY||process.env.AIOS_AUTH_TEST_NATIVE_SHA256){
  test('D5 actual native frontend: parent artifact, five verbs, usage and platform errors propagate exactly',async t=>{
    const proof=await verifyRealFrontend(t,{binary:process.env.AIOS_AUTH_TEST_NATIVE_BINARY,expectedSha256:process.env.AIOS_AUTH_TEST_NATIVE_SHA256});
    assert.equal(proof.fiveVerbs,true);assert.equal(proof.sourceBinaryUnchanged,true);
    const env={BROWSER_USE_CDP_URL:'https://real-artifact-config.example.invalid/cdp',KEEP_AUTH:'yes'};
    const browser=buildAuthToolsMcpServer(proof.root,{env});
    const codex=entries(buildManagedCodexConfig({rootDir:proof.root,existingAuth:{env}}))['aios-auth-tools'];
    for(const entry of [browser,codex]){assert.equal(entry.command,proof.binary);assert.deepEqual(entry.args,['auth']);assert.deepEqual(entry.env,env);assert.equal(Object.hasOwn(entry,'cwd'),false);}
  });
}
