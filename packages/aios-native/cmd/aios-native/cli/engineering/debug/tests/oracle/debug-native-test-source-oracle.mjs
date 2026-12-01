// Independent Node source oracle. IO substitutions are explicit fixture ports only.
import fs from 'node:fs';
import path from 'node:path';
import vm from 'node:vm';
import { EventEmitter } from 'node:events';
import { stripTypeScriptTypes } from 'node:module';
import { root,sha,source } from './debug-native-test-records.mjs';

export const clockValue=Date.parse('2026-11-01T12:00:00Z');
export const fixtureUuid='00000000-0000-4000-8000-000000000001';
const names=['storage','mcp','events','api','server','cli'];
export function sourceManifest() {
  return [...names.map(name=>source(`packages/debug-hub/src/${name}.ts`)),source('packages/debug-hub/src/types.ts'),source('packages/debug-hub/src/ui.html'),
    source('packages/debug-hub/node_modules/@modelcontextprotocol/sdk/package.json',[[1,15]]),
    source('packages/debug-hub/node_modules/@modelcontextprotocol/sdk/dist/esm/server/index.js',[[95,149],[270,281]]),
    source('packages/debug-hub/node_modules/@modelcontextprotocol/sdk/dist/esm/server/stdio.js',[[1,74]]),
    source('packages/debug-hub/node_modules/@modelcontextprotocol/sdk/dist/esm/shared/stdio.js',[[1,30]]),
    source('packages/debug-hub/node_modules/@modelcontextprotocol/sdk/dist/esm/shared/protocol.js',[[169,176],[273,423],[886,918]]),
    source('packages/debug-hub/node_modules/@modelcontextprotocol/sdk/dist/esm/types.js',[[1,5],[110,130],[1277,1344]])];
}
export function exactSource(name) {return fs.readFileSync(path.join(root,`packages/debug-hub/src/${name}`),'utf8');}
export function dependencyManifest() {
  const base=path.join(root,'packages/debug-hub/node_modules'),entries=[];
  function walk(directory,ancestors=new Set()) {
    const real=fs.realpathSync(path.join(base,directory));if(ancestors.has(real))throw Error('cyclic oracle dependency directory');
    const next=new Set([...ancestors,real]);
    for(const name of fs.readdirSync(path.join(base,directory)).sort()) {
      if(name==='.bin')continue;
      const relative=path.posix.join(directory,name),file=path.join(base,relative),stat=fs.statSync(file);
      if(stat.isDirectory())walk(relative,next);else if(stat.isFile())entries.push({path:relative,sha256:sha(fs.readFileSync(file))});
    }
  }
  walk('');return {base,entries,sha256:sha(JSON.stringify(entries)),excluded:['.bin shims; no oracle child invokes them']};
}
function behaviorBody(text,isTs=true) {
  return (isTs?stripTypeScriptTypes(text,{mode:'strip'}):text)
    .replace(/^import[\s\S]*?from\s*['"][^'"]+['"];[\r\n]*/gmu,'')
    .replace(/^export[^;\n]*\sfrom\s*['"][^'"]+['"];[\r\n]*/gmu,'').replace(/^export /gmu,'');
}
export function memoryOracle(spec={}) {
  let now=clockValue,nextTimer=0,requestCallback;
  const base=path.resolve('V:/synthetic-debug-store'),workspace=path.resolve('V:/synthetic-debug-workspace');
  const files=new Map(),dirs=new Set(),timers=new Map(),captures=[],transforms=[],faults=spec.faults||[];
  const absolute=value=>path.resolve(String(value));
  class Clock extends Date {
    constructor(...args){super(...(args.length?args:[now]));}static now(){return now;}
    datePart(type) {return Number(new Intl.DateTimeFormat('en-US',{timeZone:spec.timeZone||'UTC',year:'numeric',month:'numeric',day:'numeric'}).formatToParts(this).find(part=>part.type===type).value);}
    getFullYear(){return this.datePart('year');}getMonth(){return this.datePart('month')-1;}getDate(){return this.datePart('day');}
  }
  const context=vm.createContext({Date:Clock,Buffer,URL,URLSearchParams,setTimeout:(fn,delay)=>{const id=++nextTimer;timers.set(id,{fn,due:now+delay,delay});return id;},clearTimeout:id=>timers.delete(id)}, {codeGeneration:{strings:false,wasm:false}});
  const ErrorType=vm.runInContext('Error',context);
  const exists=value=>files.has(absolute(value))||dirs.has(absolute(value));
  function check(op,file) {const rel=path.relative(base,absolute(file)).replaceAll('\\','/');const fault=faults.find(item=>item.op===op&&(item.file===rel||item.file==='*'));if(fault)throw Object.assign(new ErrorType(`synthetic ${fault.code}: ${op} ${rel}`),{code:fault.code});}
  function seed(file,text) {const target=absolute(file.startsWith('@WORKSPACE@')?file.replace('@WORKSPACE@',workspace):path.join(base,file));files.set(target,text.replaceAll('@WORKSPACE@',JSON.stringify(workspace).slice(1,-1)));let current=path.dirname(target);while(current!==path.dirname(current)){dirs.add(current);current=path.dirname(current);}}
  for(const item of spec.seed||[])seed(item.file,item.text);
  const ports={
    join:path.join,relative:path.relative,sep:path.sep,randomUUID:()=>fixtureUuid,existsSync:exists,
    mkdir:async file=>{check('mkdir',file);dirs.add(absolute(file));},
    readFile:async file=>{check('readFile',file);if(!files.has(absolute(file)))throw Object.assign(new ErrorType('synthetic missing file'),{code:'ENOENT'});return files.get(absolute(file));},
    writeFile:async(file,text)=>{check('writeFile',file);files.set(absolute(file),String(text));},
    appendFile:async(file,text)=>{check('appendFile',file);files.set(absolute(file),(files.get(absolute(file))||'')+text);},
    readdir:async file=>{check('readdir',file);if(!exists(file))throw Object.assign(new ErrorType('synthetic missing dir'),{code:'ENOENT'});const result=new Set();for(const item of [...files.keys(),...dirs]){const rel=path.relative(absolute(file),item);if(rel&&!rel.startsWith('..')&&!path.isAbsolute(rel))result.add(rel.split(path.sep)[0]);}return [...result].sort();},
    unlink:async file=>{check('unlink',file);files.delete(absolute(file));},
    rm:async file=>{check('rm',file);const value=absolute(file);for(const item of files.keys())if(item===value||item.startsWith(value+path.sep))files.delete(item);for(const item of dirs)if(item===value||item.startsWith(value+path.sep))dirs.delete(item);},
    execSync:(command,options)=>{captures.push({command,options,executed:false});if(spec.discoveryFailure)throw new ErrorType('synthetic discovery failure');return spec.discoveryStdout||'';},
  };
  Object.assign(context,ports);
  function module(name,expression,extra={}) {
    const original=exactSource(name),isTs=name.endsWith('.ts');let body=behaviorBody(original,isTs);
    if(name==='api.ts')body=body.replace("await import('node:fs/promises')",'__assetFs').replace("await import('node:path')",'__path').replace("await import('node:url')",'__url').replaceAll('import.meta.url',JSON.stringify('file:///source-oracle/api.js'));
    Object.assign(context,extra);transforms.push({path:`packages/debug-hub/src/${name}`,sourceSha256:sha(original),transformedSha256:sha(body),linkage:'TS type erasure and import/export port linkage only'});
    return new vm.Script(`(()=>{${body}\nreturn (${expression});})()`,{filename:name}).runInContext(context,{timeout:2000});
  }
  const {Storage}=module('storage.ts','{Storage}');const {createMcpHandler,mcpToolDefinitions}=module('mcp.ts','{createMcpHandler,mcpToolDefinitions}');
  const {EventBus}=module('events.ts','{EventBus}');const store=new Storage(base),handler=createMcpHandler(store),events=new EventBus();
  const fakeServer={listening:false,once(){},removeListener(){},listen(){throw Error('socket bind prohibited in memory oracle');},close(done){done();},address(){return null;}};
  const {createApiServer}=module('api.ts','{createApiServer}',{createServer:callback=>{requestCallback=callback;return fakeServer;},__assetFs:{readFile:async()=>exactSource('ui.html')},__path:{join:path.join},__url:{fileURLToPath:()=>'/source-oracle/'}});
  createApiServer(store,events);
  function input(value) {if(typeof value==='string')return value.replace('@DATA@',base).replace('@WORKSPACE@',workspace);if(Array.isArray(value))return value.map(input);if(value&&typeof value==='object')return Object.fromEntries(Object.entries(value).map(([key,item])=>[key,input(item)]));return value;}
  async function call(name,args={}) {try{return {returned:await handler(name,input(args))};}catch(error){return {thrown:{message:error.message}};}}
  async function storeCall(name,args=[]) {try{return {returned:await store[name](...input(args))};}catch(error){return {thrown:{message:error.message}};}}
  async function http(method,url,body) {
    const request=new EventEmitter();request.method=method;request.url=url;
    const response={status:0,headers:{},chunks:[],ended:false,writeHead(status,headers){this.status=status;this.headers=headers;},write(text){this.chunks.push(text);},end(text){if(text!==undefined)this.chunks.push(text);this.ended=true;}};
    const result=requestCallback(request,response);if(body!==undefined)request.emit('data',Buffer.from(typeof body==='string'?body:JSON.stringify(input(body))));request.emit('end');await result;
    return {request,response,status:response.status,headers:response.headers,body:response.chunks.join('')};
  }
  async function advance(milliseconds) {now+=milliseconds;for(const [id,timer]of timers)if(timer.due<=now){timers.delete(id);timer.fn();}for(let i=0;i<100;i++)await Promise.resolve();}
  function state() {return [...files].map(([file,text])=>({file:file.startsWith(base)?path.relative(base,file).replaceAll('\\','/'):file.replace(workspace,'@WORKSPACE@'),text})).sort((a,b)=>a.file.localeCompare(b.file));}
  return {base,workspace,store,call,storeCall,http,advance,state,captures,timers,transforms,definitions:mcpToolDefinitions,files,dirs,seed,input};
}

