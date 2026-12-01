// Extra actual-process scenarios; only called inside admitted runtime fixtures.
import fs from 'node:fs';
import path from 'node:path';
import assert from 'node:assert/strict';
import { spawnSync } from 'node:child_process';
import { safeChildEnv } from '../oracle/debug-native-test-records.mjs';
import { fixturePaths,seedReal,httpRequest,assertPortClosed } from './debug-native-test-runtime-io.mjs';
import { log1 } from '../oracle/debug-native-test-cases.mjs';

export async function lifecycleScenarios({scenario,start,commands,directory}) {
  for(const signal of ['SIGINT','SIGTERM'])await scenario(`LIFE-delivered-${signal}`,async()=>{
    if(process.platform==='win32')return {status:'NOT_RUN_WINDOWS_REAL_CONSOLE_DELIVERY_REQUIRED',reason:'Node child.kill does not establish Windows console signal delivery; parent must admit real console delivery fixture. No PASS inferred.'};
    const {process:service}=await start('go');try {
      await service.initialize();await httpRequest(service.port,'POST','/api/logs/single',log1);
      const result=await service.finish(signal);assert.equal(result.code,signal==='SIGINT'?130:143);assert.equal(result.signal,null);await assertPortClosed(service.port);return service.rawRecord();
    } finally {await service.forceCleanup();}
  });
  for(const kind of ['node','go'])await scenario(`LIFE-invalid-port-${kind}`,async()=>{
    const cwd=path.join(directory,`invalid-port-${kind}`);fs.mkdirSync(cwd,{recursive:true});
    const command=commands[kind],args=[...command.args,'--port','not-a-number'];
    const raw=spawnSync(command.executable,args,{cwd,env:safeChildEnv(cwd),input:'',encoding:'utf8',shell:false,windowsHide:true,timeout:12000});
    assert.equal(raw.error,undefined);assert.equal(raw.status,1);assert.equal(raw.stdout,'');assert.ok(raw.stderr.startsWith('Failed to start debug-hub:'));
    assert.equal(fs.existsSync(path.join(cwd,'.debug-hub')),false);
    return {command:{...command,args,cwd},exitCode:raw.status,stdout:raw.stdout,stderr:raw.stderr};
  });
  await scenario('STORE-cross-language-files',async()=>{
    const first=await start('node');
    try {
      await first.process.initialize();await httpRequest(first.process.port,'POST','/api/logs/single',log1);
      await first.process.rpc('tools/call',{name:'debug_hub.start_session',arguments:{sessionId:'shared',objective:'Node written',tags:{raw:'\ud800'}}});
      await first.process.forceCleanup();
      const second=await start('go');
      try {
        fs.cpSync(first.paths.data,second.paths.data,{recursive:true});
        await second.process.initialize();const logs=await second.process.rpc('tools/call',{name:'debug_hub.search_logs',arguments:{}});assert.deepEqual(JSON.parse(logs.result.content[0].text),[log1]);
        const session=await second.process.rpc('tools/call',{name:'debug_hub.get_session',arguments:{sessionId:'shared'}});assert.equal(JSON.parse(session.result.content[0].text).session.tags.raw,'\ud800');
        await second.process.rpc('tools/call',{name:'debug_hub.record_event',arguments:{sessionId:'shared',message:'Go written',payload:{raw:'<>&',surrogate:'\ud800'}}});
        assert.equal((await second.process.finish()).code,0);
        const third=await start('node');try {
          fs.cpSync(second.paths.data,third.paths.data,{recursive:true});await third.process.initialize();
          const detail=await third.process.rpc('tools/call',{name:'debug_hub.get_session',arguments:{sessionId:'shared'}});const event=JSON.parse(detail.result.content[0].text).events[0];
          assert.deepEqual(event.payload,{raw:'<>&',surrogate:'\ud800'});assert.equal(event.message,'Go written');
          return {nodeWriter:first.process.rawRecord(),go:second.process.rawRecord(),nodeReader:third.process.rawRecord(),rawEvent:event};
        } finally {await third.process.forceCleanup();}
      } finally {await second.process.forceCleanup();}
    } finally {await first.process.forceCleanup();}
  });
  await scenario('CLEANUP-real-owned-file-repeat',async()=>{
    const {process:service,paths}=await start('go');const target=path.join(paths.workspace,'instrumented.ts');
    fs.writeFileSync(target,'keep\r\n// DH:abc-long\r\nlast\r\n');
    try {
      await service.initialize();await service.rpc('tools/call',{name:'debug_hub.instrument',arguments:{sessionId:'abc',files:[{path:target,raw:{kept:true}}]}});
      const call=async dryRun=>JSON.parse((await service.rpc('tools/call',{name:'debug_hub.cleanup_instruments',arguments:{sessionId:'abc',dryRun}})).result.content[0].text);
      assert.equal((await call(true)).linesRemoved,1);assert.ok(fs.readFileSync(target,'utf8').includes('DH:abc-long'));
      assert.equal((await call(false)).linesRemoved,1);assert.equal(fs.readFileSync(target,'utf8'),'keep\r\nlast\r\n');assert.equal((await call(false)).linesRemoved,0);
      assert.ok(fs.existsSync(path.join(paths.data,'instruments/abc.json')));
      assert.equal((await service.finish()).code,0);return service.rawRecord();
    } finally {await service.forceCleanup();}
  });
}
