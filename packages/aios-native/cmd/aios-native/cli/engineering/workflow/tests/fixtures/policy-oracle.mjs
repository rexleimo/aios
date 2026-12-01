// Permanent destination: tests/fixtures/policy-oracle.mjs. Source-vector generator only.
import fs from 'node:fs';
import path from 'node:path';
import crypto from 'node:crypto';
import assert from 'node:assert/strict';
import { pathToFileURL } from 'node:url';

const chunks=[];for await(const chunk of process.stdin)chunks.push(Buffer.from(chunk));
const input=JSON.parse(Buffer.concat(chunks).toString('utf8'));
assert(path.isAbsolute(input.sourceRoot)&&path.isAbsolute(input.ownedRoot));
const copiedRoot=path.join(input.ownedRoot,'policy-source-copy');fs.mkdirSync(copiedRoot,{recursive:true});
const copied=new Map();
function copy(relative){
 if(copied.has(relative))return;
 const absolute=path.resolve(input.sourceRoot,relative);assert(absolute.startsWith(input.sourceRoot+path.sep));
 const raw=fs.readFileSync(absolute),text=raw.toString('utf8');
 copied.set(relative,{path:relative,sha256:crypto.createHash('sha256').update(raw).digest('hex'),bytes:raw.length});
 const destination=path.join(copiedRoot,relative);fs.mkdirSync(path.dirname(destination),{recursive:true});fs.writeFileSync(destination,raw);
 if(!/\.(?:mjs|js)$/.test(relative))return;
 for(const match of text.matchAll(/(?:\bfrom\s*|\bimport\s*\(\s*)['"]([.]{1,2}\/[^'"\r\n]+)['"]/g)){
  const target=path.resolve(input.sourceRoot,path.dirname(relative),match[1]);
  assert(target.startsWith(input.sourceRoot+path.sep));
  const file=[target,target+'.mjs',path.join(target,'index.mjs')].find(file=>fs.existsSync(file)&&fs.statSync(file).isFile());
  assert(file,'ORACLE_PREREQUISITE: unresolved actual relative source '+match[1]);copy(path.relative(input.sourceRoot,file).replaceAll('\\','/'));
 }
}
const policyPath='scripts/lib/foundation/planning/contract/workflow-policy.mjs',adapterPath='scripts/lib/execution/workflows/adapters/rex-harness-adapter.mjs',runtimePath='scripts/lib/execution/workflows/adapters/rex-capability-runtime.mjs';
copy(policyPath);copy(adapterPath);copy(runtimePath);
const policy=await import(pathToFileURL(path.join(copiedRoot,policyPath)).href);
const adapter=await import(pathToFileURL(path.join(copiedRoot,adapterPath)).href);
const runtime=await import(pathToFileURL(path.join(copiedRoot,runtimePath)).href);
const active={schemaVersion:3,title:'Existing item',objective:'Keep identity',status:'active',workItemId:'existing',relativePath:'docs/plans/existing.md',client:'opencode',sessionId:'same',route:'implement',tasks:[],evidence:[]};
const cases=[
 {id:'POL-empty',message:'',explicitIntent:'read-only'},
 {id:'POL-direct',message:'Inspect the recorded state',explicitIntent:'read-only'},
 {id:'POL-noop',message:'A declared noop',explicitIntent:'noop'},
 {id:'POL-ack-same',message:'ok',explicitIntent:'ack',activePlan:active,client:'opencode',sessionId:'same'},
 {id:'POL-ack-other',message:'ok',explicitIntent:'ack',activePlan:active,client:'opencode',sessionId:'different'},
 {id:'POL-resume',message:'resume',explicitIntent:'resume',activePlan:active},
 {id:'POL-resume-tail-new',message:'resume implement a separate objective',explicitIntent:'read-only',activePlan:active},
 {id:'POL-plan',message:'A declared plan',explicitIntent:'plan',needsRex:true},
 {id:'POL-implement',message:'A declared implementation',explicitIntent:'implement',needsRex:true},
 {id:'POL-strict',message:'A declared implementation',explicitIntent:'implement',policyMode:'strict',needsRex:true},
 {id:'POL-reuse',message:'A declared plan',explicitIntent:'plan',activePlan:active,needsRex:true},
 {id:'POL-new-item',message:'A declared plan',explicitIntent:'plan',activePlan:active,newWorkItem:true,needsRex:true},
 {id:'POL-different-id',message:'A declared plan',explicitIntent:'plan',activePlan:active,workItemId:'different',needsRex:true},
 {id:'POL-observations',message:'Resolve an explicit design decision',explicitIntent:'implement',observations:[{kind:'design.decision-blocked',evidenceRefs:['artifact:policy-fixture-decision']}],needsRex:true},
 {id:'POL-unknown-intent',message:'Unknown declaration',explicitIntent:'unsupported-intent',needsRex:true},
 {id:'POL-object-intent',message:'Inspect declared state',explicitIntent:{kind:'read-only'}},
 {id:'POL-ack-cn',message:'好',explicitIntent:'ack',activePlan:active,client:'opencode',sessionId:'same'},
 {id:'POL-resume-cn-tail',message:'继续实现另一个目标',explicitIntent:'read-only',activePlan:active},
 {id:'POL-terminal-resume',message:'resume',explicitIntent:'resume',activePlan:{...active,status:'done'}},
 {id:'POL-no-free-text-guess',message:'Explain documentation and inspect state',needsRex:true},
];
const optional=(value,present=true)=>({Present:present,Null:value===null,Value:value});
const vectors=cases.map(item=>{
 const {id,needsRex,...request}=item;
 let evaluation=null,expected=null,error='';
 try{
  if(needsRex)evaluation=adapter.evaluateAiosSoftwareRequest({message:request.message,explicitIntent:request.explicitIntent,observations:request.observations,completedCapabilities:request.completedCapabilities});
  expected=policy.evaluateWorkflowPolicy(request);
 }catch(problem){error=problem.message;}
 return {id,sourceInput:request,input:{Turn:{Message:request.message,ExplicitIntent:optional(request.explicitIntent,request.explicitIntent!==undefined),Observations:optional(request.observations??null,request.observations!==undefined),CompletedCapabilities:optional(request.completedCapabilities??null,request.completedCapabilities!==undefined),Client:request.client??'',SessionID:request.sessionId??'',PolicyMode:request.policyMode??'adaptive',WorkItem:optional(request.workItemId??null,request.workItemId!==undefined),NewWorkItem:request.newWorkItem??false},Plan:{State:request.activePlan?1:0,Raw:optional(request.activePlan??null,Boolean(request.activePlan)),LegacyView:optional(request.activePlan??null,Boolean(request.activePlan))},RexEvaluation:optional(evaluation,Boolean(evaluation))},expected,error,oracle:'actual copied source policy + actual public Rex-backed adapter, no local semantic imitation'};
});
const envelope={schemaVersion:1,activationId:'parser-fixture',evidence:[{kind:'test-scope-contract-recorded',refs:['artifact:protocol']}]};
const envelopeOptions={activationId:'parser-fixture',capabilityId:'software.testing.design'};
const prefix='AIOS_REX_EVIDENCE=',encode=value=>prefix+JSON.stringify(value);
const parserCases=[],skill=(id,value,reject=false)=>parserCases.push({id,protocol:'skill',output:typeof value==='string'?value:encode(value),options:envelopeOptions,reject});
skill('SK-missing-envelope','Natural language says done.');skill('SK-valid',envelope);
skill('SK-multiple',encode(envelope)+'\n'+encode(envelope),true);skill('SK-empty',prefix,true);
skill('SK-invalid-json',prefix+'{bad',true);skill('SK-array',[],true);
skill('SK-schema',{...envelope,schemaVersion:2},true);skill('SK-unknown-field',{...envelope,accepted:true},true);
skill('SK-no-activation',{...envelope,activationId:''},true);skill('SK-other-activation',{...envelope,activationId:'other'},true);
skill('SK-empty-evidence',{...envelope,evidence:[]},true);
skill('SK-64-items',{...envelope,evidence:Array.from({length:64},()=>envelope.evidence[0])});
skill('SK-65-items',{...envelope,evidence:Array.from({length:65},()=>envelope.evidence[0])},true);
const refs=n=>({...envelope,evidence:[{...envelope.evidence[0],refs:Array.from({length:n},(_,i)=>'artifact:ref'+i)}]});
skill('SK-32-refs',refs(32));skill('SK-33-refs',refs(33),true);
skill('SK-unknown-item',{...envelope,evidence:[{...envelope.evidence[0],accepted:true}]},true);
skill('SK-no-kind',{...envelope,evidence:[{refs:['artifact:ref']}]},true);
skill('SK-placeholder-ref',{...envelope,evidence:[{kind:'x',refs:['artifact:placeholder']}]},true);
skill('SK-unprefixed-ref',{...envelope,evidence:[{kind:'x',refs:['plain-file']}]},true);
skill('SK-empty-refs',{...envelope,evidence:[{kind:'x',refs:[]}]},true);
skill('SK-wrong-artifact-capability',{...envelope,planningArtifact:{}},true);
skill('SK-invalid-requirements',{...envelope,requirementsDecision:{}},true);
const payloadLength=JSON.stringify(envelope).length;
for(const length of [65536,65537]){
 const value={...envelope,evidence:[{...envelope.evidence[0],refs:['artifact:protocol'+'x'.repeat(length-payloadLength)]}]};
 assert.equal(JSON.stringify(value).length,length);skill('SK-payload-'+length,value,length>65536);
}
skill('SK-utf16-ref',{...envelope,evidence:[{kind:'x',refs:['artifact:😀\ud800']}]});
const handoff={schemaVersion:1,agentId:'parser-agent',role:'reviewer',status:'pass',findings:['Observed fixture scope'],blockers:[],evidenceRefs:['artifact:protocol'],filesReviewed:['source.go'],recommendedNextSteps:[]};
const agentOptions={command:{provider:{kind:'agent',id:'parser-agent',role:'reviewer'}}};
const agent=(id,value,reject=false,options=agentOptions)=>parserCases.push({id,protocol:'agent',output:typeof value==='string'?value:JSON.stringify(value),options,reject});
agent('AG-pass',handoff);
for(const status of ['blocked','needs-input','fail'])agent('AG-'+status,{...handoff,status,findings:[],filesReviewed:[],blockers:['Recorded blocker']});
agent('AG-invalid-json','{bad',true);agent('AG-array',[],true);agent('AG-unknown-field',{...handoff,accepted:true},true);
const {role:omittedRole,...missingRole}=handoff;agent('AG-missing-role',missingRole,true);
agent('AG-schema',{...handoff,schemaVersion:2},true);agent('AG-wrong-agent',{...handoff,agentId:'other'},true);
agent('AG-wrong-role',{...handoff,role:'builder'},true);agent('AG-unknown-status',{...handoff,status:'complete'},true);
agent('AG-pass-empty-findings',{...handoff,findings:[]},true);agent('AG-pass-empty-files',{...handoff,filesReviewed:[]},true);
agent('AG-empty-refs',{...handoff,evidenceRefs:[]},true);agent('AG-non-string-ref',{...handoff,evidenceRefs:[7]},true);
agent('AG-pass-blockers',{...handoff,blockers:['Blocking issue']},true);agent('AG-fail-no-blockers',{...handoff,status:'fail'},true);
agent('AG-placeholder',{...handoff,evidenceRefs:['artifact:placeholder']},true);
agent('AG-skill-kind',handoff,true,{command:{provider:{kind:'skill',id:'parser-agent',role:'reviewer'}}});
const providerVectors=parserCases.map(({reject,...row})=>{
 let expected=null,error='';try{expected=row.protocol==='skill'?runtime.parseCapabilityEvidenceEnvelope(row.output,row.options):runtime.parseAgentProviderHandoff(row.output,row.options);}catch(problem){error=problem.message;}
 assert.equal(Boolean(error),reject,row.id+' source result differs from declared parser case');
 return {...row,expected,error,oracle:'actual copied source parser only; synthetic identity is not an issued Command or acceptance',nativeSeam:'real Host.Ingest fixture must supply an actual current Command and compare authority/projection effects'};
});
console.log(JSON.stringify({schemaVersion:1,kind:'aios.workflow.policy-source-vectors.v1',vectors,providerVectors,copiedSources:[...copied.values()],sharedPlanOrWorkflowCreated:false,receiptCaptured:false,goExecuted:false}));
