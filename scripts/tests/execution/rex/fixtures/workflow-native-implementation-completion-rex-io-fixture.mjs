import fs from 'node:fs';
import path from 'node:path';
import crypto from 'node:crypto';
import {fileURLToPath,pathToFileURL} from 'node:url';

// Test-only preload: fault the real independent Rex fs.renameSync call.
// No domain state, evidence, token or verdict is synthesized here.
const descriptor=process.env.WORKFLOW_TEST_REX_RENAME;
if(descriptor){
  const spec=JSON.parse(fs.readFileSync(descriptor,'utf8'));
  if(spec.kind!=='workflow-owned-test-rename.v1'||path.dirname(descriptor)!==spec.root)throw new Error('Invalid owned IO fixture');
  const original=fs.renameSync;
  fs.renameSync=(source,destination)=>{
    if(path.dirname(destination)===path.join(spec.root,'.rex-harness','activations')&&destination.endsWith('.json')&&fs.existsSync(spec.once)){
      fs.unlinkSync(spec.once);
      fs.appendFileSync(spec.observations,JSON.stringify({operation:'fs.renameSync',source,destination,code:'EIO',message:spec.message,actualRexProcess:true})+'\n');
      const error=new Error(spec.message);error.code='EIO';throw error;
    }
    return original(source,destination);
  };
}
export function installRexRenameFailure(root){
  const id=crypto.randomUUID(),descriptor=path.join(root,`workflow-native-implementation-completion-io-${id}.json`),once=descriptor+'.once',observations=descriptor+'.ndjson';
  const spec={kind:'workflow-owned-test-rename.v1',root:path.resolve(root),once,observations,message:'injected activation projection write failure'};
  fs.writeFileSync(descriptor,JSON.stringify(spec));fs.writeFileSync(once,'owned one-shot\n');
  const priorOptions=process.env.NODE_OPTIONS,priorDescriptor=process.env.WORKFLOW_TEST_REX_RENAME;
  process.env.WORKFLOW_TEST_REX_RENAME=descriptor;
  process.env.NODE_OPTIONS=[priorOptions,`--import=${pathToFileURL(fileURLToPath(import.meta.url)).href}`].filter(Boolean).join(' ');
  return ()=>{if(priorOptions===undefined)delete process.env.NODE_OPTIONS;else process.env.NODE_OPTIONS=priorOptions;if(priorDescriptor===undefined)delete process.env.WORKFLOW_TEST_REX_RENAME;else process.env.WORKFLOW_TEST_REX_RENAME=priorDescriptor;};
}
