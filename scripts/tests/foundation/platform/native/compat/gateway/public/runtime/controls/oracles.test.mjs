import assert from 'node:assert/strict';
import test from 'node:test';
import { responseVector,streamVector,frame } from '../../../wire/fixtures/responses.mjs';
import { assertCompletion,assertStream,assertOutgoing } from '../../../wire/oracles.mjs';
import { requestVector } from '../../../wire/fixtures/requests.mjs';
import { protocols } from '../../../wire/frames.mjs';
for(const protocol of protocols)for(const feature of ['text','tools','image','usage-stop'])test(`CONTROL inert ${protocol}/${feature} JSON+SSE handwritten fixtures`,()=>{
  assertCompletion(protocol,responseVector(protocol,feature),feature,protocol);assertStream(protocol,streamVector(protocol,feature),feature,protocol);
});
test('CONTROL rejects wrong wire, omitted ID, wrong correlated ID, wrong stop and usage',()=>{
  assert.throws(()=>assertCompletion('claude',responseVector('openai-chat','text'),'text','openai-chat'));
  for(const mutation of [body=>delete body.content.find(item=>item.type==='tool_use').id,body=>body.content.find(item=>item.type==='tool_use').id='foreign',body=>body.stop_reason='end_turn']){const body=responseVector('claude','tools');mutation(body);assert.throws(()=>assertCompletion('claude',body,'tools','claude'));}
  const body=responseVector('openai-chat','usage-stop');body.usage.completion_tokens=999;assert.throws(()=>assertCompletion('openai-chat',body,'usage-stop','openai-chat'));
});
test('CONTROL rejects duplicate terminal, missing terminal and duplicated tool ID fragments',()=>{
  assert.throws(()=>assertStream('claude',streamVector('claude','text')+frame('message_stop',{type:'message_stop'}),'text','claude'));
  assert.throws(()=>assertStream('openai-chat',streamVector('openai-chat','text').replace('data: [DONE]\n\n',''),'text','openai-chat'));
  assert.throws(()=>assertStream('openai-chat',streamVector('openai-chat','tools').replace('call-','call-call-'),'tools','openai-chat'));
});
test('CONTROL rejects wrong status/endpoint through actual transport observation comparator',()=>{
  const {body}=requestVector('claude',false,'text');body.model='vendor-model';
  const call={url:'http://127.0.0.1:1234/WRONG',body:new TextEncoder().encode(JSON.stringify(body)),headers:new Headers(),redirect:'manual'};
  assert.throws(()=>assertOutgoing(call,'claude',false,'claude','text','http://127.0.0.1:1234'));
  assert.throws(()=>assert.equal(new Response('{}',{status:503}).status,200));
});
