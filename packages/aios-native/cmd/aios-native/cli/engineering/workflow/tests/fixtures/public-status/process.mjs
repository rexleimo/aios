import { errorRecord } from './snapshot.mjs';

export async function runOwned(owned,executable,args,cwd,env,timeout=30000){
 const child=await owned.spawn(executable,args,{cwd,env});child.stdin.end();
 let timer,total=0,rejectOverflow;
 const limit=16*1024*1024,overflow=new Promise((_,reject)=>{rejectOverflow=reject;});
 const bound=chunk=>{total+=chunk.length;if(total>limit){for(const name of ['stdout','stderr'])child.browserTestCapture[name]=[Buffer.concat(child.browserTestCapture[name]).subarray(0,limit)];rejectOverflow(Object.assign(new Error('bounded child output exceeded 16MiB'),{code:'FIXTURE_OUTPUT_LIMIT'}));}};child.stdout.on('data',bound);child.stderr.on('data',bound);
 try{await Promise.race([child.browserTestClosed,overflow,new Promise((_,reject)=>{timer=setTimeout(()=>reject(Object.assign(new Error('owned child deadline exceeded'),{code:'FIXTURE_TIMEOUT'})),timeout);})]);}
 catch(error){error.observation={executable,args,cwd,pid:child.pid,stdout:Buffer.concat(child.browserTestCapture.stdout).toString('utf8'),stderr:Buffer.concat(child.browserTestCapture.stderr).toString('utf8'),error:errorRecord(error)};throw error;}
 finally{clearTimeout(timer);}
 const stdout=Buffer.concat(child.browserTestCapture.stdout),stderr=Buffer.concat(child.browserTestCapture.stderr);
 return {executable,args,cwd,pid:child.pid,exitCode:child.exitCode,signal:child.signalCode,stdout:stdout.toString('utf8'),stderr:stderr.toString('utf8'),stdoutBase64:stdout.toString('base64'),stderrBase64:stderr.toString('base64'),joined:true,identity:owned.children.find(row=>row.child===child).original};
}
