// Real public process/file/socket fixtures. Caller must pass parent admission first.
import fs from 'node:fs';
import path from 'node:path';
import http from 'node:http';
import { spawn } from 'node:child_process';
import { EventEmitter,once } from 'node:events';
import { setTimeout as delay } from 'node:timers/promises';
import assert from 'node:assert/strict';
import { safeChildEnv,root,sha } from '../oracle/debug-native-test-records.mjs';
import { plain,at } from '../oracle/debug-native-test-assertions.mjs';

export function wholeSourceManifest() {
  const entries=[];
  function walk(directory) {
    for(const item of fs.readdirSync(path.join(root,directory),{withFileTypes:true}).sort((a,b)=>a.name.localeCompare(b.name))) {
      const file=path.posix.join(directory,item.name);
      if(item.isDirectory())walk(file);
      else if(/\.(?:go|mod|sum|json|html|mjs|s|c|h|syso)$/u.test(file))entries.push({path:file,sha256:sha(fs.readFileSync(path.join(root,file)))});
    }
  }
  walk('packages/aios-native');return {entries,sha256:sha(JSON.stringify(entries))};
}
export function fixturePaths(directory) {return {directory,data:path.join(directory,'.debug-hub'),workspace:path.join(directory,'workspace')};}
export function inputFor(value,paths) {
  if(typeof value==='string')return value.replaceAll('@DATA@',paths.data).replaceAll('@WORKSPACE@',paths.workspace);
  if(Array.isArray(value))return value.map(item=>inputFor(item,paths));
  if(value&&typeof value==='object')return Object.fromEntries(Object.entries(value).map(([key,item])=>[key,inputFor(item,paths)]));return value;
}
export function seedReal(entries,paths) {
  fs.mkdirSync(paths.workspace,{recursive:true});
  for(const item of entries||[]) {
    const file=item.file.startsWith('@WORKSPACE@')?inputFor(item.file,paths):path.join(paths.data,item.file);
    const relative=path.relative(paths.directory,file);if(relative.startsWith('..')||path.isAbsolute(relative))throw Error('fixture seed outside owned root');
    const text=item.text??(item.rows?item.rows.map(row=>JSON.stringify(inputFor(row,paths))).join('\n')+'\n':JSON.stringify(inputFor(item.value,paths),null,2));
    fs.mkdirSync(path.dirname(file),{recursive:true});fs.writeFileSync(file,text);
  }
}
function bounded(promise,label,milliseconds=12000) {
  let timer;return Promise.race([promise,new Promise((_,reject)=>{timer=setTimeout(()=>reject(Error(`fixture timeout: ${label}`)),milliseconds);})]).finally(()=>clearTimeout(timer));
}
export async function startPublic(command,directory,options={}) {
  fs.mkdirSync(directory,{recursive:true});const port=options.port??0;
  const executable=command.executable,args=[...command.args,'--port',String(port)];
  const child=spawn(executable,args,{cwd:directory,env:safeChildEnv(directory),stdio:['pipe','pipe','pipe'],windowsHide:true,shell:false});
  const events=new EventEmitter(),frames=[],raw=[],errors=[];let stderr='',buffer='',id=0,closed=false,exitRecord;
  const exit=new Promise((resolve,reject)=>{child.once('error',reject);child.once('close',(code,signal)=>{closed=true;exitRecord={code,signal};events.emit('changed');resolve(exitRecord);});});
  child.stdout.on('data',chunk=>{raw.push(chunk);buffer+=chunk.toString('utf8');let index;while((index=buffer.indexOf('\n'))!==-1){const line=buffer.slice(0,index).replace(/\r$/u,'');buffer=buffer.slice(index+1);try{frames.push(JSON.parse(line));}catch{errors.push(line);}}events.emit('changed');});
  child.stderr.on('data',chunk=>{stderr+=chunk.toString('utf8');events.emit('changed');});
  async function until(predicate,label) {
    return bounded((async()=>{for(;;){const result=predicate();if(result)return result;if(closed)throw Error(`${label}: child exited ${JSON.stringify(exitRecord)} ${stderr}`);await once(events,'changed');}})(),label);
  }
  function send(value) {child.stdin.write(typeof value==='string'?value:JSON.stringify(value)+'\n');}
  async function rpc(method,params) {const requestId=++id;send({jsonrpc:'2.0',id:requestId,method,...(params===undefined?{}:{params})});return until(()=>frames.find(frame=>frame.id===requestId),`RPC ${method}`);}
  async function initialize(version='2025-11-25') {const result=await rpc('initialize',{protocolVersion:version,capabilities:{},clientInfo:{name:'debug-native-public-fixture',version:'1'}});send({jsonrpc:'2.0',method:'notifications/initialized'});return result;}
  async function finish(reason='eof') {
    if(!closed){if(reason==='eof')child.stdin.end();else child.kill(reason);}
    return bounded(exit,`exit ${reason}`);
  }
  async function forceCleanup() {if(!closed){child.kill();try{await bounded(exit,'forced child cleanup',5000);}catch{child.kill('SIGKILL');await bounded(exit,'final owned child cleanup',5000);}}}
  const runtime={child,frames,send,rpc,until,initialize,finish,forceCleanup,command:{executable,args,cwd:directory},get closed(){return closed;},get stderr(){return stderr;},
    rawRecord:()=>({command:{executable,args,cwd:directory},pid:child.pid,stdout:Buffer.concat(raw).toString('utf8'),stdoutSha256:sha(Buffer.concat(raw)),stderr,stderrSha256:sha(stderr),frames:plain(frames),nonJson:errors,exit:exitRecord||null})};
  try {await until(()=>stderr.match(/HTTP API:\s+http:\/\/127\.0\.0\.1:(\d+)/u),'startup diagnostic');runtime.port=Number(stderr.match(/HTTP API:\s+http:\/\/127\.0\.0\.1:(\d+)/u)[1]);return runtime;}
  catch(error){await forceCleanup();error.rawRecord=runtime.rawRecord();throw error;}
}
export function httpRequest(port,method,url,body) {
  const text=body===undefined?undefined:typeof body==='string'?body:JSON.stringify(body);
  return bounded(new Promise((resolve,reject)=>{
    const request=http.request({host:'127.0.0.1',port,method,path:url,agent:false},response=>{const chunks=[];response.on('data',chunk=>chunks.push(chunk));response.on('end',()=>resolve({status:response.statusCode,headers:response.headers,body:Buffer.concat(chunks).toString('utf8')}));response.on('error',reject);});
    request.on('error',reject);if(text!==undefined)request.write(text);request.end();
  }),`${method} ${url}`);
}
export function sse(port) {
  const events=new EventEmitter(),frames=[];let stream,buffer='',ended=false;
  const request=http.get({host:'127.0.0.1',port,path:'/api/events',agent:false},response=>{stream=response;response.on('data',chunk=>{buffer+=chunk.toString('utf8');let index;while((index=buffer.indexOf('\n\n'))!==-1){frames.push(buffer.slice(0,index+2));buffer=buffer.slice(index+2);}events.emit('changed');});response.on('end',()=>{ended=true;events.emit('changed');});});
  request.on('error',error=>events.emit('fixture-error',error));
  return {frames,get stream(){return stream;},get ended(){return ended;},close(){stream?.destroy();request.destroy();},async count(number){await bounded((async()=>{while(frames.length<number)await once(events,'changed');})(),'SSE data');},async end(){await bounded((async()=>{while(!ended)await once(events,'changed');})(),'SSE end');}};
}
export function normalizeGenerated(result,entry,start,end) {
  const value=plain(result);
  for(const key of entry.generated||[]) {
    const current=at(value,key);const expected=at(entry.expect.subset||entry.expect.equals||{},key);
    if(key.endsWith('eventId'))assert.match(current,/^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$/iu);
    else assert.ok(Number.isInteger(current)&&current>=start&&current<=end,`generated timestamp ${current}`);
    if(expected!==undefined){const parts=key.split('.'),last=parts.pop();at(value,parts.join('.'))[last]=expected;}
  }
  return value;
}
export async function assertPortClosed(port) {
  try{await httpRequest(port,'GET','/api/health');throw Error('owned listener still accepts connections');}
  catch(error){assert.ok(['ECONNREFUSED','ECONNRESET'].includes(error.code),error.message);}
}
export const quietBarrier=()=>delay(30);
