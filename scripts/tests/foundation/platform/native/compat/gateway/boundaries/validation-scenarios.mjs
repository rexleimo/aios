import assert from 'node:assert/strict';
import { scenario } from '../public/runtime/registry.mjs';
import { withGateway } from '../public/runtime/factory.mjs';
import { scriptedExchange } from '../public/runtime/upstream.mjs';
import { intake,models,success } from '../routing/fixtures.mjs';
export const scenarios=[];
export async function rejected({body=intake(),headers={},route='/v1/messages',status=400,code,configure=doc=>doc,noRow=false,noHook=false}){
  let exchange,hooks=0,classifications=0;
  await withGateway(({base})=>{exchange=scriptedExchange([]);return {registry:configure(models(base)),env:{},pluginOnRequest:value=>{hooks++;return value;},classifyIntent:()=>{classifications++;return null;},fetchImpl:exchange.fetchImpl};},async({client,server})=>{
    const response=await client(route,body,{headers});assert.equal(response.status,status);const error=await response.json();assert.equal(error.error.code,code);assert.equal(classifications,0);if(noHook)assert.equal(hooks,0);assert.equal(server.decisions.length,noRow?0:1);if(!noRow){assert.equal(server.decisions[0].status,status);assert.equal(server.decisions[0].error,code);}exchange.complete();
  });
}
const add=(suffix,execute)=>scenarios.push(scenario('BOUND-'+suffix,execute,{port:'REAL_GO_INTAKE_WITH_ZERO_FORBIDDEN_UPSTREAM_CONTACTS'}));
add('trust-origin',async()=>{for(const origin of ['https://fixture.invalid','null'])await rejected({headers:{origin},status:403,code:'CROSS_ORIGIN_REJECTED',noRow:true,noHook:true});});
add('trust-fetch-site',()=>rejected({headers:{'sec-fetch-site':'same-origin'},status:403,code:'CROSS_ORIGIN_REJECTED',noRow:true,noHook:true}));
for(const suffix of ['trust-empty','no-token-gate'])add(suffix,async()=>{
  for(const headers of suffix==='trust-empty'?[{origin:'','sec-fetch-site':''},{'sec-fetch-mode':'cors'}]:[{}]){let exchange;await withGateway(({base})=>({registry:models(base,['A']),env:{},fetchImpl:(exchange=scriptedExchange([success])).fetchImpl}),async({client})=>{const response=await client('/v1/messages',intake(),{headers});assert.equal(response.status,200);await response.text();exchange.complete();});}
});
for(const [id,headers] of [['modern',{'x-aios-client':'codex'}],['legacy',{'x-gateway-client':'codex'}]])add('identity-conflict--'+id,()=>rejected({headers,route:'/clients/claude/v1/messages',code:'CLIENT_IDENTITY_CONFLICT',noHook:true}));
add('identity-unknown--modern',()=>rejected({headers:{'x-aios-client':'foreign'},code:'INVALID_CLIENT_IDENTITY',noHook:true}));
add('identity-unknown--legacy',()=>rejected({headers:{'x-gateway-client':'foreign'},status:503,code:'NO_ROUTE_CONFIGURED'}));
add('identity-malformed',async()=>{await rejected({route:'/clients/foreign/v1/messages',code:'INVALID_CLIENT_IDENTITY',noHook:true});let exchange;await withGateway(({base})=>({registry:models(base,['A']),env:{},fetchImpl:(exchange=scriptedExchange([])).fetchImpl}),async({client,server})=>{const response=await client('/clients/claude/clients/codex/v1/messages',intake());assert.equal(response.status,404);assert.equal((await response.json()).error.code,'NOT_FOUND');assert.equal(server.decisions.length,0);exchange.complete();});});
add('selector-agreement',async()=>{for(const name of ['x-gateway-target','x-aios-target'])await rejected({body:intake({model:'aios/model/A'}),headers:{[name]:'aios/model/B'},code:'TARGET_SELECTOR_CONFLICT',noHook:true});});
add('selector-once',async()=>{
  for(const id of ['Case/One','percent%2F','plus+space value']){let exchange;await withGateway(({base})=>({registry:models(base,[id]),env:{},fetchImpl:(exchange=scriptedExchange([success])).fetchImpl}),async({client,server})=>{const response=await client('/v1/messages',intake({model:'aios/model/'+encodeURIComponent(id)}));assert.equal(response.status,200);await response.text();assert.equal(server.decisions[0].modelId,id);assert.equal(server.decisions[0].targetRef,'model:'+encodeURIComponent(id));exchange.complete();});}
  await rejected({body:intake({model:'aios/model/A%252FB'}),code:'UNKNOWN_TARGET',noHook:true});
});
add('selector-case',async()=>{let exchange;await withGateway(({base})=>({registry:models(base,['Foo','foo']),env:{},fetchImpl:(exchange=scriptedExchange([success,success])).fetchImpl}),async({client,server})=>{for(const id of ['Foo','foo']){const response=await client('/v1/messages',intake({model:'aios/model/'+id}));assert.equal(response.status,200);await response.text();}assert.deepEqual(server.decisions.map(row=>row.modelId),['Foo','foo']);exchange.complete();});await rejected({body:intake({model:'aios/reserved/thing'}),code:'INVALID_TARGET',noHook:true});});
add('selector-unicode',async()=>{for(const id of ['%GG','%ED%A0%80',String.fromCharCode(0xd800),'%41'])await rejected({body:intake({model:'aios/model/'+id}),code:'INVALID_TARGET',noHook:true});});
add('gemini-segments',async()=>{for(const model of ['a//b','a/./b','a/../b'])await rejected({configure:doc=>{doc.models.A.protocols=['gemini'];doc.models.A.upstreamModel=model;doc.providers.pA.protocols=['gemini'];return doc;},status:503,code:'INVALID_UPSTREAM_MODEL'});});
for(const [suffix,values] of [['json-intake',['{broken','[]','null']],['json-stream',[intake({stream:null}),intake({stream:'yes'}),intake({stream:1})]],['json-conversation',[{model:'alias'},{model:'alias',messages:[]}]]])add(suffix,async()=>{for(const body of values)await rejected({body,code:suffix==='json-intake'?'INVALID_REQUEST_BODY':'INVALID_PROTOCOL_REQUEST',noHook:true});});
add('headers-control',async()=>{
  for(const headers of [{'x-fixture':'bad\r\nvalue'},{'x-fixture':'non-ascii-\u00e9'},{'X-Fixture':'one','x-fixture':'two'}])await rejected({configure:doc=>{doc.providers.pA.headers=headers;return doc;},status:503,code:'INVALID_PROVIDER_CONFIG'});
});
add('headers-forbidden',async()=>{for(const name of ['connection','cookie','origin','forwarded','x-forwarded-for','accept-encoding','content-encoding'])await rejected({configure:doc=>{doc.providers.pA.headers={[name]:'fixture'};return doc;},status:503,code:'INVALID_PROVIDER_CONFIG'});});
add('headers-protocol',async()=>{let exchange;await withGateway(({base})=>{const doc=models(base,['A']);Object.assign(doc.providers.pA,{authMode:'required',apiKey:'fixture-primary',headers:{'x-goog-api-key':'env:GEMINI','api-key':'env:AZURE'}});exchange=scriptedExchange([success]);return {registry:doc,env:{GEMINI:'wrong-protocol',AZURE:'wrong-protocol'},fetchImpl:exchange.fetchImpl};},async({client})=>{const response=await client('/v1/messages',intake());assert.equal(response.status,200);await response.text();assert.equal(exchange.calls[0].headers.get('x-goog-api-key'),null);assert.equal(exchange.calls[0].headers.get('api-key'),null);assert.equal(exchange.calls[0].headers.get('x-api-key'),'fixture-primary');exchange.complete();});});
