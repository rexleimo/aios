import fs from 'node:fs';
import path from 'node:path';
import { spawn } from 'node:child_process';
import { pathToFileURL } from 'node:url';
import { steps } from '../verification/contract.mjs';
import { hash,rawRecord } from '../verification/files.mjs';
import { nodePublicCommand } from './owned.mjs';

async function capture(owned,executable,args){const record={executable,args,cwd:owned.cwd,joined:false,shell:false,startedAt:new Date().toISOString()};
  const out=[],err=[];let bytes=0,overflow=false;
  const child=spawn(executable,args,{cwd:owned.cwd,env:owned.environment,shell:false,windowsHide:true,stdio:['pipe','pipe','pipe']});
  const row={child,record};owned.children.push(row);record.pid=child.pid||null;
  const closed=new Promise(resolve=>{child.once('error',e=>{record.infrastructureError={code:e.code,message:e.message};});child.once('close',(code,signal)=>{record.exitCode=code;record.signal=signal;record.joined=true;resolve();});});
  row.closed=closed;
  for(const [stream,target]of [[child.stdout,out],[child.stderr,err]])stream?.on('data',b=>{bytes+=b.length;if(bytes<=2*1024*1024)target.push(Buffer.from(b));else{overflow=true;child.kill('SIGKILL');}});
  child.stdin?.on('error',e=>{if(!['EPIPE','ERR_STREAM_DESTROYED'].includes(e.code))record.infrastructureError={code:e.code,message:e.message};});child.stdin?.end();
  let timer;await Promise.race([closed,new Promise(resolve=>{timer=setTimeout(()=>{record.timedOut=true;child.kill('SIGKILL');resolve();},20000);})]);clearTimeout(timer);
  if(!record.joined){let join;await Promise.race([closed,new Promise(resolve=>{join=setTimeout(resolve,5000);})]);clearTimeout(join);}
  if(!record.joined){child.stdin?.destroy();child.stdout?.destroy();child.stderr?.destroy();child.unref();}
  if(overflow)record.infrastructureError={code:'CAPTURE_LIMIT',message:'bounded raw capture exceeded'};
  const stdout=Buffer.concat(out),stderr=Buffer.concat(err);
  Object.assign(record,{endedAt:new Date().toISOString(),stdoutBase64:stdout.toString('base64'),stderrBase64:stderr.toString('base64'),stdoutSha256:hash(stdout),stderrSha256:hash(stderr),
    stdoutRaw:rawRecord('stdout',stdout),stderrRaw:rawRecord('stderr',stderr)});return record;
}
export function runNativeStep(owned,index){if(!Number.isInteger(index)||index<0||index>3||!owned.copies.some(r=>r.path===owned.binary))throw Error('only closed admitted native steps');
  return capture(owned,owned.binary,['cli','judgment',...steps[index]]);}
export function runCapabilities(owned){if(!owned.copies.some(r=>r.path===owned.binary))throw Error('native copy absent');return capture(owned,owned.binary,['capabilities']);}
export async function runNodeStep(owned,index){if(!Number.isInteger(index)||index<0||index>3)throw Error('closed Node oracle step');const n=nodePublicCommand();
  const result=await capture(owned,n.executable,['--import',pathToFileURL(owned.guardFile).href,n.script,'judgment',...steps[index]]);
  const auditFile=path.join(owned.directory,`guard-${result.pid}.json`);
  if(!fs.existsSync(auditFile)){result.infrastructureError={code:'NODE_GUARD_AUDIT_MISSING',message:'Node guard audit missing'};result.guardAudit=null;}
  else result.guardAudit=JSON.parse(fs.readFileSync(auditFile));return result;
}
