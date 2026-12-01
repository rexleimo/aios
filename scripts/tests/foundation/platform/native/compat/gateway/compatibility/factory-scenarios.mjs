import assert from 'node:assert/strict';
import { scenario } from '../public/runtime/registry.mjs';
import { withApp,withGateway } from '../public/runtime/factory.mjs';
import { scriptedExchange } from '../public/runtime/upstream.mjs';
import { models,intake,success } from '../routing/fixtures.mjs';
export const scenarios=[];
const add=(id,execute)=>scenarios.push(scenario('JS-'+id,execute));
add('request',async()=>{let exchange;await withApp(({base})=>({registry:models(base,['A']),env:{},fetchImpl:(exchange=scriptedExchange([success,success])).fetchImpl}),async({built})=>{
  for(const invoke of [()=>built.app.request('http://localhost/v1/messages',{method:'POST',headers:{'content-type':'application/json'},body:JSON.stringify(intake())}),()=>built.app.fetch(new Request('http://localhost/v1/messages',{method:'POST',headers:{'content-type':'application/json'},body:JSON.stringify(intake())}))]){const pending=invoke();assert.equal(typeof pending.then,'function');const response=await pending;assert(response instanceof Response);assert.equal(response.status,200);assert.match(response.headers.get('content-type'),/^application\/json/u);assert.equal(typeof response.body.getReader,'function');await response.text();}assert.equal(built.decisions.length,2);exchange.complete();
});});
for(const suffix of ['exports','server','runtime-no-business'])add(suffix,async()=>{let exchange;await withGateway(({base})=>({registry:models(base,['A']),env:{},fetchImpl:(exchange=scriptedExchange([success])).fetchImpl}),async({client,server,api,address})=>{
  assert.equal(typeof api.createRoutingGatewayApp,'function');assert.equal(typeof(await api.load('gateway/app.mjs')).createGatewayApp,'function');assert.equal(typeof(await api.load('gateway/serve.mjs')).createGatewayServer,'function');
  for(const name of ['listen','address','close'])assert.equal(typeof server[name],'function');assert.equal(server.mode,'routing');assert.equal(server.decisionLog,null);assert.equal(server.address().port,address.port);assert(Array.isArray(server.decisions));
  const response=await client('/v1/messages',intake());assert.equal(response.status,200);await response.text();assert.equal(server.decisions.length,1);assert(api.loads.every(name=>['gateway/compatibility/proxy.mjs','gateway/app.mjs','gateway/serve.mjs'].includes(name)));api.requireNative();exchange.complete();
});});
add('classifier-cancel',async()=>{
  let enter,finish,signal;const entered=new Promise(resolve=>{enter=resolve;}),late=new Promise(resolve=>{finish=resolve;});let exchange,classifications=0;
  await withApp(({base})=>{const doc=models(base);doc.intentRouting={classifierModel:'C',intents:[{id:'work',modelId:'B'}]};return {registry:doc,env:{},classifyIntent:(_text,context)=>{classifications++;signal=context.signal;enter();return late;},fetchImpl:(exchange=scriptedExchange([])).fetchImpl};},async({request,built})=>{
    const controller=new AbortController();const pending=request('/v1/messages',intake(),{signal:controller.signal});await entered;controller.abort();const response=await pending;assert.equal(response.status,499);await response.text();assert.equal(signal.aborted,true);finish({intentId:'work',modelId:'B'});await late;assert.equal(classifications,1);assert.equal(built.decisions.length,1);assert.equal(built.decisions[0].status,499);exchange.complete();
  });
});
