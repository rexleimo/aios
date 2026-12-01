import assert from 'node:assert/strict';
import { scenario } from '../public/runtime/registry.mjs';
import { withGateway } from '../public/runtime/factory.mjs';
import { scriptedExchange } from '../public/runtime/upstream.mjs';
import { group,intake,success } from '../routing/fixtures.mjs';
import { responseVector,streamVector } from '../wire/fixtures/responses.mjs';
export const scenarios=[];const add=(id,execute)=>scenarios.push(scenario('RETRY-'+id,execute,{port:'REAL_GO_ATTEMPT_COORDINATOR_OBSERVED_AT_SOURCE_CALLBACK_TRANSPORT'}));
const deny=status=>new Response('{"error":{"message":"fixture rejection"}}',{status,headers:{'content-type':'application/json'}});
function accounts(doc,count=2){doc.providers.pA={...doc.providers.pA,authMode:'required',accounts:Array.from({length:count},(_,index)=>({id:['one','two','three'][index],apiKey:'fixture-account-'+index}))};return doc;}
async function chain(steps,status,models,attemptStatuses,{count=2,stream=false,code=null}={}){
  let exchange;await withGateway(({base})=>{exchange=scriptedExchange(steps);return {registry:accounts(group(base),count),env:{},masking:false,fetchImpl:exchange.fetchImpl};},async({client,server})=>{
    const response=await client('/v1/messages',intake({model:'aios/group/G',stream}));assert.equal(response.status,status);const text=await response.text();if(code)assert.equal(JSON.parse(text).error.code,code);
    exchange.complete();assert.deepEqual(exchange.calls.map(call=>JSON.parse(new TextDecoder().decode(call.body)).model),models.map(id=>'Vendor-'+id));
    assert.equal(server.decisions.length,1);const row=server.decisions[0];assert.equal(row.status,status);assert.equal(row.modelId,models.at(-1));assert.deepEqual(row.attempts.map(item=>item.status),attemptStatuses);assert.equal(row.failoverCount??0,new Set(models).size-1);
  });
}
for(const status of [401,402,429])add('definitive-'+status,()=>chain([()=>deny(status),()=>deny(status),success],200,['A','A','B'],[status,status,200]));
for(const status of [408,500,502,503])add('account-'+status,()=>chain([()=>deny(status),success],200,['A','A'],[status,200]));
add('network',()=>chain([new Error('synthetic pre-response network'),success],200,['A','A'],[502,200]));
add('mixed-401-500-401',()=>chain([()=>deny(401),()=>deny(500),()=>deny(401)],401,['A','A','A'],[401,500,401],{count:3}));
add('mixed-network-429',()=>chain([new Error('synthetic pre-response network'),()=>deny(429)],429,['A','A'],[502,429]));
add('redirect',()=>chain([()=>new Response(null,{status:302,headers:{location:'http://127.0.0.1:1/must-not-follow'}})],502,['A'],[502],{code:'UPSTREAM_REDIRECT_REJECTED'}));
const failedBody=(partial=false,type='application/json')=>new Response(new ReadableStream({start(controller){if(partial)controller.enqueue(new TextEncoder().encode('{"prefix":'));queueMicrotask(()=>controller.error(new Error('synthetic body read')));}}),{headers:{'content-type':type}});
for(const [id,partial,stream] of [['body-failure',false,false],['partial-json',true,false],['first-sse-failure',false,true]])add(id,()=>chain([()=>failedBody(partial,stream?'text/event-stream':'application/json')],502,['A'],[502],{stream,code:'UPSTREAM_UNREACHABLE'}));
add('mode-mismatch',async()=>{for(const stream of [true,false])await chain([()=>stream?success():new Response('data: fixture\n\n',{headers:{'content-type':'text/event-stream'}})],502,['A'],[],{stream,code:'INVALID_UPSTREAM_RESPONSE'});});
for(const id of ['after-commit'])add(id,async()=>{
  let exchange,fail;await withGateway(({base})=>{exchange=scriptedExchange([()=>new Response(new ReadableStream({start(controller){controller.enqueue(new TextEncoder().encode('data: prefix\n\n'));fail=()=>controller.error(new Error('synthetic later read'));}}),{headers:{'content-type':'text/event-stream'}})]);return {registry:accounts(group(base)),env:{},masking:false,fetchImpl:exchange.fetchImpl};},async({client,server})=>{
    const response=await client('/v1/messages',intake({model:'aios/group/G',stream:true}));assert.equal(response.status,200);const reader=response.body.getReader();let text='';
    try{const first=await reader.read();assert.equal(first.done,false);text+=new TextDecoder().decode(first.value);fail();try{for(;;){const part=await reader.read();if(part.done)break;text+=new TextDecoder().decode(part.value);}}catch{}assert(!text.includes('[DONE]')&&!text.includes('message_stop'));}finally{reader.releaseLock();}
    exchange.complete();assert.equal(server.decisions.length,1);assert.equal(server.decisions[0].status,502);assert.equal(server.decisions[0].error,'UPSTREAM_BODY_ERROR');assert.equal(response.status,200);
  });
});
for(const id of ['pin-account','pin-model'])add(id,async()=>{
  let exchange;await withGateway(({base})=>{const first=responseVector('claude','tools');exchange=scriptedExchange([Response.json(first),()=>deny(id==='pin-account'?401:429)]);return {registry:accounts(group(base)),env:{},fetchImpl:exchange.fetchImpl};},async({client,server})=>{
    const headers={'x-gateway-session':'owned-session'};let response=await client('/v1/messages',intake({model:'aios/group/G'}),{headers});assert.equal(response.status,200);await response.text();
    response=await client('/v1/messages',intake({model:'aios/group/G',messages:[{role:'assistant',content:[{type:'tool_use',id:'call-handwritten-17',name:'weather',input:{city:'Oslo'}}]},{role:'user',content:[{type:'tool_result',tool_use_id:'call-handwritten-17',content:'sun'}]}]}),{headers});assert.equal(response.status,id==='pin-account'?401:429);await response.text();exchange.complete();assert.equal(server.decisions[1].affinityPinned,true);assert.equal(server.decisions[1].modelId,'A');assert.equal(server.decisions[1].account,'one');assert.equal(server.decisions[1].attempts.length,1);
  });
});
add('opaque-concrete',async()=>{
  let exchange;await withGateway(({base})=>{const doc=accounts(group(base));doc.activeModel='model:A';doc.models.A.protocols=['openai-response'];doc.providers.pA.protocols=['openai-response'];exchange=scriptedExchange([()=>deny(401)]);return {registry:doc,env:{},fetchImpl:exchange.fetchImpl};},async({client,server})=>{const response=await client('/v1/responses',{model:'aios/model/A',input:'next',previous_response_id:'foreign-response'});assert.equal(response.status,401);await response.text();exchange.complete();assert.equal(server.decisions[0].attempts.length,1);});
});
add('final-row',()=>chain([()=>deny(401),()=>deny(429),()=>deny(402)],402,['A','A','B'],[401,429,402]));
add('dispose',async()=>{
  let exchange,cancelled=false;const retired=new Promise(()=>{});
  await withGateway(({base})=>{exchange=scriptedExchange([()=>new Response(new ReadableStream({cancel(){cancelled=true;return retired;}}),{status:401}),()=>{assert.equal(cancelled,true);return success();}]);return {registry:accounts(group(base)),env:{},fetchImpl:exchange.fetchImpl};},async({client,server})=>{const response=await client('/v1/messages',intake({model:'aios/group/G'}));assert.equal(response.status,200);await response.text();exchange.complete();assert.equal(server.decisions[0].account,'two');});
});
add('non2xx',async()=>{for(const status of [401,429,500]){let exchange;await withGateway(({base})=>{exchange=scriptedExchange([()=>deny(status)]);const doc=group(base);doc.activeModel='model:A';return {registry:doc,env:{},fetchImpl:exchange.fetchImpl};},async({client,server})=>{const response=await client('/v1/messages',intake({model:'aios/model/A'}));assert.equal(response.status,status);assert((await response.text()).includes('fixture rejection'));assert.equal(server.decisions[0].status,status);exchange.complete();});}});
