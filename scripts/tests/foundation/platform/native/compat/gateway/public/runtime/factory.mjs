import assert from 'node:assert/strict';
import fs from 'node:fs';
import path from 'node:path';
import { fileURLToPath } from 'node:url';
import { factories } from '../../support/legacy.mjs';
import { sha } from '../../support/bindings.mjs';
import { isolatedEnv,runOwned } from '../../support/process.mjs';
import { byteUpstream } from './upstream.mjs';

export class SeamUnavailable extends Error {constructor(code,detail){super(`${code}: ${detail}`);this.code=code;}}
async function gracefulBridge(api){
  api.requireNative();
  for(const entry of api.spawned.filter(item=>path.resolve(item.command)===path.resolve(api.context.binary))){
    if(entry.joined){if(entry.sync)assert.equal(entry.status,0);continue;}
    assert(entry.child&&entry.pid===entry.child.pid,'Only captured owned process handle may close');
    const joined=new Promise(resolve=>entry.child.once('close',resolve));
    assert(entry.child.stdin,'Accepted SDK transport must expose its owned stdin closure');
    if(!entry.child.stdin.writableEnded&&!entry.child.stdin.destroyed)entry.child.stdin.end();
    await joined;assert.equal(entry.child.exitCode,0,'SDK EOF must close owned factories and exit normally');assert.equal(entry.child.signalCode,null);assert(entry.joined);
  }
}
export async function withApp(setup,execute,{passthrough=false}={}){
  if(!process.env.AIOS_GATEWAY_FACTORY_CONTEXT)throw new SeamUnavailable('SDK_CONTEXT_MISSING','Actual fresh Go-backed legacy factory context absent; native forbidden this turn');
  const sandbox=fs.mkdtempSync('C:/Users/Administrator/AppData/Local/Temp/opencode/gateway-native-public-');let api,upstream,built,primary;const responses=new Set(),failures=[];
  try{
    upstream=await byteUpstream();const options=await setup({base:upstream.base,sandbox,upstream});api=await factories();
    const module=passthrough?await api.load('gateway/app.mjs'):api;
    built=passthrough?module.createGatewayApp(options):module.createRoutingGatewayApp(options);
    const request=async(route,body,options={})=>{const response=await built.app.request(route,{method:options.method??'POST',headers:{'content-type':'application/json',...options.headers},body:body===undefined?undefined:typeof body==='string'||body instanceof Uint8Array?body:JSON.stringify(body),signal:options.signal});responses.add(response);return response;};
    const result=await execute({request,built,api,upstream,sandbox,options});assert.equal(upstream.calls.length,0,'Callback transport may not silently become real upstream');return result;
  }catch(error){primary=error;throw error;}
  finally{
    for(const response of responses)if(!response.bodyUsed&&response.body&&!response.body.locked){try{await response.body.cancel();}catch(error){failures.push(error);}}
    if(api){try{await gracefulBridge(api);}catch(error){failures.push(error);}try{await api.close();}catch(error){failures.push(error);}}
    if(upstream){try{await upstream.close();}catch(error){failures.push(error);}}
    fs.rmSync(sandbox,{recursive:true,force:true});assert(!fs.existsSync(sandbox));if(failures.length)throw new AggregateError([...(primary?[primary]:[]),...failures],'Scenario/owned SDK EOF close failed');
  }
}
export async function withGateway(setup,execute,{passthrough=false,expectedUpstreamCalls=0}={}) {
  if(!process.env.AIOS_GATEWAY_FACTORY_CONTEXT)throw new SeamUnavailable('SDK_CONTEXT_MISSING','Parent must admit a fresh source-built Go-backed transport installation; current native execution forbidden');
  const sandbox=fs.mkdtempSync('C:/Users/Administrator/AppData/Local/Temp/opencode/gateway-native-public-');
  let api,server,upstream;const responses=new Set(), failures=[];
  try {
    upstream=await byteUpstream();const options=await setup({base:upstream.base,sandbox,upstream});
    const bornBefore=Date.now();api=await factories();const module=await api.load('gateway/serve.mjs');
    server=module.createGatewayServer({...options,mode:passthrough?'passthrough':'routing',host:'127.0.0.1',port:0});
    const address=await server.listen();assert(address.port>0);api.requireNative();
    if(process.platform==='win32'){
      const exe=path.join(process.env.SystemRoot,'System32/WindowsPowerShell/v1.0/powershell.exe');
      const probe=await runOwned(exe,['-NoProfile','-NonInteractive','-File',fileURLToPath(new URL('./owners/socket-owner.ps1',import.meta.url)),'-Port',String(address.port)],{cwd:sandbox,env:isolatedEnv(sandbox),timeoutMs:15000});
      assert(probe.joined&&!probe.timedOut&&!probe.spawnError);assert.equal(probe.exitCode,0,probe.stderr);
      const data=JSON.parse(probe.stdout.replace(/^\ufeff/u,''));const owners=Array.isArray(data)?data:[data];assert(owners.length);
      for(const owner of owners){assert(owner.executable);assert.equal(sha(fs.readFileSync(owner.executable)),api.context.binarySha256,'Listener must belong to actual admitted Go executable');assert(api.spawned.some(entry=>entry.pid===owner.pid||entry.pid===owner.parent),'Socket owner must be this test owned Go process/worker child');assert(Date.parse(owner.created)>=bornBefore);}
    }else throw new SeamUnavailable('OS_LISTENER_IDENTITY','Actual Linux/Darwin process/socket identity probe not yet bound; do not infer from Windows');
    const client=async(route,body,options={})=>{
      const response=await fetch(`http://127.0.0.1:${address.port}${route}`,{method:options.method??'POST',headers:{'content-type':'application/json',...options.headers},body:body===undefined?undefined:typeof body==='string'||body instanceof Uint8Array?body:JSON.stringify(body),signal:options.signal});
      responses.add(response);return response;
    };
    const value=await execute({client,server,options,upstream,sandbox,api,address});
    assert.equal(upstream.calls.length,expectedUpstreamCalls,'Actual byte upstream contacts must match explicit fixture script, never a fallback');
    return value;
  } finally {
    for(const response of responses)if(!response.bodyUsed&&response.body&&!response.body.locked){try{await response.body.cancel();}catch(error){failures.push(error);}}
    if(server){try{await server.close();assert.equal(server.address(),null);for(const item of api.spawned.filter(entry=>path.resolve(entry.command)===path.resolve(api.context.binary)))assert(item.joined,'Server close must join actual native owner before resolving');}catch(error){failures.push(error);}}
    if(api){try{await api.close();}catch(error){failures.push(error);}}
    if(upstream){try{await upstream.close();}catch(error){failures.push(error);}}
    fs.rmSync(sandbox,{recursive:true,force:true});assert(!fs.existsSync(sandbox));
    if(failures.length)throw new AggregateError(failures,'Owned resource cleanup/join failed');
  }
}