// Future admitted socket stage uses copies of the actual public files, not this VM.
export function copyExactNodeOracle(destination) {
  fs.mkdirSync(destination,{recursive:true});const manifest=[];
  for(const name of names) {
    const file=`${name}.ts`,original=exactSource(file);
    const transformed=stripTypeScriptTypes(original,{mode:'strip'}).replaceAll("'./storage.js'","'./storage.mjs'").replaceAll("'./events.js'","'./events.mjs'").replaceAll("'./api.js'","'./api.mjs'").replaceAll("'./mcp.js'","'./mcp.mjs'").replaceAll("'./server.js'","'./server.mjs'");
    fs.writeFileSync(path.join(destination,`${name}.mjs`),transformed);
    manifest.push({path:`packages/debug-hub/src/${file}`,sourceSha256:sha(original),copySha256:sha(transformed),transformation:'erase TS types; local module extension linkage only; no business edits'});
  }
  const ui=exactSource('ui.html');fs.writeFileSync(path.join(destination,'ui.html'),ui);
  fs.symlinkSync(path.join(root,'packages/debug-hub/node_modules'),path.join(destination,'node_modules'),process.platform==='win32'?'junction':'dir');
  return {files:manifest,assetSha256:sha(ui),dependencies:'exact installed SDK tree authenticated by source manifest; no npm install, compiled dist or network'};
}
