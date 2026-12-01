// Permanent destination: tests/public/mcp.test.mjs. Outer MCP may be a transport adapter.
import test from 'node:test';
import fs from 'node:fs';
import path from 'node:path';
import assert from 'node:assert/strict';
import { spawnSync } from 'node:child_process';
import { fileURLToPath,pathToFileURL } from 'node:url';
import {configuration,workspace,tree} from './harness.mjs';

function tool(root,name,args){
 const {sourceRoot}=configuration(),loader=fileURLToPath(new URL('../fixtures/no-node-business.mjs',import.meta.url));
 const requests=[{jsonrpc:'2.0',id:1,method:'initialize',params:{protocolVersion:'2024-11-05',capabilities:{},clientInfo:{name:'workflow-contract',version:'1'}}},{jsonrpc:'2.0',id:2,method:'tools/list',params:{}},{jsonrpc:'2.0',id:3,method:'tools/call',params:{name,arguments:{...args,workspace:root}}}];
 const child=spawnSync(process.execPath,['--import',pathToFileURL(loader).href,path.join(sourceRoot,'scripts/aios-mcp-server.mjs')],{cwd:root,input:requests.map(row=>JSON.stringify(row)).join('\n')+'\n',encoding:'utf8',windowsHide:true,timeout:30000,maxBuffer:16*1024*1024,env:{...process.env,AIOS_ROOT:sourceRoot,AIOS_ROOT_DIR:sourceRoot,AIOS_PROJECT_ROOT:root}});
 assert(!child.error,'HARNESS_PROCESS_FAILURE: '+child.error?.message);assert.equal(child.status,0,child.stderr);
 const replies=child.stdout.trim().split(/\r?\n/).filter(Boolean).map(row=>JSON.parse(row));
 const list=replies.find(row=>row.id===2),called=replies.find(row=>row.id===3);
 assert(list?.result?.tools?.some(row=>row.name===name),'public MCP name missing');
 assert(called?.result,'public MCP tool reply missing');assert.equal(called.error,undefined);
 return {reply:called.result,list:list.result.tools};
}
test('workflow MCP status is read only and cannot use Node planning business fallback',t=>{
 const root=workspace(t),before=tree(root),{reply,list}=tool(root,'aios_plan_status',{});
 assert.deepEqual(JSON.parse(reply.content[0].text),{active:null,injection:null});assert.deepEqual(tree(root),before);
 const expected=['aios_plan_start','aios_plan_task','aios_plan_status','aios_plan_gate','aios_plan_auto_gate','aios_capability_evidence','aios_orchestrate'];
 for(const name of expected)assert(list.some(item=>item.name===name));
});
test('workflow MCP gate retains its mutation contract and missing-status refusal',t=>{
 const root=workspace(t),before=tree(root),{reply}=tool(root,'aios_plan_gate',{});
 assert.equal(reply.content[0].text,'aios_plan_gate requires status');assert.deepEqual(tree(root),before);
});
test('workflow MCP start then gate persists source-compatible status',t=>{
 const root=workspace(t),started=JSON.parse(tool(root,'aios_plan_start',{title:'MCP public fixture',client:'opencode',sessionId:'mcp'}).reply.content[0].text);
 assert.equal(started.workItemId,'');assert(fs.existsSync(path.join(root,started.relativePath)));
 const gated=JSON.parse(tool(root,'aios_plan_gate',{status:'executing',note:'Explicit mutation'}).reply.content[0].text);
 assert.equal(gated.status,'executing');assert.equal(gated.note,'Explicit mutation');
});
test('workflow MCP auto-gate keeps omitted observations/work-item channels omitted',t=>{
 const root=workspace(t),common={message:'Explicit implementation declaration',explicitIntent:'implement',dryRun:true,client:'opencode',sessionId:'same'};
 const before=tree(root),base=JSON.parse(tool(root,'aios_plan_auto_gate',common).reply.content[0].text);
 const extra=JSON.parse(tool(root,'aios_plan_auto_gate',{...common,observations:[{kind:'design.decision-blocked',evidenceRefs:['artifact:source-ignored-input']}],workItemId:'not-a-mcp-channel',newWorkItem:true}).reply.content[0].text);
 assert.deepEqual(extra.decision,base.decision);assert.deepEqual(tree(root),before);
});
test('workflow MCP context proposal does not expose confirmation mutation',t=>{
 const root=workspace(t),before=tree(root),{reply}=tool(root,'aios_plan_task',{task_id:'one',action:'confirm_context'});
 assert.equal(reply.content[0].text,'aios_plan_task action must be propose_context or status');assert.deepEqual(tree(root),before);
});
