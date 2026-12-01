import assert from 'node:assert/strict';
import { scenario } from '../public/runtime/registry.mjs';
import { withGateway } from '../public/runtime/factory.mjs';
import { scriptedExchange } from '../public/runtime/upstream.mjs';
import { intake,models,group,selected,success } from './fixtures.mjs';
export const scenarios=[];
const add=(suffix,run)=>scenarios.push(scenario('ROUTE-'+suffix,run,{port:'ACTUAL_GO_FACTORY_VIA_SOURCE_COMPAT_LISTENER'}));
add('legacy-literal',()=>selected((doc,{base})=>{const item=models(base,['group:Case%2F']);return item;},'group:Case%2F'));
add('v1-target',()=>selected(doc=>({...doc,targetRefVersion:1,activeModel:'model:B'}),'B',{body:intake({model:'aios/model/B'})}));
add('role-env',()=>selected(doc=>({document:{...doc,clientRoleMatrix:{clients:{claude:{builder:'B'}},default:{builder:'A'}}},env:{AIOS_MODEL_BUILDER:'C'}}),'C',{options:{clientId:'claude',role:'builder'}}));
add('client-role',()=>selected(doc=>({...doc,clientRoleMatrix:{clients:{claude:{builder:'B'}},default:{builder:'A'}}}),'B',{options:{clientId:'claude',role:'builder'}}));
add('role-default',()=>selected(doc=>({...doc,roleDefaults:{builder:{preferredModel:'B',taskType:'build'}},routingRules:[{taskType:'build',primary:'C',fallback:['A']}]}),'B',{options:{role:'builder'}}));
add('client-default',()=>selected(doc=>({...doc,clientDefaults:{claude:'B'}}),'B',{options:{clientId:'claude'}}));
add('fallback-active',()=>selected(doc=>{doc.providers.pB.enabled=false;return {...doc,roleDefaults:{builder:{preferredModel:'B',taskType:'build'}},routingRules:[{taskType:'build',primary:'B',fallback:['C']}],check:({server})=>assert.equal(server.decisions[0].reason,'role default for role="builder"')};},'C',{options:{role:'builder'}}));
add('explicit-model',()=>selected(doc=>({...doc,intentRouting:{classifierModel:'C',intents:[{id:'work',modelId:'B'}]},options:{classifyIntent:()=>{throw new Error('must bypass classifier');}}}),'A',{body:intake({model:'aios/model/A'})}));
add('explicit-group',()=>selected((doc,{base})=>({...group(base),activeModel:'model:B'}),'A',{body:intake({model:'aios/group/G'})}));
add('single-shortcut',async()=>{await selected((doc,{base})=>models(base,['A']),'A');await selected((doc,{base})=>group(base),'A');});
for(const mode of ['ordered','rotate','usage'])add(mode,()=>selected((doc,{base})=>group(base,mode),mode==='ordered'?['A','A','A']:['A','B','A'],{body:intake({model:'aios/group/G'}),count:3}));
for(const kind of ['custom','discovered'])add('binding-'+kind,()=>selected(doc=>{doc.models.A.source=kind;doc.providers.pB.models=['A'];return doc;},'A'));
add('native-preference',()=>selected(doc=>{doc.models.A.protocols=['openai-chat','claude'];doc.providers.pA.protocols=['openai-chat','claude'];return doc;},'A'));
for(const [name,mutate] of [
  ['whole-table',doc=>{doc.providers.unrelated={baseUrl:'not-a-url',enabled:false,protocols:['claude']};}],
  ['disabled',doc=>{doc.providers.pA.enabled=false;}],
  ['baseurls',doc=>{doc.providers.pA.protocols=['claude','openai-chat'];doc.providers.pA.protocolBaseUrls={'openai-chat':'http://127.0.0.1:1'};}],
  ['key-account-env',doc=>{doc.providers.pA={...doc.providers.pA,authMode:'required',apiKey:'provider-inline',accounts:[{id:'bound',apiKeyEnv:'env:ABSENT'}]};}],
  ['synthesized-env',doc=>{doc.providers.pA={...doc.providers.pA,authMode:'required',apiKey:'provider-inline',apiKeyEnv:'env:ABSENT'};}]
])add(name,async()=>{
  let exchange;await withGateway(({base})=>{const doc=models(base);mutate(doc);exchange=scriptedExchange([]);return {registry:doc,env:{},fetchImpl:exchange.fetchImpl};},async({client,server})=>{const response=await client('/v1/messages',intake({model:'aios/model/A'}));assert.equal(response.status,503);const body=await response.json();const code=['key-account-env','synthesized-env'].includes(name)?'PROVIDER_CREDENTIALS_MISSING':['whole-table','baseurls'].includes(name)?'INVALID_PROVIDER_CONFIG':'NO_ROUTE_CONFIGURED';assert.equal(body.error.code,code);assert.equal(server.decisions.length,1);assert.equal(server.decisions[0].error,code);exchange.complete();});
});
for(const [name,provider,env,expected,account] of [
  ['accounts-ready',{authMode:'required',accounts:[{id:'missing',apiKeyEnv:'env:ABSENT'},{id:'inline',apiKey:'account-inline'},{id:'env',apiKeyEnv:'env:ACCOUNT'}]},{ACCOUNT:'account-env'},'account-inline','inline'],
  ['key-inline',{authMode:'required',apiKey:'provider-inline',apiKeyEnv:'env:PROVIDER',accounts:[{id:'one',apiKey:'account-inline',apiKeyEnv:'env:ACCOUNT'}]},{ACCOUNT:'account-env',PROVIDER:'provider-env'},'account-inline','one'],
  ['key-provider',{authMode:'required',apiKey:'provider-inline',apiKeyEnv:'env:PROVIDER',accounts:[{id:'one'}]},{PROVIDER:'provider-env'},'provider-inline','one'],
  ['auth-none',{authMode:'none',apiKey:'must-not-forward',apiKeyEnv:'env:PROVIDER'},{PROVIDER:'must-not-forward'},null,'default']
])add(name,async()=>{
  let exchange;await withGateway(({base})=>{const doc=models(base,['A']);Object.assign(doc.providers.pA,provider);exchange=scriptedExchange([success]);return {registry:doc,env,fetchImpl:exchange.fetchImpl};},async({client,server})=>{const response=await client('/v1/messages',intake(),{headers:{authorization:'Bearer incoming-is-not-authority'}});assert.equal(response.status,200);await response.text();assert.equal(exchange.calls[0].headers.get('x-api-key'),expected);assert.equal(exchange.calls[0].headers.get('authorization'),null);assert.equal(server.decisions[0].account,account);assert(!JSON.stringify(server.decisions).includes(expected??'must-not-forward'));exchange.complete();});
});
add('endpoint',async()=>{
  for(const endpointStyle of ['standard','relay']){let exchange,base;await withGateway(({base:owned})=>{base=owned;const doc=models(owned,['A']);Object.assign(doc.providers.pA,{endpointStyle,baseUrl:owned+'/prefix'});exchange=scriptedExchange([success]);return {registry:doc,env:{},fetchImpl:exchange.fetchImpl};},async({client})=>{const response=await client('/v1/messages',intake());assert.equal(response.status,200);await response.text();assert.equal(exchange.calls[0].url,base+(endpointStyle==='standard'?'/prefix/v1/messages':'/prefix/claude/v1/messages'));exchange.complete();});}
});
add('header-env',async()=>{for(const present of [true,false]){let exchange;await withGateway(({base})=>{const doc=models(base,['A']);Object.assign(doc.providers.pA,{authMode:'required',apiKey:'fixture-header-key',headers:{'x-fixture':'env:HEADER'}});exchange=scriptedExchange(present?[success]:[]);return {registry:doc,env:present?{HEADER:'header-value'}:{},fetchImpl:exchange.fetchImpl};},async({client,server})=>{const response=await client('/v1/messages',intake());assert.equal(response.status,present?200:503);if(present){await response.text();assert.equal(exchange.calls[0].headers.get('x-fixture'),'header-value');}else{assert.equal((await response.json()).error.code,'PROVIDER_CREDENTIALS_MISSING');assert.equal(server.decisions[0].error,'PROVIDER_CREDENTIALS_MISSING');}exchange.complete();});}});
add('binding-unique',async()=>{
  await selected(doc=>{delete doc.models.A.provider;doc.models.A.source='curated';doc.providers.pA.models=['A'];return doc;},'A',{body:intake({model:'aios/model/A'})});
  for(const ambiguous of [false,true]){let exchange;await withGateway(({base})=>{const doc=models(base);delete doc.models.A.provider;doc.models.A.source='curated';if(ambiguous){doc.providers.pA.models=['A'];doc.providers.pB.models=['A'];}exchange=scriptedExchange([]);return {registry:doc,env:{},fetchImpl:exchange.fetchImpl};},async({client})=>{const response=await client('/v1/messages',intake({model:'aios/model/A'}));assert.equal(response.status,503);assert.equal((await response.json()).error.code,'NO_ROUTE_CONFIGURED');exchange.complete();});}
});
