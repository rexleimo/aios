import fs from 'node:fs';
import path from 'node:path';
import crypto from 'node:crypto';
import {fileURLToPath} from 'node:url';
import { execFileSync } from 'node:child_process';

const repoRoot = fileURLToPath(new URL('../../../../../', import.meta.url));

function buildPublicationPort(root) {
  const installation = path.join(root, 'publication-port');
  const directory = path.join(installation, 'dist', 'native', process.platform + '-' + process.arch);
  const binary = path.join(directory, process.platform === 'win32' ? 'aios-native.exe' : 'aios-native');
  fs.mkdirSync(directory, { recursive: true });
  execFileSync('go', ['test', '-c', '-o', binary, './internal/engineering/workflow/tests/sdkbridge'], {
    cwd: path.join(repoRoot, 'packages', 'aios-native'),
    env: { ...process.env, CGO_ENABLED: '0' },
    windowsHide: true,
    timeout: 120_000,
  });
  fs.writeFileSync(path.join(directory, 'capabilities.json'), JSON.stringify({
    schemaVersion: 1,
    runtime: 'aios-native',
    platform: process.platform,
    arch: process.arch,
    services: ['shell'],
    commands: ['cli'],
    binarySha256: crypto.createHash('sha256').update(fs.readFileSync(binary)).digest('hex'),
  }));
  fs.symlinkSync(path.join(repoRoot, 'rex-harness'), path.join(installation, 'rex-harness'),
    process.platform === 'win32' ? 'junction' : 'dir');
  return installation;
}

export function installNativePublicationPort(root,mode,nested={}){
  const installation=process.env.WORKFLOW_TEST_ADAPTER_INSTALLATION || buildPublicationPort(root);
  if(!installation||!path.isAbsolute(installation))throw new Error('Owned test adapter installation required');
  const id=crypto.randomUUID(),descriptor=path.join(root,`workflow-native-implementation-completion-port-${id}.json`),once=descriptor+'.once',observations=descriptor+'.ndjson',nestedResult=descriptor+'.result.json';
  const spec={kind:'workflow-owned-public-sdk-port.v1',root:path.resolve(root),mode,once,observations,nestedResult,nested};
  fs.writeFileSync(descriptor,JSON.stringify(spec));fs.writeFileSync(once,'owned one-shot\n');
  const priorRoot=process.env.AIOS_ROOT_DIR,priorDescriptor=process.env.WORKFLOW_TEST_PORT_DESCRIPTOR;
  const priorRuntime = process.env.AIOS_REX_RUNTIME;
  process.env.AIOS_ROOT_DIR=installation;process.env.WORKFLOW_TEST_PORT_DESCRIPTOR=descriptor;
  process.env.AIOS_REX_RUNTIME=process.execPath;
  return {
    readNestedError(){const raw=JSON.parse(fs.readFileSync(nestedResult));if(raw.accepted)return null;const error=new Error(raw.message);if(raw.code!==undefined)error.code=raw.code;return error;},
    restore(){if(priorRoot===undefined)delete process.env.AIOS_ROOT_DIR;else process.env.AIOS_ROOT_DIR=priorRoot;if(priorDescriptor===undefined)delete process.env.WORKFLOW_TEST_PORT_DESCRIPTOR;else process.env.WORKFLOW_TEST_PORT_DESCRIPTOR=priorDescriptor;
      if (priorRuntime === undefined) delete process.env.AIOS_REX_RUNTIME;
      else process.env.AIOS_REX_RUNTIME = priorRuntime;
    }
  };
}
