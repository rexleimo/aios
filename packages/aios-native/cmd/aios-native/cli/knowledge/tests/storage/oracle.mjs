// Future permanent path: knowledge/tests/storage/oracle.mjs. No native import.
import fs from 'node:fs';
import path from 'node:path';
import { fileURLToPath, pathToFileURL } from 'node:url';
let root=path.dirname(fileURLToPath(import.meta.url));
while(!fs.existsSync(path.join(root,'scripts/lib/memory/memo/storage.mjs'))){const up=path.dirname(root);if(up===root)throw new Error('Oracle repository root missing');root=up;}
const request=JSON.parse(fs.readFileSync(0,'utf8'));
const load=relative=>import(pathToFileURL(path.join(root,relative)));
const result={out:'',err:'',exit:0,errorCode:''};
if(request.service){
  const api=await load('scripts/lib/memory/memo/storage.mjs');
  const lock=await load('scripts/lib/memory/memo/storage/base/lock.mjs');
  const names={status:'getMemoStorageStatus',use:'switchMemoStorage',rebuild:'rebuildMemoStorage',doctor:'runMemoStorageDoctor'};
  try{
    const value=request.service==='inspect'?await lock.inspectMemoRootLocks(request.workspace):await api[names[request.service]](request.workspace,request.options||{});
    process.stdout.write(JSON.stringify({value,versions:{node:process.version,icu:process.versions.icu,unicode:process.versions.unicode}}));
  }catch(error){process.stdout.write(JSON.stringify({failure:{code:error.code||'',message:error.message}}));}
}else{
  const {parseMemoArgs}=await load('scripts/lib/tooling/cli/parse-args/knowledge/memo.mjs');
  const {runMemo}=await load('scripts/lib/memory/memo/cli/core/run.mjs');
  const {getMemoHelpText}=await load('scripts/lib/tooling/cli/help/memo.mjs');
  const parsed=parseMemoArgs(['memo',...(request.args||[])]);
  try{
    if(parsed.help)result.out+=getMemoHelpText(parsed.options.argv);
    else await runMemo(parsed.options,{rootDir:parsed.options.workspaceRoot||request.workspace,runtimeIdentity:request.identity??null,io:{log:(...text)=>{result.out+=text.join(' ')+'\n';}}});
    result.exit=process.exitCode||0;
  }catch(error){result.exit=1;result.err+=error.message+'\n';result.errorCode=error.code||'';}
  process.exitCode=0;
  process.stdout.write(JSON.stringify(result));
}
