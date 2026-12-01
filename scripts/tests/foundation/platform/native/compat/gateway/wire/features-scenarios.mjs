import assert from 'node:assert/strict';
import { protocols } from './frames.mjs';
import { requestVector } from './fixtures/requests.mjs';
import { vendorResponse } from './fixtures/responses.mjs';
import { assertOutgoing,assertCompletion,assertStream } from './oracles.mjs';
import { scenario } from '../public/runtime/registry.mjs';
import { withGateway } from '../public/runtime/factory.mjs';
import { registry,scriptedExchange } from '../public/runtime/upstream.mjs';
export const scenarios=[];
for(const intake of protocols)for(const target of protocols)for(const mode of ['JSON','SSE'])for(const feature of ['text','tools','image','usage-stop']){
  const id=`WIRE-${intake}-${target}-${mode}-${feature}`;
  scenarios.push(scenario(id,async()=>{
    let exchange,sourceBase,release,released=false;const eof=new Promise(resolve=>{release=()=>{released=true;resolve();};});
    try {await withGateway(({base})=>{sourceBase=base;exchange=scriptedExchange([()=>vendorResponse(target,mode,feature,{eof:mode==='SSE'?eof:null})]);const document=registry(base,target);Object.assign(document.providers.local,{authMode:'required',apiKey:'fixture-matrix-credential'});return {registry:document,env:{},fetchImpl:exchange.fetchImpl};},async({client,server})=>{try{
      const vector=requestVector(intake,mode==='SSE',feature), response=await client(vector.route,vector.body);
      assert.equal(response.status,200);assert.equal(response.headers.get('x-should-not-escape'),null);
      if(mode==='JSON')assertCompletion(intake,await response.json(),feature,target);else{assert.match(response.headers.get('content-type'),/^text\/event-stream\b/u);const reader=response.body.getReader(),decoder=new TextDecoder('utf-8',{fatal:true});let text='';try{while(!text.includes('hello')){const part=await reader.read();assert.equal(part.done,false);text+=decoder.decode(part.value,{stream:true});}assert.equal(released,false,'Text must arrive before EOF');release();for(;;){const part=await reader.read();if(part.done)break;text+=decoder.decode(part.value,{stream:true});}text+=decoder.decode();}finally{if(!released)release();reader.releaseLock();}assertStream(intake,text,feature,target);assert.equal(response.headers.get('cache-control'),'no-cache');assert.equal(response.headers.get('x-accel-buffering'),'no');}
      exchange.complete();assert.equal(exchange.calls.length,1);assertOutgoing(exchange.calls[0],target,mode==='SSE',intake,feature,sourceBase);
      assert.equal(server.decisions.length,1);assert.equal(server.decisions[0].status,200);assert.equal(server.decisions[0].modelId,'only');assert.equal(server.decisions[0].providerId,'local');assert.equal(server.decisions[0].targetProtocol,target);
       assert(!JSON.stringify(server.decisions).includes('fixture-matrix-credential'));
    }finally{if(!released)release();}});}finally{if(!released)release();}
  },{port:'ACTUAL_GO_OWNED_LISTENER_AND_LEGACY_FACTORY_TRANSPORT',coverage:'JSON_AND_SSE_TEXT_TOOLS_IMAGES_USAGE_WITH_PRE_EOF_OBSERVATION'}));
}
