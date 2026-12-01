import assert from 'node:assert/strict';
import { scenario } from '../public/runtime/registry.mjs';
import { withApp } from '../public/runtime/factory.mjs';
import { scriptedExchange } from '../public/runtime/upstream.mjs';
import { intake,models,success } from '../routing/fixtures.mjs';
export const scenarios=[];
const add=(id,execute)=>scenarios.push(scenario('JS-'+id,execute,{port:'ACTUAL_CALLER_CLOSURE_WITH_GO_BACKED_FACTORY'}));
async function hookCase(hook,observe,{count=1,body=intake()}={}){
  let exchange;await withApp(({base})=>({registry:models(base,['A']),env:{},pluginOnRequest:hook,fetchImpl:(exchange=scriptedExchange(Array.from({length:count},()=>success))).fetchImpl}),async({request,built})=>{
    for(let index=0;index<count;index++){const response=await request('/v1/messages',body);assert.equal(response.status,200);await response.text();}
    exchange.complete();await observe(exchange.calls.map(call=>JSON.parse(new TextDecoder().decode(call.body))),built);
  });
}
add('closure',async()=>{let counter=0;await hookCase(body=>{body.captured=++counter;},bodies=>assert.deepEqual(bodies.map(body=>body.captured),[1,2]),{count:2});});
add('undefined-mutation',()=>hookCase((body,context)=>{assert.deepEqual(context,{protocol:'claude',client:'',role:''});body.captured='retained';},bodies=>assert.equal(bodies[0].captured,'retained')));
add('object-return',()=>hookCase(body=>({...body,messages:[{role:'user',content:'replacement'}]}),bodies=>assert.deepEqual(bodies[0].messages,[{role:'user',content:'replacement'}])));
for(const [suffix,value] of [['scalar-return--number',17],['scalar-return--string','fixture'],['scalar-return--boolean',false],['scalar-return--null',null],['array-return',[]]])add(suffix,()=>hookCase(body=>{body.changed='caller';return value;},bodies=>assert.equal(bodies[0].changed,'caller')));
add('direct-throw',async()=>{let exchange;await withApp(({base})=>({registry:models(base,['A']),env:{},pluginOnRequest:()=>{throw new Error('synthetic-direct-hook');},fetchImpl:(exchange=scriptedExchange([])).fetchImpl}),async({request,built})=>{const response=await request('/v1/messages',intake());assert.equal(response.status,500);assert.equal((await response.json()).error.code,'GATEWAY_INTERNAL_ERROR');assert.equal(built.decisions.length,1);assert.equal(built.decisions[0].status,500);assert.equal(built.decisions[0].error,'GATEWAY_INTERNAL_ERROR');exchange.complete();});});
add('masked-order',()=>hookCase(body=>{assert(!JSON.stringify(body).includes('fixture.person@example.invalid'));assert.match(body.messages[0].content,/\{\{EMAIL_[a-f0-9]{8}\}\}/u);body.observed='after-mask';},bodies=>assert.equal(bodies[0].observed,'after-mask'),{body:intake({messages:[{role:'user',content:'fixture.person@example.invalid'}]})}));
for(const suffix of ['decision-order','decision-throw','usage-throw','freeze-shallow'])add(suffix,async()=>{
  let built,exchange;const events=[];
  await withApp(({base})=>({registry:models(base,['A']),env:{},fetchImpl:(exchange=scriptedExchange([success])).fetchImpl,onDecision:row=>{
    assert.equal(built.decisions.length,1);assert.equal(built.decisions[0],row);assert(Object.isFrozen(row));events.push('decision');
    if(suffix==='decision-throw')throw new Error('synthetic-observer');
    if(suffix==='freeze-shallow'){assert.throws(()=>{row.status=418;},TypeError);assert(!Object.isFrozen(row.usage));row.usage.fixture='nested-mutable';}
  },onPluginUsage:row=>{assert.equal(row,built.decisions[0]);events.push('usage');if(suffix==='usage-throw')throw new Error('synthetic-usage');}}),async context=>{
    built=context.built;const response=await context.request('/v1/messages',intake());assert.equal(response.status,['decision-throw','usage-throw'].includes(suffix)?500:200);await response.text();assert.equal(built.decisions.length,1);assert.equal(built.decisions[0].status,200);assert.deepEqual(events,suffix==='decision-throw'?['decision']:['decision','usage']);if(suffix==='freeze-shallow')assert.equal(built.decisions[0].usage.fixture,'nested-mutable');exchange.complete();
  });
});
add('fetch-cancel',async()=>{
  let enter,finish,signal,dispose;const entered=new Promise(resolve=>{enter=resolve;}),late=new Promise(resolve=>{finish=resolve;}),disposed=new Promise(resolve=>{dispose=resolve;});let calls=0;
  await withApp(({base})=>({registry:models(base,['A']),env:{},fetchImpl:(_url,options)=>{calls++;signal=options.signal;enter();return late;}}),async({request,built})=>{
    const controller=new AbortController();const pending=request('/v1/messages',intake(),{signal:controller.signal});await entered;controller.abort();const response=await pending;assert.equal(response.status,499);await response.text();assert.equal(signal.aborted,true);
    finish(new Response(new ReadableStream({cancel(){dispose();}})));await disposed;assert.equal(calls,1);assert.equal(built.decisions.length,1);assert.equal(built.decisions[0].status,499);
  });
});
