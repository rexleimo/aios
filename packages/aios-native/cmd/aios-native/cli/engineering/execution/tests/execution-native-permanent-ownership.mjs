// Read-only OS creation-identity observer. No PID signaling, adoption or native execution.
import fs from 'node:fs';
import path from 'node:path';
import {spawn} from 'node:child_process';
import {delay} from './execution-native-permanent-io.mjs';

export async function identity(pid) {
  if(!Number.isSafeInteger(pid)||pid<=0)return {state:'unknown',reason:'invalid pid'};
  if(process.platform==='linux') {
    try {
      const stat=fs.readFileSync('/proc/'+pid+'/stat','utf8'),fields=stat.slice(stat.lastIndexOf(')')+2).split(' ');
      return {state:'alive',pid,start:fields[19],boot:fs.readFileSync('/proc/sys/kernel/random/boot_id','utf8').trim()};
    } catch(error){return error.code==='ENOENT'?{state:'dead',pid}:{state:'unknown',pid,reason:error.code};}
  }
  if(process.platform!=='win32')return {state:'unknown',pid,reason:'OS creation-identity observer not admitted'};
  const executable=path.join(process.env.SystemRoot,'System32/WindowsPowerShell/v1.0/powershell.exe');
  const script=`$ErrorActionPreference='Stop';try {$ownedProc=Get-Process -Id ${pid};$ownedOS=Get-CimInstance -ClassName Win32_OperatingSystem;@{state='alive';pid=${pid};start=$ownedProc.StartTime.ToUniversalTime().Ticks.ToString();boot=$ownedOS.LastBootUpTime.ToUniversalTime().Ticks.ToString();host=[Environment]::MachineName}|ConvertTo-Json -Compress}catch {if($_.FullyQualifiedErrorId -like 'NoProcessFoundForGivenId*'){@{state='dead';pid=${pid}}|ConvertTo-Json -Compress}else{@{state='unknown';pid=${pid};reason='creation-identity-unavailable'}|ConvertTo-Json -Compress}}`;
  return await new Promise(resolve=>{
    const child=spawn(executable,['-NoLogo','-NoProfile','-NonInteractive','-Command',script],{windowsHide:true,stdio:['ignore','pipe','pipe'],env:{SystemRoot:process.env.SystemRoot}});
    let output='',error='';child.stdout.on('data',x=>{output+=x;});child.stderr.on('data',x=>{error+=x;});
    const timer=setTimeout(()=>child.kill(),5000);child.on('error',value=>{error=value.message;});
    child.on('close',code=>{clearTimeout(timer);try{resolve(code===0?JSON.parse(output):{state:'unknown',pid,reason:error||'identity query timeout/failure'});}
      catch{resolve({state:'unknown',pid,reason:'identity query invalid JSON'});}});
  });
}
export async function awaitGone(initial,timeoutMs=3000) {
  if(initial?.state!=='alive'||!initial.start||!initial.boot)return {state:'unprovable',observations:[],reason:'initial creation identity not proven'};
  const until=Date.now()+timeoutMs,observations=[];
  do {
    const current=await identity(initial.pid);observations.push(current);
    if(current.state==='unknown')return {state:'unprovable',observations};
    if(current.state==='dead'||current.start!==initial.start)return {state:'original-gone',observations};
    if(current.boot!==initial.boot||current.host!==initial.host)return {state:'unprovable',observations};
    await delay(40);
  } while(Date.now()<until);
  return {state:'surviving',observations};
}
export async function settleFixture(owned,initial) {
  const proofs=[];
  if(!initial)return {proofs,forced:false,complete:true};
  for(const item of [initial.client,initial.leaf])proofs.push({role:item===initial.client?'client':'leaf',...await awaitGone(item)});
  if(proofs.every(x=>x.state==='original-gone'))return {proofs,forced:false,complete:true};
  // Only the nonce-authenticated synthetic leaf observes this file. No OS signal by recovered PID.
  fs.writeFileSync(path.join(owned.directory,'stop.json'),JSON.stringify({nonce:owned.nonce}));
  const after=await Promise.all([initial.client,initial.leaf].map(item=>awaitGone(item,5000)));
  return {proofs,forced:true,complete:after.every(x=>x.state==='original-gone'),remediation:after};
}
