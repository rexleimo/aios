import assert from 'node:assert/strict';
import { withGateway } from '../public/runtime/factory.mjs';
import { scriptedExchange } from '../public/runtime/upstream.mjs';
import { responseVector } from '../wire/fixtures/responses.mjs';
export const intake=(extra={})=>({model:'alias',max_tokens:64,messages:[{role:'user',content:'hello'}],...extra});
export function models(base,ids=['A','B','C']){
  return {activeModel:ids[0],models:Object.fromEntries(ids.map(id=>[id,{source:'custom',provider:'p'+id,upstreamModel:'Vendor-'+id,protocols:['claude']}])),providers:Object.fromEntries(ids.map(id=>['p'+id,{baseUrl:base,endpointStyle:'standard',protocols:['claude'],authMode:'none'}]))};
}
export function group(base,mode='ordered'){
  const doc=models(base,['A','B']);return {...doc,targetRefVersion:1,activeModel:'group:G',routingGroups:{G:{models:['A','B'],routing:mode}}};
}
export function success(){return Response.json(responseVector('claude','text'));}
export async function selected(configure,expected,{body=intake(),headers={},count=1,options={}}={}){
  let exchange,config;
  await withGateway(({base,sandbox})=>{config=configure(models(base),{base,sandbox});const {document,env,options:extra,check,upstreams,...raw}=config;exchange=scriptedExchange(Array.from({length:count},()=>success));return {registry:document??raw,env:env??{},...options,...extra,fetchImpl:exchange.fetchImpl};},async({client,server})=>{
    for(let index=0;index<count;index++){const response=await client('/v1/messages',body,{headers});assert.equal(response.status,200);await response.text();assert.equal(server.decisions[index].modelId,Array.isArray(expected)?expected[index]:expected);}
    exchange.complete();assert.deepEqual(exchange.calls.map(call=>JSON.parse(new TextDecoder().decode(call.body)).model),(Array.isArray(expected)?expected:Array(count).fill(expected)).map(id=>config.upstreams?.[id]??'Vendor-'+id));
    if(config.check)await config.check({server,calls:exchange.calls});
  });
}
