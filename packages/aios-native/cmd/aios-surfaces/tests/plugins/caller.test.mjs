import assert from 'node:assert/strict';
import fs from 'node:fs';
import path from 'node:path';
import { pathToFileURL } from 'node:url';
import { spawn } from 'node:child_process';
import { createInterface } from 'node:readline';
const [binary,root,adapter] = process.argv.slice(2);
const {CallerValues} = await import(pathToFileURL(path.join(adapter,'caller.mjs')).href);
const write = (name,value) => { const file=path.join(root,name); fs.mkdirSync(path.dirname(file),{recursive:true});fs.writeFileSync(file,typeof value==='string'?value:JSON.stringify(value)); };
const manifest = (id,sources,usage=false) => ({schemaVersion:1,id,version:'1.0.0',contributes:{middleware:sources.map(source=>({source})),...(usage?{onUsage:[{}]}:{})}});
let observations=0;
async function run({body={},context={},sources=[],registry,plugins,check}) {
  write('config/plugins.json',registry??{schemaVersion:1,plugins:[{id:'alpha',manifest:'alpha',enabled:true}]});
  write('alpha/manifest.json',manifest('alpha',sources,true));
  for (const [id,value] of Object.entries(plugins??{})) write(id+'/manifest.json',value);
  const values=new CallerValues(),original=values.retain(body),ctx=values.retain(context),operations=[];
  const child=spawn(binary,['-test.run=^TestContributedGatewayOriginalCaller$'],{cwd:root,env:{...process.env,AIOS_CALLER_GATEWAY_CHILD:'1'},windowsHide:true,stdio:['pipe','pipe','pipe']});
  const closed=new Promise((resolve,reject)=>{child.once('error',reject);child.once('close',(code,signal)=>resolve({code,signal}));});
  let stderr=''; child.stderr.on('data',chunk=>stderr+=chunk);
  child.stdin.write(JSON.stringify({root,body:original,context:ctx,row:{modelId:'safe',status:503,usage:{prompt_tokens:'3',completion_tokens:2}}})+'\n');
  let reply;
  for await (const line of createInterface({input:child.stdout})) {
    if (!line.startsWith('{')) continue;
    const message=JSON.parse(line);
    if (message.callback) {
      const request=message.callback;
      operations.push([request.operation,request.view?.id,request.key]);
      let answer;
      try { answer={result:values.execute(request)}; } catch(error) { answer={error:String(error.message)}; }
      child.stdin.write(JSON.stringify(answer)+'\n');
    } else if (message.done) { reply=message;child.stdin.end(); }
  }
  assert.deepEqual(await closed,{code:0,signal:null},stderr);
  assert(reply,'missing native chain response');
  await check({reply,values,original,operations});
  values.execute({operation:'release',arguments:reply.result.retained});
  values.dispose();
  observations++;
}
await run({registry:'{',check:({reply,original})=>{
  assert.equal(reply.error,'');assert.equal(reply.result.body.id,original.id);
  assert.deepEqual(reply.snapshot.Loaded,[]);assert.equal(reply.snapshot.Failed[0].id,'plugins.json');
}});
const shared={x:1};
await run({body:{model:'safe',stream:false,shared},context:{shared},
  registry:{schemaVersion:1,plugins:[{id:'alpha',manifest:'alpha',enabled:true},{id:'missing',manifest:'missing',enabled:true},{id:'disabled',manifest:'disabled',enabled:false},{id:'beta',manifest:'beta',enabled:true}]},
  sources:[`function onRequest(body,ctx){if(body.shared!==ctx.shared)throw Error('alias');body.extra='one';return body;}`],
  plugins:{beta:manifest('beta',[
    `function onRequest(body){body.model='denied';return body;}`,
    `function onRequest(){throw Error('fail-open');}`,
    `function onRequest(body){body.extra='discarded';}`,
    `function onRequest(body){body.extra+='two';return body;}`])},
  check:({reply,values,original})=>{
    assert.equal(reply.error,'');assert.deepEqual(reply.snapshot.Loaded,['alpha','beta']);
    assert.equal(reply.snapshot.Failed[0].id,'missing');assert.deepEqual(reply.snapshot.UsageCollectors,['alpha']);
    assert.equal(values.value(reply.result.body).extra,'onetwo');assert.equal(values.value(original).extra,undefined);
    assert.deepEqual(reply.result.results.map(x=>[x.failed,x.reason??'',x.applied??false]),[[false,'',true],[true,'changed protected field',false],[true,'hook onRequest threw',false],[false,'',false],[false,'',true]]);
    assert.equal(reply.aggregate.calls,1);assert.equal(reply.aggregate.errors,1);assert.equal(reply.aggregate.tokens.input_tokens,3);assert.equal(reply.aggregate.byModel.safe.tokens,5);
  }});
for (const [source,reads,reason] of [
  ['function onRequest(',[], 'plugin source is not valid JS'],
  ['function absent(){}',[], ''],
  ['function onRequest(body){body.extra=1;}', ['model','stream','tools','tool_choice'],''],
  ["function onRequest(body){body.model='other';return body;}",['model','stream','tools','tool_choice','model'],'changed protected field'],
  ['function onRequest(body){return body;}', ['model','stream','tools','tool_choice','model','stream','tools','tool_choice'],''],
]) {
  const observed=[],body={};
  for(const [key,value] of Object.entries({model:'safe',stream:false,tools:[],tool_choice:'auto'})) Object.defineProperty(body,key,{enumerable:true,get(){observed.push(key);return value;}});
  await run({body,sources:[source],check:({reply,values,original,operations})=>{
    assert.equal(reply.error,'');assert.deepEqual(observed,reads);
    assert.equal(reply.result.results[0].reason??'',reason);
    if (!reply.result.results[0].applied) assert.equal(reply.result.body.id,original.id);
    else assert.notEqual(values.value(reply.result.body),body);
    if(reason==='changed protected field') assert.deepEqual(operations.filter(x=>x[0]==='property-json').map(x=>x[2]),['model','model']);
  }});
}
let count=0;
const hostile={get model(){if(++count===2)throw Error('caller getter');return 'safe';}};
await run({body:hostile,sources:['function onRequest(body){return body;}'],check:({reply})=>{assert.equal(reply.error,'caller getter');assert.equal(count,2);}});
for(const [source,message] of [
  ['function onRequest(){return null;}',/Cannot read properties of null/],
  ['function onRequest(){return {model:1n};}',/serialize a BigInt/],
  ['function onRequest(){const x={};x.x=x;return {model:x};}',/circular structure/],
]) await run({body:{model:'safe'},sources:[source],check:({reply,operations})=>{
  assert.match(reply.error,message);assert.equal(operations.filter(x=>x[0]==='property-json').length,1);
}});
await run({body:{model:'safe',uncloneable(){}},sources:['function onRequest(){return {};}'],check:({reply,original})=>{
  assert.equal(reply.error,'');assert.equal(reply.result.results[0].reason,'hook result is not cloneable');assert.equal(reply.result.body.id,original.id);
}});
console.log(JSON.stringify({observations,originalCaller:true,publicAPI:'Store.ContributedGatewayHooks -> Hooks.RequestViews / Usage',policyInGo:true}));
