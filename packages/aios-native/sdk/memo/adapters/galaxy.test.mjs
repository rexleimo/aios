import assert from 'node:assert/strict';
import fs from 'node:fs';
import path from 'node:path';
import net from 'node:net';
import crypto from 'node:crypto';
import { spawnSync } from 'node:child_process';
import { pathToFileURL } from 'node:url';
import { NativeMemoClient } from '../client.mjs';
import { createMemoProjections } from './projections.mjs';

const executable=process.argv[2],admission=JSON.parse(fs.readFileSync(process.argv[3]));
const root=fs.mkdtempSync(path.join(process.env.TEMP,'memo-galaxy-boundaries-')),source=path.join(root,'assets');
const sha=bytes=>crypto.createHash('sha256').update(bytes).digest('hex');
const verify=()=>{for(const row of admission.sourceFacts)assert.equal(sha(fs.readFileSync(path.join(admission.source,row.path))),row.sha256,row.path)};
verify();fs.cpSync(admission.source,source,{recursive:true,dereference:true});
const gui=path.join(source,'scripts/lib/memory/genealogy-gui');
fs.writeFileSync(path.join(gui,'index.html'),'<!doctype html><head></head><body>Galaxy</body>');
fs.writeFileSync(path.join(gui,'app.js'),'window.galaxyReady=true;');
const base=path.join(root,'base');fs.mkdirSync(base);
const env={...process.env,AIOS_PROJECT_ROOT:base,AIOS_PROJECT_STATE_DIR:'',AIOS_NO_WORKSPACE_REGISTRY:'1',HOME:path.join(root,'home'),USERPROFILE:path.join(root,'home'),AIOS_HOME:path.join(root,'home')};
const cli=path.join(source,'mcp-server/src/contextdb/shell/cli.ts'),tsx=path.join(source,'mcp-server/node_modules/tsx/dist/cli.mjs');
for(const args of [['session:new','--agent','fixture','--project','fixture','--goal','graph','--session-id','fixture'],['event:add','--session','fixture','--role','user','--text','deployment evidence','--refs','README.md']]){
  const result=spawnSync(process.execPath,[tsx,cli,...args,'--workspace',base],{cwd:base,env,encoding:'utf8',windowsHide:true,timeout:10000});assert.equal(result.error,undefined);assert.equal(result.status,0,result.stderr);
}
fs.writeFileSync(path.join(base,'README.md'),'referenced evidence');fs.writeFileSync(path.join(base,'unreferenced.txt'),'must remain outside graph reads');
const original=await import(pathToFileURL(path.join(source,'scripts/lib/memory/memo/cli/surface/gui.mjs')));
const client=new NativeMemoClient({executable,cwd:root,environment:env});
const native=createMemoProjections(client,{sourceRoot:source}).namespace('cli/surface/gui.mjs');
const freePort=async()=>{const probe=net.createServer();await new Promise((resolve,reject)=>{probe.once('error',reject);probe.listen(0,'127.0.0.1',resolve)});const port=probe.address().port;await new Promise(resolve=>probe.close(resolve));return port};
const delay=ms=>new Promise(resolve=>setTimeout(resolve,ms));
const observations=[];let assertions=0;
try{
  for(const [mode,api]of[['source',original],['native',native]]){
    const workspace=path.join(root,mode);fs.cpSync(base,workspace,{recursive:true});const port=await freePort(),origin='http://127.0.0.1:'+port;
    const promise=api.runMemoGuiServer(api.buildMemoGuiLaunchPlan(['gui','--no-open','--project','fixture','--port',String(port)],{workspaceRoot:workspace,aiosRootDir:source}));
    let failure;promise.catch(error=>{failure=error});const rows=[],exchanges=[];
    try{
      const started=Date.now();for(;;){if(failure)throw failure;try{const reply=await fetch(origin+'/api/sessions',{signal:AbortSignal.timeout(500)});if(reply.status===200)break}catch(error){if(Date.now()-started>15000)throw error}await delay(25)}
      async function request(target,{method='GET',foreignOrigin,expectedStatus,expectedBody}={}){
        const startedAt=Date.now();
        const response=await fetch(origin+target,{method,headers:foreignOrigin?{Origin:foreignOrigin}:undefined});
        const body=await response.text();assert.equal(response.status,expectedStatus);assertions++;
        exchanges.push({target,method,startedAt,finishedAt:Date.now()});
        if(expectedBody!==undefined){assert.equal(body,expectedBody);assertions++}
        const headers=Object.fromEntries(['content-type','access-control-allow-origin','access-control-allow-methods','access-control-allow-headers','vary'].map(key=>[key,response.headers.get(key)]));
        const row={target,method,status:response.status,body,headers};rows.push(row);return row;
      }
      const page=await request('/',{expectedStatus:200});assert.match(page.body,/Galaxy/u);const config=page.body.match(/window\.__MEMORY_GALAXY_CONFIG__\s*=\s*([^;]+);/u);assert.ok(config);const decoded=JSON.parse(config[1]);assert.equal(decoded.workspaceRoot,workspace);assertions+=3;
      const script=await request('/app.js',{expectedStatus:200,expectedBody:'window.galaxyReady=true;'});assert.equal(script.headers['content-type'],'application/javascript; charset=utf-8');assertions++;
      const graph=await request('/api/genealogy?include-events=true',{expectedStatus:200});assert.match(graph.body,/deployment evidence/u);assertions++;
      await request('/api/file?file=README.md',{expectedStatus:200,expectedBody:'referenced evidence'});
      for(const [target,foreignOrigin,status,body]of[
        ['/api/file','',400,'Missing ?file='],['/api/file?file=../outside.txt','',403,'Path traversal denied'],
        ['/api/file?file=unreferenced.txt','',403,'File is not referenced by the graph'],
        ['/api/sessions?workspace='+encodeURIComponent(path.join(root,'foreign-workspace')),'',403,'Workspace not allowed'],
        ['/api/sessions','https://foreign.example',403,'Forbidden origin'],['/missing.js','',404,'Not found'],
      ])await request(target,{foreignOrigin,expectedStatus:status,expectedBody:body});
      const options=await request('/api/sessions',{method:'OPTIONS',foreignOrigin:origin,expectedStatus:204,expectedBody:''});assert.equal(options.headers['access-control-allow-origin'],origin);assertions++;
      fs.unlinkSync(path.join(workspace,'README.md'));await request('/api/file?file=README.md',{expectedStatus:404,expectedBody:'File not found'});
      observations.push({mode,workspace,origin,config:decoded,graph:JSON.parse(graph.body),rows,exchanges});
    }finally{promise.kill('SIGTERM');await promise}
    const rebound=net.createServer();await new Promise((resolve,reject)=>{rebound.once('error',reject);rebound.listen(port,'127.0.0.1',resolve)});await new Promise(resolve=>rebound.close(resolve));assertions++;
  }
  function normalize(value,record){if(typeof value==='string')return value.replaceAll(record.workspace,'<WORKSPACE>').replaceAll(record.origin,'<ORIGIN>');if(Array.isArray(value))return value.map(item=>normalize(item,record));if(value&&typeof value==='object')return Object.fromEntries(Object.entries(value).map(([key,item])=>[key,normalize(item,record)]));return value}
  assert.deepEqual(normalize(observations[1].config,observations[1]),normalize(observations[0].config,observations[0]));
  const graphs=observations.map(record=>{
    const value=normalize(record.graph,record),exchange=record.exchanges[2],millis=Date.parse(value.generatedAt);
    assert.equal(new Date(millis).toISOString(),value.generatedAt);assert.ok(millis>=exchange.startedAt&&millis<=exchange.finishedAt);assertions+=2;
    const {generatedAt,...stable}=value;return stable;
  });
  assert.deepEqual(graphs[1],graphs[0]);assertions+=2;
  for(let index=1;index<observations[0].rows.length;index++){
    const left=normalize(observations[0].rows[index],observations[0]),right=normalize(observations[1].rows[index],observations[1]);
    if(index===2){left.body=graphs[0];right.body=graphs[1]}
    assert.deepEqual(right,left);assertions++;
  }
}finally{await client.dispose();verify();fs.rmSync(root,{recursive:true,force:true})}
console.log(JSON.stringify({status:'PASS',scenario:'MR.HTTP.genealogy-confinement',assertions,sourceFixture:'Existing server_test.go public graph/file/static/origin/workspace boundary fixture, seeded once by authenticated source ContextDB CLI and copied to both roots.',normalization:'Only exact owned workspace/origin prefixes. Only graph.generatedAt is separately checked as canonical ISO generated inside its recorded exchange interval; both actual values and intervals retained. Every other graph/config JSON value and all error/file/static bodies remain exact.',observations,canonicalReceipt:false}));
