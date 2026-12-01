import assert from 'node:assert/strict';
import { callID,priorID,toolName,schema,png,imageURL } from './fixtures/requests.mjs';
export function parseSSE(text){
  const frames=[];let data=[],event='';
  for(const line of text.replaceAll('\r\n','\n').replaceAll('\r','\n').split('\n')){
    if(!line){if(data.length)frames.push({event,data:data.join('\n')});data=[];event='';continue;}
    if(line.startsWith(':'))continue;
    if(line==='data')data.push('');else if(line.startsWith('data:'))data.push(line.slice(5).replace(/^ /u,''));else if(line.startsWith('event:'))event=line.slice(6).replace(/^ /u,'');
  }
  if(data.length)frames.push({event,data:data.join('\n')});return frames;
}
export function assertOutgoing(call,target,stream,intake,feature,base){
  const url=new URL(call.url), body=JSON.parse(new TextDecoder().decode(call.body));
  const path={claude:'/v1/messages','openai-chat':'/v1/chat/completions','openai-response':'/v1/responses',gemini:`/v1beta/models/vendor-model:${stream?'streamGenerateContent':'generateContent'}`}[target];
  assert.equal(call.url,base+path+(target==='gemini'&&stream?'?alt=sse':''));assert.equal(url.origin,base);assert.equal(call.redirect,'manual');
  if(target==='gemini'){assert(!Object.hasOwn(body,'model'));assert(!Object.hasOwn(body,'stream'));}else{assert.equal(body.model,'vendor-model');assert.equal(body.stream,stream);}
  assert.equal(call.headers.get('authorization'),['openai-chat','openai-response'].includes(target)?'Bearer fixture-matrix-credential':null);assert.equal(call.headers.get('x-api-key'),target==='claude'?'fixture-matrix-credential':null);assert.equal(call.headers.get('x-goog-api-key'),target==='gemini'?'fixture-matrix-credential':null);if(target==='claude')assert.equal(call.headers.get('anthropic-version'),'2023-06-01');
  if(feature==='tools'){
    const declaration=target==='claude'?body.tools[0]:target==='openai-chat'?body.tools[0].function:target==='openai-response'?body.tools[0]:body.tools[0].functionDeclarations[0];
    assert.equal(declaration.name,toolName);assert.deepEqual(declaration.input_schema??declaration.parameters,schema);
    let invocation,result;
    if(target==='claude'){invocation=body.messages.flatMap(item=>Array.isArray(item.content)?item.content:[]).find(item=>item.type==='tool_use');result=body.messages.flatMap(item=>Array.isArray(item.content)?item.content:[]).find(item=>item.type==='tool_result');assert.equal(invocation.id,priorID);assert.equal(result.tool_use_id,priorID);assert.deepEqual(invocation.input,{city:'Oslo'});}
    else if(target==='openai-chat'){invocation=body.messages.flatMap(item=>item.tool_calls??[])[0];result=body.messages.find(item=>item.role==='tool');assert.equal(invocation.id,priorID);assert.equal(result.tool_call_id,priorID);assert.deepEqual(JSON.parse(invocation.function.arguments),{city:'Oslo'});}
    else if(target==='openai-response'){invocation=body.input.find(item=>item.type==='function_call');result=body.input.find(item=>item.type==='function_call_output');assert.equal(invocation.call_id,priorID);assert.equal(result.call_id,priorID);assert.deepEqual(JSON.parse(invocation.arguments),{city:'Oslo'});}
    else{const parts=body.contents.flatMap(item=>item.parts);invocation=parts.find(item=>item.functionCall)?.functionCall;result=parts.find(item=>item.functionResponse)?.functionResponse;assert.equal(invocation.id,priorID);assert.equal(result.id,priorID);assert.equal(invocation.name,toolName);assert.equal(result.name,toolName);assert.deepEqual(invocation.args,{city:'Oslo'});assert.deepEqual(result.response,{content:'sun'});}
    if(target!=='gemini'){const content=target==='claude'?result.content:target==='openai-chat'?result.content:result.output;const text=typeof content==='string'?content:content.map(item=>item.text).join('');assert.equal(text,intake==='gemini'?'{"content":"sun"}':'sun');}
  }
  if(feature==='image'){
    const encoded=JSON.stringify(body);assert(encoded.includes(png));assert(encoded.includes(imageURL));
    const blocks=target==='claude'?body.messages[0].content:target==='openai-chat'?body.messages[0].content:target==='openai-response'?body.input[0].content:body.contents[0].parts;
    assert.equal(blocks.filter(item=>item.type==='image'||item.type==='image_url'||item.type==='input_image'||item.inlineData||item.fileData).length,2);
  }
}
function usageOf(protocol,body){return protocol==='claude'?{input:body.usage.input_tokens,output:body.usage.output_tokens,cached:body.usage.cache_read_input_tokens??0,created:body.usage.cache_creation_input_tokens??0}:protocol==='openai-chat'?{input:body.usage.prompt_tokens,output:body.usage.completion_tokens,cached:body.usage.prompt_tokens_details?.cached_tokens??0}:protocol==='openai-response'?{input:body.usage.input_tokens,output:body.usage.output_tokens,cached:body.usage.input_tokens_details?.cached_tokens??0}:{input:body.usageMetadata.promptTokenCount,output:body.usageMetadata.candidatesTokenCount,cached:body.usageMetadata.cachedContentTokenCount??0};}
export function assertCompletion(protocol,body,feature,origin){
  const tools=feature==='tools', length=feature==='usage-stop';
  if(tools){
    const tool=protocol==='claude'?body.content.find(item=>item.type==='tool_use'):protocol==='openai-chat'?body.choices[0].message.tool_calls[0]:protocol==='openai-response'?body.output.find(item=>item.type==='function_call'):body.candidates[0].content.parts.find(item=>item.functionCall).functionCall;
    assert(tool);assert.equal(protocol==='openai-response'?tool.call_id:tool.id,callID);assert.equal(tool.name??tool.function.name,toolName);assert.deepEqual(tool.input??tool.args??JSON.parse(tool.arguments??tool.function.arguments),{city:'Oslo'});
  }
  const text=protocol==='claude'?body.content.map(item=>item.text??'').join(''):protocol==='openai-chat'?body.choices[0].message.content:protocol==='openai-response'?body.output.flatMap(item=>item.content??[]).map(item=>item.text??'').join(''):body.candidates[0].content.parts.map(item=>item.text??'').join('');assert.equal(text,'hello 🌍');
  const stop=protocol==='claude'?body.stop_reason:protocol==='openai-chat'?body.choices[0].finish_reason:protocol==='openai-response'?body.status:body.candidates[0].finishReason;
  assert.equal(stop,protocol==='claude'?(tools?'tool_use':length?'max_tokens':'end_turn'):protocol==='openai-chat'?(tools?'tool_calls':length?'length':'stop'):protocol==='openai-response'?(length?'incomplete':'completed'):(length?'MAX_TOKENS':'STOP'));
  const usage=usageOf(protocol,body);assert.equal(usage.output,3);assert.equal(usage.input,protocol==='claude'&&length?(origin==='claude'?4:5):7);assert.equal(usage.cached,length?2:0);if(protocol==='claude')assert.equal(usage.created,length&&origin==='claude'?1:0);
}
export function assertStream(protocol,text,feature,origin){
  const frames=parseSSE(text), objects=frames.filter(item=>item.data!=='[DONE]').map(item=>JSON.parse(item.data));assert(objects.length);assert(!objects.some(item=>item.error||item.type==='error'||item.type==='response.failed'));
  const tools=feature==='tools',length=feature==='usage-stop';
  if(protocol==='claude'){
    assert.equal(objects.at(-1).type,'message_stop');assert.equal(objects.filter(item=>item.type==='message_stop').length,1);
    if(tools){const tool=objects.find(item=>item.type==='content_block_start'&&item.content_block.type==='tool_use').content_block;assert.equal(tool.id,callID);assert.equal(tool.name,toolName);assert.deepEqual(JSON.parse(objects.filter(item=>item.type==='content_block_delta').map(item=>item.delta.partial_json??'').join('')),{city:'Oslo'});}
    assert.equal(objects.filter(item=>item.type==='content_block_delta').map(item=>item.delta.text??'').join(''),'hello 🌍');
    const start=objects.find(item=>item.type==='message_start').message, last=objects.find(item=>item.type==='message_delta');assert.equal(last.delta.stop_reason,tools?'tool_use':length?'max_tokens':'end_turn');const usage={...start.usage,...last.usage};assert.equal(usage.output_tokens,3);assert.equal(usage.input_tokens,length?(origin==='claude'?4:5):7);assert.equal(usage.cache_read_input_tokens??0,length?2:0);assert.equal(usage.cache_creation_input_tokens??0,length&&origin==='claude'?1:0);
  }else if(protocol==='openai-chat'){
    assert.equal(frames.at(-1).data,'[DONE]');assert.equal(frames.filter(item=>item.data==='[DONE]').length,1);
    if(tools){const parts=objects.flatMap(item=>item.choices??[]).flatMap(item=>item.delta?.tool_calls??[]);assert.equal(parts.map(item=>item.id??'').join(''),callID);assert.equal(parts.map(item=>item.function?.name??'').join(''),toolName);assert.deepEqual(JSON.parse(parts.map(item=>item.function?.arguments??'').join('')),{city:'Oslo'});}
    assert.equal(objects.flatMap(item=>item.choices??[]).map(item=>item.delta?.content??'').join(''),'hello 🌍');
    assert(objects.some(item=>item.choices?.[0]?.finish_reason===(tools?'tool_calls':length?'length':'stop')));const usage=objects.findLast(item=>item.usage).usage;assert.equal(usage.prompt_tokens,7);assert.equal(usage.completion_tokens,3);assert.equal(usage.prompt_tokens_details?.cached_tokens??0,length?2:0);
  }else if(protocol==='openai-response'){
    const final=objects.at(-1);assert.equal(final.type,length?'response.incomplete':'response.completed');assert.equal(objects.filter(item=>['response.completed','response.incomplete'].includes(item.type)).length,1);assertCompletion(protocol,final.response,feature,origin);
    assert.equal(objects.filter(item=>item.type==='response.output_text.delta').map(item=>item.delta).join(''),'hello 🌍');
  }else{
    const final=objects.at(-1);assert.equal(final.candidates[0].finishReason,length?'MAX_TOKENS':'STOP');
    if(tools){const calls=objects.flatMap(item=>item.candidates?.[0]?.content?.parts??[]).filter(item=>item.functionCall);assert.equal(calls.length,1);assert.equal(calls[0].functionCall.id,callID);assert.equal(calls[0].functionCall.name,toolName);assert.deepEqual(calls[0].functionCall.args,{city:'Oslo'});}
    assert.equal(objects.flatMap(item=>item.candidates?.[0]?.content?.parts??[]).map(item=>item.text??'').join(''),'hello 🌍');
    assert.equal(final.usageMetadata.promptTokenCount,7);assert.equal(final.usageMetadata.candidatesTokenCount,3);assert.equal(final.usageMetadata.cachedContentTokenCount??0,length?2:0);
  }
}
