import fs from 'node:fs';
import path from 'node:path';
import {pathToFileURL} from 'node:url';
const [root,input]=process.argv.slice(2);
const request=JSON.parse(fs.readFileSync(input));
const load=relative=>import(pathToFileURL(root+'/'+relative));
const reply={};
try{
 if(request.clock){const OriginalDate=Date;globalThis.Date=class extends OriginalDate{constructor(...args){super(...(args.length?args:[request.clock]))}static now(){return new OriginalDate(request.clock).getTime()}}}
 switch(request.operation){
 case 'compression-pure':{
  const owner=await load('scripts/lib/environment/aios-init/compression-tools.mjs');
  reply.result={cavemanCommand:owner.buildCavemanWindowsInstallCommand(),paths:owner.getCavemanVerificationPaths({home:request.home,cwd:request.workspace,env:request.env??{}}),rtk:request.agents.map(agent=>owner.buildRTKInitCommandForAgent(agent))};break;
 }
 case 'headroom':{
  const owner=await load('scripts/lib/environment/aios-init/headroom-installer.mjs'),calls=[];
  reply.result=await owner.ensureHeadroomInstalled({dryRun:request.dryRun,captureImpl:(command,args)=>{calls.push({command,args});const value=request.captures[command+' '+args.join(' ')]??{status:1,stdout:'',stderr:''};return value},runImpl:async(command,args)=>{calls.push({command,args,install:true});if(request.installFails)throw Error('controlled install failure')}});reply.calls=calls;break;
 }
 case 'marker':{
  const owner=await load('scripts/lib/environment/aios-init/agent-config.mjs');
  reply.result=owner.ensureMarker(request.workspace,request.config,{dryRun:request.dryRun});break;
 }
 case 'hooks':{
  const owner=await load('scripts/lib/environment/aios-init/hooks.mjs');
  const options={env:{},aiosRoot:request.install,dryRun:request.dryRun};
  reply.commands={saveGuard:owner.buildSaveGuardCommand(request.agent,request.workspace,options),rewrite:request.agent==='claude'?owner.buildCommandRewriteHookCommand(request.agent,request.workspace,options):'',offload:request.agent==='claude'?owner.buildOffloadCaptureCommand(request.agent,request.workspace,options):''};
  reply.result=owner.ensureHook(request.workspace,request.agent,options);break;
 }
 case 'workspace':{
  const owner=await load('scripts/lib/memory/contextdb/runtime/workspace.mjs');reply.result=await owner.initWorkspace(request.workspace);break;
 }
 case 'index':{
  const owner=await load('scripts/lib/memory/contextdb/registry/skill-index.mjs');reply.result=await owner.buildSkillIndex(request.workspace);await owner.writeSkillIndex(request.workspace,reply.result);break;
 }
 case 'memory':{
  const owner=await load('scripts/lib/memory/memo/care/workspace-memory.mjs');reply.result=owner.ensureWorkspaceMemorySession(request.workspace);break;
 }
 default:throw Error('unknown explicit oracle operation');
 }
}catch(error){reply.error={name:error.name,message:error.message,code:error.code??null,path:error.path??null,syscall:error.syscall??null}}
if(request.target&&fs.existsSync(request.target)&&fs.statSync(request.target).isFile())reply.rawBase64=fs.readFileSync(request.target).toString('base64');
process.stdout.write(JSON.stringify(reply)+'\n');
