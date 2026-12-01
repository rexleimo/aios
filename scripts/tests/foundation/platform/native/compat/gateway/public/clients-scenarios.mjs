import assert from 'node:assert/strict';
import { scenario } from './runtime/registry.mjs';
import { withGateway } from './runtime/factory.mjs';
import { scriptedExchange } from './runtime/upstream.mjs';
import { intake,models,success } from '../routing/fixtures.mjs';
export const scenarios=[];
for(const clientId of ['claude','codex','pi','opencode','zcode','qoder','gemini','hermes','grok','workbuddy'])scenarios.push(scenario('CLIENT-'+clientId,async()=>{
  let exchange;await withGateway(({base})=>({registry:models(base,['A']),env:{},fetchImpl:(exchange=scriptedExchange([success])).fetchImpl}),async({client,server})=>{const response=await client(`/clients/${clientId}/v1/messages`,intake(),{headers:{'x-aios-client':clientId,'x-gateway-client':clientId}});assert.equal(response.status,200);await response.text();assert.equal(server.decisions[0].clientId,clientId);assert.equal(server.decisions[0].clientProtocol,'claude');const catalog=await client(`/clients/${clientId}/v1/models`,undefined,{method:'GET'});assert.equal(catalog.status,200);assert((await catalog.json()).data.some(item=>item.id==='aios-auto'));exchange.complete();});
}));
for(const route of ['/v1/models','/models','/claude/v1/models','/claude/models'])for(const operation of ['list','item'])scenarios.push(scenario(`CATALOG-${route.slice(1).replaceAll('/','-')}-${operation}`,async()=>{
  let exchange;await withGateway(({base})=>{const doc=models(base,['Ready','MissingKey','Disabled']);doc.models.Ready.name='Ready display';doc.providers.pMissingKey={...doc.providers.pMissingKey,authMode:'required',apiKeyEnv:'env:ABSENT'};doc.providers.pDisabled.enabled=false;doc.targetRefVersion=1;doc.activeModel='model:Ready';doc.routingGroups={G:{name:'Group display',models:['Ready'],routing:'ordered'}};exchange=scriptedExchange([]);return {registry:doc,env:{},fetchImpl:exchange.fetchImpl};},async({client,server})=>{
    const response=await client(route+(operation==='item'?'/aios/model/Ready':''),undefined,{method:'GET'});assert.equal(response.status,200);const result=await response.json();
    const entry={id:'aios/model/Ready',object:'model',created:1767225600,owned_by:'aios',type:'model',display_name:'Ready display',created_at:'2026-01-01T00:00:00Z'};
    if(operation==='item'){assert.deepEqual(result,entry);const missing=await client(route+'/aios/model/Unknown',undefined,{method:'GET'});assert.equal(missing.status,404);assert.deepEqual(await missing.json(),{error:{code:'UNKNOWN_TARGET'}});}
    else{assert.deepEqual(result.data.map(item=>item.id),['aios-auto','aios/model/Ready','aios/group/G']);assert.deepEqual(result.data[1],entry);if(route.startsWith('/claude/')){assert.equal(result.has_more,false);assert.equal(result.first_id,'aios-auto');assert.equal(result.last_id,'aios/group/G');}else assert.equal(result.object,'list');}
    assert.equal(server.decisions.length,0);exchange.complete();
  });
}));
