import assert from 'node:assert/strict';
import test from 'node:test';
import { root,sha } from '../../support/bindings.mjs';
import { validateBuild } from './artifact.mjs';
import { publicOutcome } from './outcome.mjs';
import { verifyRelocation } from './history.mjs';
const payload={exitCode:1,ok:false,dryRun:true,error:'unsupported_dry_run',message:'--dry-run is supported only for connect; no action was taken.'};
const runner={exitCode:0,spawnError:null,timedOut:false,joined:true};
const child={exitCode:1,stdout:JSON.stringify(payload),stderr:'',signal:null,joined:true,timedOut:false,spawnError:null};
test('CONTROL permanent checker accepts only exact positive public slice',()=>assert.equal(publicOutcome(runner,[child],[]).result,'GREEN'));
test('CONTROL permanent checker rejects spoofed success, writes, extra trace and infra',()=>{
  for(const row of [{...child,stdout:'{}'},{...child,exitCode:0},{...child,stderr:'unexpected'},{...child,joined:false},{...child,timedOut:true},{...child,signal:'SIGTERM'}])assert.throws(()=>publicOutcome(runner,[row],[]));
  assert.throws(()=>publicOutcome(runner,[child],['state']));assert.throws(()=>publicOutcome(runner,[child,child],[]));assert.throws(()=>publicOutcome({...runner,timedOut:true},[child],[]));assert.throws(()=>publicOutcome({...runner,spawnError:{code:'ENOENT'}},[],[]));
});
test('CONTROL known missing public operation differs from compiler/runner failure',()=>{
  const missing={...child,stdout:'',stderr:'Native CLI command not implemented: model-router\n'};
  assert.equal(publicOutcome({...runner,exitCode:1},[missing],[]).result,'RED');
  assert.equal(publicOutcome({...runner,exitCode:1},[{...missing,stderr:'compiler failed'}],[]).result,'BEHAVIOR_FAILURE_UNCLASSIFIED');
});
function fixture(){
  const inputs=['go.mod','go.sum','cmd/aios-native/main.go','cmd/aios-native/commands.go','cmd/aios-native/console_windows.go','cmd/aios-native/cli/dispatch.go'].map(file=>({path:'packages/aios-native/'+file,sha256:sha('fixture-only')}));
  const proof={drift:[],env:{GOTOOLCHAIN:'go1.25.0',CGO_ENABLED:'0',GOWORK:'off'},verificationEnvironment:{GOVERSION:'go1.25.0',GOHOSTOS:'windows',GOHOSTARCH:'amd64'},records:[{args:['version'],exitCode:0,stdout:'go version go1.25.0 windows/amd64'},{args:['packages/aios-native/build.mjs'],cwd:root,exitCode:0}],inputs,inputScope:'Actual Go list -deps synthetic control only'};
  return {proof,pointer:{...structuredClone(proof),proof:'native-go125-build-20261128000100-123456789abc.json'}};
}
test('CONTROL build admission accepts coherent synthetic proof bytes only',()=>{const {pointer,proof}=fixture();validateBuild(pointer,proof,()=>Buffer.from('fixture-only'));});
test('CONTROL build admission rejects stale closure, compiler failure, duplicate/omitted roots and pointer drift',()=>{
  for(const mutate of [proof=>{proof.drift=['changed'];},proof=>{proof.records[1].exitCode=1;},proof=>{proof.inputs[0].sha256=sha('stale');},proof=>{proof.inputs.pop();},proof=>{proof.inputs.push(proof.inputs[0]);},proof=>{proof.verificationEnvironment.GOVERSION='go1.24.13';}]){
    const {proof}=fixture();mutate(proof);const pointer={...structuredClone(proof),proof:'native-go125-build-20261128000100-123456789abc.json'};assert.throws(()=>validateBuild(pointer,proof,()=>Buffer.from('fixture-only')));
  }
  const {pointer,proof}=fixture();pointer.env.CGO_ENABLED='1';assert.throws(()=>validateBuild(pointer,proof,()=>Buffer.from('fixture-only')));
});
test('CONTROL historical path rebase preserves every assertion byte',()=>{
  const original=Buffer.from("import { binary } from '../mcp-client.mjs';\nassert.equal(actual,expected);\n"),row={sha256:sha(original)};
  const current=Buffer.from(original.toString().replace("from '../mcp-client.mjs'","from '../../mcp-client.mjs'"));verifyRelocation(row,original,current);
  assert.throws(()=>verifyRelocation(row,original,Buffer.from(current.toString().replace('assert.equal(actual,expected)','assert.ok(actual)'))));
});
