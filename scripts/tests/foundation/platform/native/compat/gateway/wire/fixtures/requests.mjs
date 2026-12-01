import { request as textRequest } from '../frames.mjs';
export const callID='call-handwritten-17',priorID='prior-call-17',toolName='weather';
export const schema={type:'object',properties:{city:{type:'string'}},required:['city']};
export const png='iVBORw0KGgo=', imageURL='https://images.invalid/sample.jpg';
export function requestVector(protocol,stream,feature){
  const [route,body]=textRequest(protocol,stream);
  if(feature==='tools'){
    if(protocol==='claude')Object.assign(body,{tools:[{name:toolName,description:'weather fixture',input_schema:schema}],messages:[{role:'user',content:'weather'},{role:'assistant',content:[{type:'tool_use',id:priorID,name:toolName,input:{city:'Oslo'}}]},{role:'user',content:[{type:'tool_result',tool_use_id:priorID,content:'sun'}]}]});
    if(protocol==='openai-chat')Object.assign(body,{tools:[{type:'function',function:{name:toolName,description:'weather fixture',parameters:schema}}],messages:[{role:'user',content:'weather'},{role:'assistant',content:null,tool_calls:[{id:priorID,type:'function',function:{name:toolName,arguments:'{"city":"Oslo"}'}}]},{role:'tool',tool_call_id:priorID,content:'sun'}]});
    if(protocol==='openai-response')Object.assign(body,{tools:[{type:'function',name:toolName,description:'weather fixture',parameters:schema,strict:false}],input:[{role:'user',content:'weather'},{type:'function_call',call_id:priorID,name:toolName,arguments:'{"city":"Oslo"}'},{type:'function_call_output',call_id:priorID,output:'sun'}]});
    if(protocol==='gemini')Object.assign(body,{tools:[{functionDeclarations:[{name:toolName,description:'weather fixture',parameters:schema}]}],contents:[{role:'user',parts:[{text:'weather'}]},{role:'model',parts:[{functionCall:{id:priorID,name:toolName,args:{city:'Oslo'}}}]},{role:'user',parts:[{functionResponse:{id:priorID,name:toolName,response:{content:'sun'}}}]}]});
  }
  if(feature==='image'){
    if(protocol==='claude')body.messages[0].content=[{type:'image',source:{type:'base64',media_type:'image/png',data:png}},{type:'image',source:{type:'url',url:imageURL}},{type:'text',text:'hello'}];
    if(protocol==='openai-chat')body.messages[0].content=[{type:'image_url',image_url:{url:`data:image/png;base64,${png}`}},{type:'image_url',image_url:{url:imageURL}},{type:'text',text:'hello'}];
    if(protocol==='openai-response')body.input=[{role:'user',content:[{type:'input_image',image_url:`data:image/png;base64,${png}`},{type:'input_image',image_url:imageURL},{type:'input_text',text:'hello'}]}];
    if(protocol==='gemini')body.contents[0].parts=[{inlineData:{mimeType:'image/png',data:png}},{fileData:{mimeType:'image/jpeg',fileUri:imageURL}},{text:'hello'}];
  }
  return {route,body};
}
