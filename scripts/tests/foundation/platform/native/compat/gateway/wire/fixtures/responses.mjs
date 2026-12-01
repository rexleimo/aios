import { callID,toolName } from './requests.mjs';
export function responseVector(protocol,feature){
  const tools=feature==='tools', length=feature==='usage-stop', cached=length?2:0;
  if(protocol==='claude')return {id:'msg-fixed',type:'message',role:'assistant',model:'vendor-model',content:[{type:'text',text:'hello 🌍'},...(tools?[{type:'tool_use',id:callID,name:toolName,input:{city:'Oslo'}}]:[])],stop_reason:tools?'tool_use':length?'max_tokens':'end_turn',stop_sequence:null,usage:{input_tokens:length?4:7,output_tokens:3,...(cached?{cache_read_input_tokens:2,cache_creation_input_tokens:1}:{})}};
  if(protocol==='openai-chat')return {id:'chat-fixed',object:'chat.completion',created:1700000000,model:'vendor-model',choices:[{index:0,message:{role:'assistant',content:'hello 🌍',...(tools?{tool_calls:[{id:callID,type:'function',function:{name:toolName,arguments:'{"city":"Oslo"}'}}]}:{})},finish_reason:tools?'tool_calls':length?'length':'stop'}],usage:{prompt_tokens:7,completion_tokens:3,total_tokens:10,...(cached?{prompt_tokens_details:{cached_tokens:2}}:{})}};
  if(protocol==='openai-response')return {id:'resp-fixed',object:'response',created_at:1700000000,status:length?'incomplete':'completed',error:null,incomplete_details:length?{reason:'max_output_tokens'}:null,model:'vendor-model',output:[{id:'text-fixed',type:'message',role:'assistant',status:'completed',content:[{type:'output_text',text:'hello 🌍',annotations:[]}]},...(tools?[{id:'item-fixed',type:'function_call',call_id:callID,name:toolName,arguments:'{"city":"Oslo"}',status:'completed'}]:[])],usage:{input_tokens:7,output_tokens:3,total_tokens:10,input_tokens_details:{cached_tokens:cached},output_tokens_details:{reasoning_tokens:0}}};
  return {candidates:[{index:0,content:{role:'model',parts:[{text:'hello 🌍'},...(tools?[{functionCall:{id:callID,name:toolName,args:{city:'Oslo'}}}]:[])]},finishReason:length?'MAX_TOKENS':'STOP'}],usageMetadata:{promptTokenCount:7,candidatesTokenCount:3,totalTokenCount:10,...(cached?{cachedContentTokenCount:2}:{})}};
}
export const frame=(event,value)=>`${event?`event: ${event}\n`:''}data: ${typeof value==='string'?value:JSON.stringify(value)}\n\n`;
export function streamVector(protocol,feature){
  const final=responseVector(protocol,feature), tools=feature==='tools';let rows=[];
  if(protocol==='claude'){
    rows=[frame('message_start',{type:'message_start',message:{...final,content:[],stop_reason:null,usage:{...final.usage,output_tokens:0}}}),frame('content_block_start',{type:'content_block_start',index:0,content_block:{type:'text',text:''}}),frame('content_block_delta',{type:'content_block_delta',index:0,delta:{type:'text_delta',text:'hello '}}),frame('content_block_delta',{type:'content_block_delta',index:0,delta:{type:'text_delta',text:'🌍'}}),frame('content_block_stop',{type:'content_block_stop',index:0})];
    if(tools)rows.push(frame('content_block_start',{type:'content_block_start',index:1,content_block:{type:'tool_use',id:callID,name:toolName,input:{}}}),frame('content_block_delta',{type:'content_block_delta',index:1,delta:{type:'input_json_delta',partial_json:'{"city":'}}),frame('content_block_delta',{type:'content_block_delta',index:1,delta:{type:'input_json_delta',partial_json:'"Oslo"}'}}),frame('content_block_stop',{type:'content_block_stop',index:1}));
    rows.push(frame('message_delta',{type:'message_delta',delta:{stop_reason:final.stop_reason,stop_sequence:null},usage:{output_tokens:3}}),frame('message_stop',{type:'message_stop'}));
  }else if(protocol==='openai-chat'){
    const choice=delta=>frame('',{id:'chat-fixed',object:'chat.completion.chunk',model:'vendor-model',choices:[{index:0,delta,finish_reason:null}]});
    rows=[choice({role:'assistant',content:'hello '}),choice({content:'🌍'})];if(tools)rows.push(choice({tool_calls:[{index:0,id:'call-',type:'function',function:{name:'wea',arguments:'{"city":'}}]}),choice({tool_calls:[{index:0,id:'handwritten-17',function:{name:'ther',arguments:'"Oslo"}'}}]}));rows.push(frame('',{id:'chat-fixed',object:'chat.completion.chunk',model:'vendor-model',choices:[{index:0,delta:{},finish_reason:final.choices[0].finish_reason}],usage:final.usage}),frame('','[DONE]'));
  }else if(protocol==='openai-response'){
    rows=[frame('response.created',{type:'response.created',response:{...final,status:'in_progress',output:[]}})];
    for(const [index,item] of final.output.entries()){
      const isTool=item.type==='function_call';rows.push(frame('response.output_item.added',{type:'response.output_item.added',output_index:index,item:{...item,status:'in_progress',...(isTool?{arguments:''}:{content:[]})}}));
      if(isTool)rows.push(frame('response.function_call_arguments.delta',{type:'response.function_call_arguments.delta',output_index:index,item_id:item.id,delta:'{"city":'}),frame('response.function_call_arguments.delta',{type:'response.function_call_arguments.delta',output_index:index,item_id:item.id,delta:'"Oslo"}'}),frame('response.function_call_arguments.done',{type:'response.function_call_arguments.done',output_index:index,item_id:item.id,arguments:'{"city":"Oslo"}'}));
      else rows.push(frame('response.content_part.added',{type:'response.content_part.added',output_index:index,content_index:0,part:{type:'output_text',text:'',annotations:[]}}),frame('response.output_text.delta',{type:'response.output_text.delta',output_index:index,content_index:0,delta:'hello '}),frame('response.output_text.delta',{type:'response.output_text.delta',output_index:index,content_index:0,delta:'🌍'}),frame('response.output_text.done',{type:'response.output_text.done',output_index:index,content_index:0,text:'hello 🌍'}),frame('response.content_part.done',{type:'response.content_part.done',output_index:index,content_index:0,part:item.content[0]}));
      rows.push(frame('response.output_item.done',{type:'response.output_item.done',output_index:index,item}));
    }
    rows.push(frame(feature==='usage-stop'?'response.incomplete':'response.completed',{type:feature==='usage-stop'?'response.incomplete':'response.completed',response:final}));
  }else rows=[frame('',final)];
  return rows.join('');
}
export function vendorResponse(protocol,mode,feature,{eof=null}={}){
  if(mode==='JSON')return Response.json(responseVector(protocol,feature));
  const bytes=new TextEncoder().encode(streamVector(protocol,feature));let position=0;
  return new Response(new ReadableStream({async pull(controller){if(position<bytes.length)controller.enqueue(bytes.subarray(position,++position));else{if(eof)await eof;controller.close();}}}),{headers:{'content-type':'text/event-stream','x-should-not-escape':'fixture'}});
}
