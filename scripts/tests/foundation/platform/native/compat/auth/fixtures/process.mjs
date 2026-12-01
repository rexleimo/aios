import assert from 'node:assert/strict';
import {spawn} from 'node:child_process';
import fs from 'node:fs/promises';
import os from 'node:os';
import path from 'node:path';
import {root} from '../../../mcp-client.mjs';

const pending = new Set();
const secrets = new Set(['fixture-private-payload']);
export function secret(value) { secrets.add(value); return value; }
export function safe(condition, message) { assert.ok(condition, message); }
export function key(site, account, kind) { return `${site}\0${account}\0${kind}`; }
export function inner(frame) { return JSON.parse(frame.result.content[0].text); }
export {root};

function redacted(text) {
  for (const value of secrets) text = text.split(value).join('[redacted]');
  return text;
}

async function waitClose(child, timeout=5000) {
  if (child.exitCode !== null) return child.exitCode;
  return await new Promise((resolve,reject) => {
    const timer=setTimeout(()=>{ child.kill(); reject(new Error('Owned fixture process did not close')); },timeout);
    child.once('close',code=>{clearTimeout(timer);resolve(code);});
  });
}

async function command(executable,args,options={}) {
  const child=spawn(executable,args,{windowsHide:true,stdio:['ignore','pipe','pipe'],...options});
  let stdout='',stderr='';child.stdout.on('data',data=>stdout+=data);child.stderr.on('data',data=>stderr+=data);
  child.on('error',()=>{});
  const code=await waitClose(child,35000);
  return {code,stdout,stderr};
}

export async function fixture(t) {
  const temp=await fs.mkdtemp(path.join(process.platform==='win32'?'C:/Users/Administrator/AppData/Local/Temp/opencode':os.tmpdir(),'aios-auth-process-'));
  const cwd=path.join(root,'packages/aios-native'),mod=path.join(temp,'fixture.mod');
  const executable=path.join(temp,process.platform==='win32'?'auth-fixture.exe':'auth-fixture');
  t.after(async()=>{
    const failures=[];
    for(const child of [...pending].reverse()){
      child.stdin?.end();
      try { await waitClose(child); } catch { failures.push(new Error('Owned fixture cleanup failed')); }
      pending.delete(child);
    }
    await fs.rm(temp,{recursive:true,force:true});
    if(failures.length)throw new AggregateError(failures,'Auth fixture cleanup failed');
  });
  const source=await fs.readFile(path.join(cwd,'go.mod'),'utf8');
  await fs.writeFile(mod,source+(source.includes('github.com/coder/websocket')?'':'\nrequire github.com/coder/websocket v1.8.15\n'));
  await fs.copyFile(path.join(cwd,'go.sum'),path.join(temp,'fixture.sum'));
  const overlay=process.env.AIOS_AUTH_TEST_OVERLAY?`-overlay=${process.env.AIOS_AUTH_TEST_OVERLAY}`:'';
  const result=await command('go',['test','-c','-o',executable,'./internal/transport/auth/tests'],{cwd,env:{...process.env,GOTOOLCHAIN:'go1.25.0',CGO_ENABLED:'0',GOWORK:'off',GOFLAGS:`-modfile=${mod} -mod=mod ${overlay}`}});
  safe(result.code===0,`Fixture compilation failed: ${redacted(result.stderr)}`);
  const store=path.join(temp,'store.json');
  await fs.writeFile(store,JSON.stringify({entries:{}}));
  const env={...process.env,HOME:temp,USERPROFILE:temp,TEMP:temp,TMP:temp,PATH:path.join(temp,'no-node-python-security')};
  for(const name of Object.keys(env))if(name.startsWith('AIOS_CRED_'))delete env[name];
  return {
    temp,store,executable,env,
    async state(entries={},fail='') { await fs.writeFile(store,JSON.stringify({entries,fail})); },
    async cli(args,{platform=false}={}) {
      return await command(executable,['--auth-fixture',platform?'platform-cli':'cli',...(platform?[]:[store,'http://127.0.0.1:1']),...args],{cwd:temp,env});
    },
    service(url='http://127.0.0.1:1',{platform=false,extraEnv={}}={}) {
      return new Session(executable,['--auth-fixture',platform?'platform-service':'service',...(platform?[]:[store,url])],{cwd:temp,env:{...env,...extraEnv}});
    },
    async browser() {
      const child=spawn(executable,['--auth-fixture','server'],{cwd:temp,env,windowsHide:true,stdio:['pipe','pipe','pipe']});pending.add(child);
      const url=await new Promise((resolve,reject)=>{
        let buffer='';const timer=setTimeout(()=>reject(new Error('Fixture server not ready')),5000);
        child.stdout.on('data',chunk=>{buffer+=chunk;if(buffer.includes('\n')){clearTimeout(timer);resolve(buffer.trim());}});
        child.on('error',()=>{clearTimeout(timer);reject(new Error('Fixture server spawn failed'));});
      });
      return {url,
        async control(value){safe((await fetch(url+'/control',{method:'POST',body:JSON.stringify(value),signal:AbortSignal.timeout(5000)})).ok,'Fixture control failed');},
        async state(){return await (await fetch(url+'/state',{signal:AbortSignal.timeout(5000)})).json();},
        async waitHeld(){await fetch(url+'/wait-held',{signal:AbortSignal.timeout(5000)});},
        async close(){child.stdin.end();await waitClose(child);pending.delete(child);},
      };
    },
  };
}

