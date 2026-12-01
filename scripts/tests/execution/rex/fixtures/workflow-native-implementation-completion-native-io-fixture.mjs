import fs from 'node:fs';
import path from 'node:path';
import crypto from 'node:crypto';
import {fileURLToPath} from 'node:url';

export function installNativePublicationPort(root,mode,nested={}){
  const installation=process.env.WORKFLOW_TEST_ADAPTER_INSTALLATION;
  if(!installation||!path.isAbsolute(installation))throw new Error('Owned test adapter installation required');
  const id=crypto.randomUUID(),descriptor=path.join(root,`workflow-native-implementation-completion-port-${id}.json`),once=descriptor+'.once',observations=descriptor+'.ndjson',nestedResult=descriptor+'.result.json';
  const spec={kind:'workflow-owned-public-sdk-port.v1',root:path.resolve(root),mode,once,observations,nestedResult,nested};
  fs.writeFileSync(descriptor,JSON.stringify(spec));fs.writeFileSync(once,'owned one-shot\n');
  const priorRoot=process.env.AIOS_ROOT_DIR,priorDescriptor=process.env.WORKFLOW_TEST_PORT_DESCRIPTOR;
  process.env.AIOS_ROOT_DIR=installation;process.env.WORKFLOW_TEST_PORT_DESCRIPTOR=descriptor;
  return {
    readNestedError(){const raw=JSON.parse(fs.readFileSync(nestedResult));if(raw.accepted)return null;const error=new Error(raw.message);if(raw.code!==undefined)error.code=raw.code;return error;},
    restore(){if(priorRoot===undefined)delete process.env.AIOS_ROOT_DIR;else process.env.AIOS_ROOT_DIR=priorRoot;if(priorDescriptor===undefined)delete process.env.WORKFLOW_TEST_PORT_DESCRIPTOR;else process.env.WORKFLOW_TEST_PORT_DESCRIPTOR=priorDescriptor;}
  };
}
