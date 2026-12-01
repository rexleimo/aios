import fs from 'node:fs';
import path from 'node:path';
import readline from 'node:readline';
import { NativeMemoClient, installMemoNativeClient, closeMemoNativeClient } from '../generated/entry.mjs';
import { readJsonlEvents, memoEventsCacheStats } from '../generated/modules/storage/events/events-read.mjs';
import { withMemoStorageLock } from '../generated/modules/storage/base/lock.mjs';
import { listMemoEvents } from '../generated/modules/storage/views/query.mjs';

const [executable,workspace,mode]=process.argv.slice(2);
const client=new NativeMemoClient({executable,cwd:workspace});installMemoNativeClient(client);
const emit=value=>process.stdout.write(JSON.stringify(value)+'\n');
if(mode==='fill')for(let index=0;index<51;index++)await readJsonlEvents(path.join(workspace,'cache',index+'.jsonl'));
emit({stage:'ready',callerPID:process.pid,stats:memoEventsCacheStats()});
let pending,settlements=0;
const input=readline.createInterface({input:process.stdin});
for await(const raw of input){
  const request=JSON.parse(raw);
  if(request.action==='pending'){
    pending=withMemoStorageLock({workspaceRoot:workspace},async()=>{emit({stage:'pending'});return new Promise(()=>{})});
    pending.then(()=>{settlements++},()=>{settlements++});
  }else if(request.action==='health'){
    emit({stage:'health',rows:(await listMemoEvents(workspace,{storage:'file'})).map(row=>row.eventId)});
  }else if(request.action==='dispose'){
    const result=pending?.then(()=>({success:true}),error=>({success:false,name:error.name}));
    await closeMemoNativeClient();emit({stage:'disposed',pending:await result,settlements});input.close();break;
  }else throw new Error('Unknown caller fixture operation');
}
await closeMemoNativeClient();