class Session {
  constructor(executable,args,options) {
    this.child=spawn(executable,args,{...options,windowsHide:true,stdio:['pipe','pipe','pipe']});pending.add(this.child);
    this.frames=[];this.buffer='';this.stderr='';this.waiters=[];this.next=1;this.closed=false;this.bad=false;
    this.child.stdout.on('data',chunk=>{
      this.buffer+=chunk;
      while(this.buffer.includes('\n')){
        const end=this.buffer.indexOf('\n'),line=this.buffer.slice(0,end);this.buffer=this.buffer.slice(end+1);
        try{this.frames.push(JSON.parse(line));}catch{this.bad=true;}
      }
      for(const wake of this.waiters.splice(0))wake();
    });
    this.child.stderr.on('data',chunk=>this.stderr+=chunk);
    this.child.stdin.on('error',()=>{});
    this.child.on('error',()=>{this.bad=true;});
    this.child.on('close',()=>{this.closed=true;for(const wake of this.waiters.splice(0))wake();});
  }
  send(value){this.raw(JSON.stringify(value)+'\n');}
  raw(value){this.child.stdin.write(value);}
  async until(predicate){
    const end=Date.now()+8000;
    while(!predicate()){
      safe(!this.closed && Date.now()<end,'MCP fixture closed or timed out before expected response');
      await new Promise(resolve=>{const wake=()=>{clearTimeout(timer);resolve();};const timer=setTimeout(wake,Math.max(1,end-Date.now()));this.waiters.push(wake);});
    }
    safe(!this.bad,'Malformed MCP output');
  }
  async request(method,params={}){
    const id=this.next++;this.send({jsonrpc:'2.0',id,method,params});
    await this.until(()=>this.frames.some(frame=>frame.id===id));return this.frames.find(frame=>frame.id===id);
  }
  async tool(name,args){return await this.request('tools/call',{name,arguments:args});}
  async finish(){this.child.stdin.end();const code=await waitClose(this.child);pending.delete(this.child);safe(code===0,'MCP fixture exited nonzero');safe(!this.bad && this.buffer.trim()==='','MCP stdout framing failure');return this.frames;}
  async breakOutput(){this.child.stdout.destroy();this.send({id:999,method:'tools/list'});const code=await waitClose(this.child);pending.delete(this.child);safe(code===1,'Broken output did not fail transport');}
}
