import fs from 'node:fs';
import path from 'node:path';
import {pathToFileURL} from 'node:url';
let input='';for await(const chunk of process.stdin)input+=chunk;
const {action,request:r,env,now,packet,workspaceObservation}=JSON.parse(input);
const root=process.env.AIOS_MEMO_ORACLE_ROOT;
try{
 const context=await import(pathToFileURL(path.join(root,'scripts/lib/memory/contextdb/runtime/execution-context.mjs')));
 if(action==='prepare'){
  const result=await context.assembleExecutionContext({rootDir:r.Root,plan:r.Plan,taskId:r.TaskID,budgetUnits:r.Budget,mode:r.Mode,persist:false,now:new Date(now),env});
  if(result.mode==='off'){process.stdout.write('{}');process.exit(0)}
  const preflight=await context.evaluateExecutionContextPreflight({rootDir:r.Root,packet:result.packet,receipt:result.receipt,mutationRefs:result.packet.task.targets});
  process.stdout.write(JSON.stringify({Text:result.assembly.contextText,Redactions:result.assembly.redactionTexts,Packet:result.packet,Receipt:result.receipt,PacketRef:result.paths.packetRef,ReceiptRef:result.paths.receiptRef,Assembly:result.assembly,Preflight:preflight,PacketPath:result.paths.packetPath,ReceiptPath:result.paths.receiptPath,PacketFile:JSON.stringify(result.packet,null,2)+'\n',ReceiptFile:JSON.stringify(result.receipt,null,2)+'\n'}));
 }else if(action==='finalize'){
  const {evaluateContextReconciliation}=await import(pathToFileURL(path.join(root,'scripts/lib/execution/lifecycle/evolve/context-reconciliation.mjs')));
  const result=await evaluateContextReconciliation({rootDir:r.Root,sessionId:r.Session||packet.plan?.sessionId||'orchestrate',packet,workspaceObservation,env,persist:false,now:new Date(now)});
  process.stdout.write(JSON.stringify({Result:result,ReceiptFile:JSON.stringify(result,null,2)+'\n'}));
 }else throw new Error('unsupported oracle action');
}catch(error){process.stdout.write(JSON.stringify({Error:String(error?.message||error),ErrorName:String(error?.name||'Error')}))}
