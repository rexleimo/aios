// Positive public assertions shared by current RED observation and future full fixtures.
import fs from 'node:fs';
import path from 'node:path';
import { spawnSync } from 'node:child_process';
import { fileURLToPath } from 'node:url';
import { artifact,artifactDir,root,json,sha,ownedTemp,removeOwned,safeChildEnv,requireRuntimeAdmission } from '../oracle/debug-native-test-records.mjs';
import { wholeSourceManifest } from '../lifetime/debug-native-test-runtime-io.mjs';

export const requests=()=>[
  {jsonrpc:'2.0',id:1,method:'initialize',params:{protocolVersion:'2025-11-25',capabilities:{},clientInfo:{name:'debug-native-public-fixture',version:'1'}}},
  {jsonrpc:'2.0',method:'notifications/initialized'},
  {jsonrpc:'2.0',id:2,method:'tools/list'},
  {jsonrpc:'2.0',id:3,method:'tools/call',params:{name:'debug_hub.get_stats',arguments:{}}},
];
export function assessPublic(frames,exitCode,definitions) {
  const errors=[];const init=frames.find(frame=>frame.id===1)?.result;
  const listed=frames.find(frame=>frame.id===2)?.result;
  const stats=frames.find(frame=>frame.id===3)?.result;
  if(exitCode!==0)errors.push(`expected public process exit 0, observed ${exitCode}`);
  if(JSON.stringify(init)!==JSON.stringify({protocolVersion:'2025-11-25',capabilities:{tools:{}},serverInfo:{name:'debug-hub',version:'0.3.0'}}))errors.push('initialize result must declare debug-hub 0.3.0/tools and negotiated protocol');
  if(JSON.stringify(listed?.tools)!==JSON.stringify(definitions))errors.push('tools/list must return all 14 exact source definitions in order');
  const empty={totalLogs:0,totalTraces:0,errorCount:0,levelCounts:{debug:0,info:0,warn:0,error:0,fatal:0},recentErrors:[]};
  if(JSON.stringify(stats)!==JSON.stringify({content:[{type:'text',text:JSON.stringify(empty)}]}))errors.push('get_stats must traverse actual Store and return exact empty-store content');
  return {passed:errors.length===0,errors};
}
function execute(executable,args,directory,input) {
  const startedAt=new Date().toISOString();
  const run=spawnSync(executable,args,{cwd:directory,env:safeChildEnv(directory),input,encoding:null,timeout:15000,maxBuffer:4*1024*1024,windowsHide:true,shell:false});
  const stdout=run.stdout||Buffer.alloc(0),stderr=run.stderr||Buffer.alloc(0);
  return {command:{executable,args,cwd:directory},startedAt,endedAt:new Date().toISOString(),exitCode:run.status,signal:run.signal,error:run.error?{code:run.error.code,message:run.error.message}:null,
    stdout:stdout.toString('utf8'),stderr:stderr.toString('utf8'),stdoutSha256:sha(stdout),stderrSha256:sha(stderr)};
}
export function observeCurrentRed(binary=path.join(root,'dist/native',process.platform==='win32'?'aios-native.exe':'aios-native')) {
  const manifestPath=path.join(root,'dist/native/capabilities.json');
  const manifestRaw=fs.readFileSync(manifestPath),manifest=JSON.parse(manifestRaw);
  const originalHash=sha(fs.readFileSync(binary));
  const record={schemaVersion:1,kind:'debug-native.public-red-observation.v1',observedAt:new Date().toISOString(),
    activationId:'bd2ec04e-8424-47e6-9b1a-88089cc2d1ce',scenarioCommand:{executable:'node',args:['.aios/planning/go-native/debug-native-test-positive.mjs'],cwd:root},
    binary:{path:binary,sha256:originalHash,manifestPath,manifestSha256:sha(manifestRaw),manifestMatchesBinary:manifest.binarySha256===originalHash,sourceCorrespondence:'NOT_CLAIMED: parent reports console source changed after held build'},
    checker:{path:fileURLToPath(import.meta.url),sha256:sha(fs.readFileSync(fileURLToPath(import.meta.url)))},
    runtimeAcceptance:'NOT_RUN',receiptRef:null,receiptStatus:'AWAITING_PARENT_REAL_RECEIPT',fullServiceFixtures:'NOT_RUN_PARENT_ADMISSION_REQUIRED',runs:[],resources:{sockets:0,services:0,discovery:0},cleanup:{created:false,removed:false}};
  let directory;
  try {
    if(!record.binary.manifestMatchesBinary)throw Error('held binary/manifest mismatch; no process observation authorized');
    directory=ownedTemp();record.cleanup={created:true,path:directory,removed:false};
    const copy=path.join(directory,process.platform==='win32'?'aios-native.exe':'aios-native');fs.copyFileSync(binary,copy);
    if(process.platform!=='win32')fs.chmodSync(copy,0o700);
    record.binary.copySha256=sha(fs.readFileSync(copy));
    if(record.binary.copySha256!==originalHash||sha(fs.readFileSync(binary))!==originalHash)throw Error('native changed during copy');
    const capabilities=execute(copy,['capabilities'],directory,'');record.runs.push(capabilities);
    if(capabilities.error||capabilities.exitCode!==0)throw Error('native capabilities infrastructure failed');
    const actual=JSON.parse(capabilities.stdout);record.capabilities=actual;
    const debugPresent=actual.services?.includes('debug-hub')||actual.commands?.includes('debug-hub');
    if(debugPresent) {
      const admissionPath=path.join(artifactDir,'debug-native-test-runtime-admission.json');
      if(!fs.existsSync(admissionPath)) {
        record.classification='NOT_RUN_DEBUG_PRESENT_REQUIRES_PARENT_SOCKET_ADMISSION';record.checkerExitCode=2;
      } else {
        const sources=wholeSourceManifest();requireRuntimeAdmission(admissionPath,originalHash,sources.sha256);record.sourceManifest=sources;
      }
    }
    if(!debugPresent||record.sourceManifest) {
      const raw=execute(copy,['debug-hub','--port','0'],directory,requests().map(request=>JSON.stringify(request)).join('\n')+'\n');record.runs.push(raw);
      if(raw.error||raw.signal)throw Error('public command infrastructure failure; cannot attribute RED');
      const lines=raw.stdout.split(/\r?\n/u).filter(Boolean);const frames=[];const nonJson=[];
      for(const line of lines){try{frames.push(JSON.parse(line));}catch{nonJson.push(line);}}
      record.frames=frames;record.nonJsonStdout=nonJson;
      const definitions=json(path.join(artifactDir,'debug-native-design-contract.json')).mcpTools;
      record.positiveAssessment=assessPublic(frames,raw.exitCode,definitions);
      record.classification=record.positiveAssessment.passed?'PUBLIC_POSITIVE_OBSERVATION':'PUBLIC_RED_CANDIDATE';
      record.failureReason=debugPresent?'Evaluate the same source-owned positive assertions on admitted actual service. No stub or mocked Go business code.':'Real native capabilities omit debug-hub; actual public command exits without initialize/list/Store responses. No stub or mocked Go business code was used.';
      record.checkerExitCode=record.positiveAssessment.passed?0:1;
      if(debugPresent){record.runtimeAcceptance='MINIMAL_SLICE_ONLY_NOT_FULL';record.sourceUnchanged=wholeSourceManifest().sha256===record.sourceManifest.sha256;if(!record.sourceUnchanged)record.checkerExitCode=2;}
    }
  } catch(error) {
    record.classification='INFRASTRUCTURE_BLOCKED';record.infrastructureError=error.message;record.checkerExitCode=2;
  } finally {
    if(directory)record.cleanup.removed=removeOwned(directory);
    record.binary.originalUnchanged=sha(fs.readFileSync(binary))===originalHash;
    record.binary.manifestUnchanged=sha(fs.readFileSync(manifestPath))===sha(manifestRaw);
    if(!record.cleanup.removed||!record.binary.originalUnchanged||!record.binary.manifestUnchanged)record.checkerExitCode=2;
    const previousPath=path.join(artifactDir,'debug-native-test-red-observation.json');
    if(fs.existsSync(previousPath)) {
      const historyPath=path.join(artifactDir,'debug-native-test-red-history.json');
      const history=fs.existsSync(historyPath)?json(historyPath):[];
      history.push({sha256:sha(fs.readFileSync(previousPath)),record:json(previousPath),reason:'Checker guard extended for future parent-admitted real service; positive assertions unchanged.'});
      artifact('debug-native-test-red-history.json',history);
    }
    artifact('debug-native-test-red-observation.json',record);
  }
  return record;
}
if(process.argv[1]&&path.resolve(process.argv[1])===fileURLToPath(import.meta.url)) {
  const result=observeCurrentRed();
  console.log(JSON.stringify({classification:result.classification,checkerExitCode:result.checkerExitCode,binarySha256:result.binary.sha256,binaryHashPrefix:result.binary.sha256.slice(0,12),rawExitCodes:result.runs.map(run=>run.exitCode),positiveAssessment:result.positiveAssessment,cleanup:result.cleanup,runtimeAcceptance:result.runtimeAcceptance,receiptRef:result.receiptRef}));
  process.exitCode=result.checkerExitCode;
}
