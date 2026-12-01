import assert from 'node:assert/strict';
import http from 'node:http';
export async function byteUpstream() {
  const calls=[], sockets=new Set();let queue=[];
  const server=http.createServer(async(request,response)=>{
    const chunks=[];for await(const chunk of request)chunks.push(chunk);
    calls.push({method:request.method,path:request.url,headers:{...request.headers},body:Buffer.concat(chunks)});
    const step=queue.shift();
    if(!step){response.writeHead(599,{'content-type':'application/json'});response.end('{"error":"unscripted fixture request"}');return;}
    response.writeHead(step.status??200,step.headers??{'content-type':'application/json'});
    for(const chunk of step.chunks??[step.body??'']){if(step.barrier)await step.barrier;if(!response.destroyed)response.write(chunk);}
    if(step.eof)await step.eof;
    if(step.failure)response.destroy(step.failure);else response.end();
  });
  server.on('connection',socket=>{sockets.add(socket);socket.once('close',()=>sockets.delete(socket));});
  await new Promise((resolve,reject)=>{server.once('error',reject);server.listen(0,'127.0.0.1',resolve);});
  const base=`http://127.0.0.1:${server.address().port}`;
  return {base,calls,script(steps){assert.equal(queue.length,0);queue=[...steps];},pending:()=>queue.length,
    async close(){const joins=[...sockets].map(socket=>new Promise(resolve=>{socket.once('close',resolve);socket.destroy();}));await Promise.all(joins);await new Promise((resolve,reject)=>server.close(error=>error?reject(error):resolve()));assert.equal(sockets.size,0);assert.equal(server.address(),null);}
  };
}
export function registry(base, protocol='claude') {
  return {activeModel:'only',models:{only:{source:'custom',provider:'local',upstreamModel:'vendor-model',protocols:[protocol]}},providers:{local:{baseUrl:base,endpointStyle:'standard',protocols:[protocol],authMode:'none'}}};
}
export const bodyBytes = value => typeof value==='string'?new TextEncoder().encode(value):value;
export function scriptedExchange(steps) {
  const calls=[];let index=0;
  const fetchImpl=async(url,init)=>{
    const bytes=typeof init.body==='string'?new TextEncoder().encode(init.body):init.body instanceof Uint8Array?init.body:new Uint8Array(init.body);
    calls.push({url:String(url),headers:new Headers(init.headers),body:bytes,signal:init.signal,redirect:init.redirect});
    const step=steps[index++];assert(step,'Unscripted transport call');
    if(typeof step==='function')return step(url,init);
    if(step instanceof Error)throw step;
    return step;
  };
  return {fetchImpl,calls,complete(){assert.equal(index,steps.length,'Missing expected upstream attempts');}};
}
