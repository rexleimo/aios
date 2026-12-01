// One closed real-public positive contract. Pure control records never become native passes.
import fs from 'node:fs';
import path from 'node:path';
import {spawn} from 'node:child_process';
import {prompt,reply} from './execution-native-permanent-fixture.mjs';
import {hash,delay,filesUnder,json} from './execution-native-permanent-io.mjs';
import {identity,settleFixture} from './execution-native-permanent-ownership.mjs';

export function assertScenario(actual,fixture,owned) {
  const violations=[];
  const check=(pass,id)=>{if(!pass)violations.push(id);};
  check(actual.exitCode===0,'public-exit-zero');check(actual.stdout===reply+'\n','exact-public-stdout');
  const call=actual.call;
  check(!!call,'actual-fake-codex-launched');
  check(actual.invocations?.length===1&&actual.invocations[0].invocationId===call?.invocationId&&actual.invocations[0].pid===call?.pid,'exactly-one-client-start-no-hidden-retry');
  if(call){
    check(call.nonce===owned.nonce&&call.marker==='closed-synthetic-codex-v1','fixture-owned-nonce');
    check(JSON.stringify(call.argv)===JSON.stringify(['exec','-']),'exact-invocation-no-extra-permissions');
    check(call.cwd===fixture.caller&&call.workspace===fixture.workspace&&call.cwd!==call.workspace,'caller-workspace-cwd');
    check(call.stdinBytes>0&&call.stdinBytes===Buffer.byteLength(actual.stdin)&&call.stdinSHA256===hash(actual.stdin),'exact-captured-stdin-integrity');
    check(actual.stdin.includes(prompt),'managed-request-reaches-stdin');
    check(call.stdout===reply&&call.stderr===''&&actual.rawClientStdout===reply,'exact-raw-client-output');
    check(call.PATH===fixture.env.PATH,'isolated-native-path');
  }
  check(!actual.forbiddenEffects.length,'no-config-bootstrap-checkpoint-effects');
  check(actual.context?.eventsValid===true&&actual.context?.checkpointFree===true,'managed-context-events-without-checkpoint');
  check(actual.context?.metricsValid===true,'real-pre-send-post-receive-metrics');
  check(actual.joins?.complete===true&&!actual.joins?.forced&&actual.joins.proofs.length===2&&actual.joins.proofs.every(x=>x.state==='original-gone'),'owned-child-grandchild-native-barrier');
  check(actual.readerJoins?.stdout===true&&actual.readerJoins?.stderr===true&&actual.readerJoins?.wait===true,'all-public-process-readers-and-wait-joined');
  return violations;
}
export function classify(actual,violations) {
  if(actual.infrastructure?.length||!actual.readerJoins?.wait||!actual.readerJoins?.stdout||!actual.readerJoins?.stderr||actual.joins?.forced||actual.joins?.complete===false)return 2;
  return violations.length?1:0;
}
export function effectInventory(fixture) {
  const files=filesUnder(fixture.workspace);
  const extra=[fixture.caller,path.join(fixture.directory,'home'),path.join(fixture.directory,'appdata'),path.join(fixture.directory,'local')].flatMap(filesUnder);
  const forbidden=files.filter(item=>/(?:^|\/)(?:config|settings|opencode)\.[^/]+$|\/\.codex\/|\/\.aios\/tasks\/|\/checkpoints?\/|continuity|handoff/u.test(item.path)||item.path.includes('l1-checkpoints')&&item.bytes!==0);
  const forbiddenDirs=['.aios/tasks','.codex','.claude'].filter(name=>fs.existsSync(path.join(fixture.workspace,name))).map(name=>({path:path.join(fixture.workspace,name),kind:'forbidden-directory'}));
  return {files,extra,forbidden:[...forbidden,...extra,...forbiddenDirs]};
}
export function contextInventory(fixture) {
  const sessions=path.join(fixture.workspace,'.aios/context-db/sessions');
  if(!fs.existsSync(sessions))return {eventsValid:false,checkpointFree:false,metricsValid:false};
  const dirs=fs.readdirSync(sessions);if(dirs.length!==1)return {eventsValid:false,checkpointFree:false,metricsValid:false};
  const location=path.join(sessions,dirs[0]),meta=json(path.join(location,'meta.json')),state=json(path.join(location,'state.json'));
  const events=fs.readFileSync(path.join(location,'l2-events.jsonl'),'utf8').trim().split('\n').filter(Boolean).map(JSON.parse);
  const metrics=filesUnder(path.join(fixture.workspace,'.aios/interception/metrics')).flatMap(item=>fs.readFileSync(path.resolve(item.path),'utf8').trim().split('\n').filter(Boolean).map(JSON.parse));
  return {meta,state,events,metrics,
    eventsValid:meta.agent==='codex-cli'&&events.length===2&&events[0].role==='user'&&events[0].text===prompt&&events[1].role==='assistant'&&events[1].text===reply,
    checkpointFree:state.lastCheckpointSeq===0&&state.lastCheckpointAt===null&&fs.readFileSync(path.join(location,'l1-checkpoints.jsonl'),'utf8')==='',
    metricsValid:metrics.length===2&&metrics[0].event_kind==='pre_send'&&metrics[1].event_kind==='post_receive'&&metrics.every(x=>x.client_id==='codex-cli'&&x.host_level==='L2'&&x.mode==='tight'&&!x.uncontrolled)};
}
export async function exercisePublic(executable,fixture,owned) {
  const actual={stdout:'',stderr:'',exitCode:null,signal:null,infrastructure:[],readerJoins:{stdout:false,stderr:false,wait:false},
    command:{executable,args:fixture.args,cwd:fixture.caller,shell:false},identities:null,forbiddenEffects:[]};
  const child=spawn(executable,fixture.args,{cwd:fixture.caller,env:fixture.env,windowsHide:true,stdio:['ignore','pipe','pipe']});
  let closed=false,readyHandled=false;
  const monitor=async()=>{
    while(!closed) {
      const file=path.join(owned.directory,'client.json');
      if(!readyHandled&&fs.existsSync(file)){
        readyHandled=true;
        try{
          const call=json(file);if(call.nonce!==owned.nonce)throw new Error('foreign fixture nonce');
          actual.call=call;const client=await identity(call.pid),leaf=await identity(call.leafPid);
          if(client.state!=='alive'||leaf.state!=='alive')throw new Error('initial owned creation identities unavailable');
          actual.identities={client,leaf};
          fs.writeFileSync(path.join(owned.directory,'.release.pending'),JSON.stringify({nonce:owned.nonce}),{flag:'wx'});
          fs.renameSync(path.join(owned.directory,'.release.pending'),path.join(owned.directory,'release.json'));
        }catch(error){actual.infrastructure.push(error.message);}
      }
      await delay(30);
    }
  };
  const monitorPromise=monitor();
  const stdoutFile=path.join(owned.directory,'native.stdout.bin'),stderrFile=path.join(owned.directory,'native.stderr.bin');
  fs.writeFileSync(stdoutFile,'',{flag:'wx'});fs.writeFileSync(stderrFile,'',{flag:'wx'});
  child.stdout.on('data',x=>{actual.stdout+=x;fs.appendFileSync(stdoutFile,x);});child.stderr.on('data',x=>{actual.stderr+=x;fs.appendFileSync(stderrFile,x);});
  child.stdout.on('end',()=>{actual.readerJoins.stdout=true;});child.stderr.on('end',()=>{actual.readerJoins.stderr=true;});
  child.on('error',error=>actual.infrastructure.push('public spawn: '+error.message));
  const timer=setTimeout(()=>{actual.infrastructure.push('test watchdog timeout; not a public RED');child.kill();},30000);
  await new Promise(resolve=>child.on('close',(code,signal)=>{clearTimeout(timer);actual.exitCode=code;actual.signal=signal;actual.readerJoins.wait=true;closed=true;resolve();}));
  await monitorPromise;
  if(actual.identities){actual.joins=await settleFixture(owned,actual.identities);if(actual.joins.forced||!actual.joins.complete)actual.infrastructure.push('native lifetime barrier absent/unproved; fixture remediation, not admissible RED');}
  else actual.joins={complete:true,forced:false,proofs:[]};
  actual.stdin=fs.existsSync(path.join(owned.directory,'client.stdin.bin'))?fs.readFileSync(path.join(owned.directory,'client.stdin.bin'),'utf8'):'';
  actual.rawClientStdout=fs.existsSync(path.join(owned.directory,'client.stdout.bin'))?fs.readFileSync(path.join(owned.directory,'client.stdout.bin'),'utf8'):'';
  actual.invocations=fs.readdirSync(owned.directory).filter(name=>/^invocation-[a-f0-9-]+\.json$/u.test(name)).map(name=>json(path.join(owned.directory,name)));
  actual.effects=effectInventory(fixture);actual.forbiddenEffects=actual.effects.forbidden;
  actual.context=contextInventory(fixture);
  if(fs.existsSync(path.join(owned.directory,'leaf-self-deadline.json')))actual.infrastructure.push('fixture emergency self-deadline used');
  // A setup/runtime crash is never converted to a behavior RED just because status is nonzero.
  if(actual.signal||actual.exitCode===null||/fatal error:|panic:|cannot find module|module_not_found|dll.*(?:missing|not found)|failed to load.*(?:icu|library)/iu.test(actual.stderr))actual.infrastructure.push('runtime/import/dependency failure');
  if(!actual.call&&actual.exitCode!==0&&actual.stderr!=='Native CLI command not implemented: ctx-agent\n')actual.infrastructure.push('non-attributable public failure before fixture launch');
  actual.cleanupSafe=actual.readerJoins.stdout&&actual.readerJoins.stderr&&actual.readerJoins.wait&&actual.joins.complete&&(!actual.call||!!actual.identities);
  return actual;
}
