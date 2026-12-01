import assert from 'node:assert/strict';
import { scenario } from '../public/runtime/registry.mjs';
import { withGateway } from '../public/runtime/factory.mjs';
import { scriptedExchange } from '../public/runtime/upstream.mjs';
import { intake,models,success } from '../routing/fixtures.mjs';
import { requestVector,toolName,schema } from '../wire/fixtures/requests.mjs';
export const scenarios=[];
async function unsupported(protocol,mutate,{code='UNSUPPORTED_PROTOCOL_FEATURE',target='claude'}={}){
  let exchange;await withGateway(({base})=>{const doc=models(base,['A']);doc.models.A.protocols=[target];doc.providers.pA.protocols=[target];exchange=scriptedExchange([]);return {registry:doc,env:{},fetchImpl:exchange.fetchImpl};},async({client,server})=>{const vector=requestVector(protocol,false,'text');mutate(vector.body);const response=await client(vector.route,vector.body);assert.equal(response.status,400);assert.equal((await response.json()).error.code,code);assert.equal(server.decisions.length,1);exchange.complete();});
}
const add=(id,execute)=>scenarios.push(scenario('FEATURE-'+id,execute,{port:'REAL_GO_CROSS_WIRE_QUALIFIER_NO_UPSTREAM'}));
for(const [field,value] of [['store',true],['previous_response_id','opaque'],['conversation','conv'],['reasoning',{effort:'high'}],['background',true],['include',['reasoning.encrypted_content']],['truncation','auto'],['service_tier','priority']])add('response-state--'+field,()=>unsupported('openai-response',body=>body[field]=value));
add('thinking--thinking',()=>unsupported('claude',body=>body.thinking={type:'enabled',budget_tokens:1000},{target:'openai-chat'}));
add('thinking--signature',()=>unsupported('claude',body=>body.messages=[{role:'assistant',content:[{type:'thinking',thinking:'fixture',signature:'signed'}]}],{target:'openai-chat'}));
for(const [field,value] of [['logprobs',true],['logit-bias',{fixture:1}],['presence-penalty',1],['frequency-penalty',1]])add('logprobs--'+field,()=>unsupported('openai-chat',body=>body[field.replaceAll('-','_')]=value));
for(const type of ['web-search','file-search','stateful'])add('built-in-tools--'+type,()=>unsupported('openai-response',body=>body.tools=[{type:type.replaceAll('-','_')}]));
for(const role of ['system','developer'])add('mid-system--'+role,()=>unsupported('openai-chat',body=>body.messages=[{role:'user',content:'first'},{role,content:'late instruction'},{role:'user',content:'next'}]));
add('strict-schema',()=>unsupported('openai-response',body=>body.tools=[{type:'function',name:toolName,parameters:schema,strict:true}]));
add('structured-output',()=>unsupported('openai-chat',body=>body.response_format={type:'json_schema',json_schema:{name:'fixture',schema:{type:'object'}}}));
add('multi-choice',()=>unsupported('openai-chat',body=>body.n=2));
add('sampling',()=>unsupported('openai-chat',body=>body.temperature=1.5));
add('unknown-metadata',()=>unsupported('openai-chat',body=>body.unknown_fixture={nonempty:true}));
add('tool-errors',()=>unsupported('claude',body=>body.messages=[{role:'assistant',content:[{type:'tool_use',id:'prior',name:toolName,input:{city:'Oslo'}}]},{role:'user',content:[{type:'tool_result',tool_use_id:'prior',content:'failure',is_error:true}]}],{target:'openai-chat'}));
add('instruction-image',()=>unsupported('openai-chat',body=>body.messages=[{role:'system',content:[{type:'image_url',image_url:{url:'https://images.invalid/a.png'}}]},{role:'user',content:'hello'}]));
for(const type of ['bad-base64','unsupported-media-type','ftp','file','userinfo'])add('image-invalid--'+type,()=>unsupported('claude',body=>{const source=type==='bad-base64'?{type:'base64',media_type:'image/png',data:'!!!'}:type==='unsupported-media-type'?{type:'base64',media_type:'image/svg+xml',data:'YQ=='}:{type:'url',url:type==='ftp'?'ftp://images.invalid/a.png':type==='file'?'file:///synthetic.png':'https://user:pass@images.invalid/a.png'};body.messages[0].content=[{type:'image',source}];},{target:'openai-chat',code:type==='bad-base64'?'INVALID_PROTOCOL_REQUEST':'UNSUPPORTED_PROTOCOL_FEATURE'}));
add('gif-gemini',()=>unsupported('claude',body=>body.messages[0].content=[{type:'image',source:{type:'base64',media_type:'image/gif',data:'R0lGODlh'}}],{target:'gemini'}));
add('image-bytes',async()=>{let exchange;await withGateway(({base})=>{const doc=models(base,['A']);doc.models.A.protocols=['openai-chat'];doc.providers.pA.protocols=['openai-chat'];exchange=scriptedExchange([()=>Response.json({choices:[{index:0,message:{role:'assistant',content:'hello 🌍'},finish_reason:'stop'}],usage:{prompt_tokens:7,completion_tokens:3}})]);return {registry:doc,env:{},fetchImpl:exchange.fetchImpl};},async({client})=>{const response=await client('/v1/messages',intake({messages:[{role:'user',content:[{type:'image',source:{type:'base64',media_type:'image/png',data:'bm90LWEtcG5n'}}]}]}));assert.equal(response.status,200);await response.text();exchange.complete();});});
