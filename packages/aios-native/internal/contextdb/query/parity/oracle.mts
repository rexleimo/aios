// Test-only adapter to public TS APIs and its real SQLite boundary.
import fs from 'node:fs';
import path from 'node:path';
import {fileURLToPath,pathToFileURL} from 'node:url';
import readline from 'node:readline';
import assert from 'node:assert/strict';
let root=path.dirname(fileURLToPath(import.meta.url));
while(!fs.existsSync(path.join(root,'mcp-server/src/contextdb/store/core.ts'))) root=path.dirname(root);
const core=await import(pathToFileURL(path.join(root,'mcp-server/src/contextdb/store/core.ts')).href);
const sql=await import(pathToFileURL(path.join(root,'mcp-server/src/contextdb/store/sqlite.ts')).href);
const genealogy=await import(pathToFileURL(path.join(root,'mcp-server/src/contextdb/store/genealogy.ts')).href);
const OriginalDate=Date;let clock='2026-11-27T08:00:00.000Z';
globalThis.Date=class extends OriginalDate{constructor(...args:any[]){super(...(args.length?args:[clock]) as [any]);}static now(){return new OriginalDate(clock).getTime();}} as DateConstructor;
const opened=new Set<string>();
const dispatch=async(name:string,input:any)=>name==='genealogy'?genealogy.buildMemoryGenealogyGraph(input):name==='rebuildContextIndex'?core.rebuildContextIndex(input.workspaceRoot):(core as any)[name](input);
try{
 for await(const line of readline.createInterface({input:process.stdin})){
  try{
   const {action,options={},env,now}=JSON.parse(line);if(now)clock=now;
   if(env){for(const key of ['AIOS_PROJECT_STATE_DIR','AIOS_HOME','AIOS_NO_WORKSPACE_REGISTRY','CONTEXTDB_SEMANTIC','CONTEXTDB_SEMANTIC_PROVIDER'])delete process.env[key];Object.assign(process.env,env);}
   let result:any=null;const db=options.path;if(db)opened.add(db);
   if(action==='public')result=await dispatch(options.name,options.input);
   else if(action==='compare'){const expected=JSON.parse(JSON.stringify(await dispatch(options.name,options.input)));assert.deepStrictEqual(JSON.parse(options.actualJSON),expected);if(options.actualFileHex!==undefined)assert.equal(options.actualFileHex,fs.readFileSync(expected.outputPath).toString('hex'));result={ok:true};}
   else switch(action){
    case 'index.ensure':sql.ensureSqliteSidecar(db);break;
    case 'index.recreate':sql.recreateSqliteSidecar(db);break;
    case 'index.session':sql.upsertSessionRow(db,options.row);break;
    case 'index.event':sql.upsertEventRow(db,options.row);break;
    case 'index.checkpoint':sql.upsertCheckpointRow(db,options.row);break;
    case 'index.latest':result=sql.findLatestSessionRow(db,options);break;
    case 'index.seqs':result=sql.getSessionIndexedSeqs(db,options.sessionId);break;
    case 'index.events':result=sql.searchEventRows(db,options);break;
    case 'index.checkpoints':result=sql.searchCheckpointRows(db,options);break;
    case 'index.byId':result=sql.getEventRowById(db,options.eventId);break;
    case 'index.counts':result=sql.countSqliteRows(db);break;
    case 'index.close':sql.closeSqliteSidecar(db);opened.delete(db);break;
    default:throw Error('Unknown oracle action '+action);
   }
   console.log(JSON.stringify({result}));
  }catch(error:any){console.log(JSON.stringify({error:error.message}));}
 }
}finally{for(const db of opened)sql.closeSqliteSidecar(db);}
