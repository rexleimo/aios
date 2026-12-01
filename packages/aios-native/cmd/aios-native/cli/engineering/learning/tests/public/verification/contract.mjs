import assert from 'node:assert/strict';
import path from 'node:path';

export const steps=Object.freeze([
  Object.freeze(['status','--json']),Object.freeze(['disable','typesafe','--json']),Object.freeze(['status','--json']),
  Object.freeze(['ask','--state','@state.txt','--questions','@questions.json','--json']),
]);
export const expectedExits=Object.freeze([0,0,0,3]);
export const defaults=Object.freeze({enabled:false,model:'jev-latest',actFloor:.8,confirmFloor:.5,maxCallsPerSession:20,maxInputChars:20000,timeoutMs:10000,onJudgmentError:'hold'});
export const vendor=Object.freeze({vendor:'typesafe',displayName:'TypeSafe System One (Jev)',enabled:false,credentialEnvVar:'TYPESAFE_API_KEY',credentialPresent:false,model:'jev-latest',actFloor:.8,confirmFloor:.5,maxCallsPerSession:20,maxInputChars:20000});
export const configBytes=()=>Buffer.from(JSON.stringify({schemaVersion:1,vendors:{typesafe:defaults}},null,2)+'\n');
export function expected(index,cwd){const p=path.join(cwd,'config','judgment.json');
  if(index===0||index===2)return {ok:true,path:p,exists:index===2,warnings:[],vendors:[vendor]};
  if(index===1)return {ok:true,report:{vendor:'typesafe',enabled:false,path:p,credentialEnvVar:'TYPESAFE_API_KEY',credentialPresent:false,config:defaults,probe:null}};
  if(index===3)return {ok:false,disabled:true,result:{ok:false,reason:'judgment-disabled',message:`judgment is disabled for "typesafe" (config: ${p})`}};
  throw Error('closed scenario index');
}
export function assess(index,run,snapshot,cwd){
  if(!run.joined||run.infrastructureError||run.timedOut||run.signal)return {exitCode:2,classification:'INFRASTRUCTURE_PROCESS',index};
  try{assert.equal(run.exitCode,expectedExits[index],'public exit');assert.equal(run.stderrBase64,'','public stderr');
    const out=Buffer.from(run.stdoutBase64,'base64'),text=out.toString('utf8');assert.ok(Buffer.from(text).equals(out),'stdout UTF8');
    assert.equal(text,JSON.stringify(expected(index,cwd),null,2)+'\n','exact public JSON formatting/order/newline');
    assert.deepEqual(JSON.parse(text),expected(index,cwd),'public payload');
    if(index===0)assert.equal(snapshot.exists,false,'status must not create config');
    else{assert.equal(snapshot.exists,true,'config must persist');assert.equal(snapshot.base64,configBytes().toString('base64'),'exact config bytes/order/no ask mutation');}
    return {exitCode:0,classification:'PUBLIC_STEP_PASS',index};
  }catch(e){return {exitCode:1,classification:'PUBLIC_BEHAVIOR_FAILURE',index,message:e.message};}
}
export function assessCapabilities(run,manifest){if(!run.joined||run.infrastructureError||run.timedOut||run.signal)return {exitCode:2,classification:'INFRASTRUCTURE_CAPABILITIES'};
  try{assert.equal(run.exitCode,0);assert.equal(run.stderrBase64,'');const value=JSON.parse(Buffer.from(run.stdoutBase64,'base64').toString());
    for(const key of ['schemaVersion','runtime','commands','services'])assert.deepEqual(value[key],manifest[key]);return {exitCode:0,classification:'CAPABILITIES_MATCH'};
  }catch(e){return {exitCode:2,classification:'INFRASTRUCTURE_BINARY_MANIFEST_DISAGREEMENT',message:e.message};}}
