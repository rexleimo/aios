import assert from 'node:assert/strict';
export const publicName='PUB-dry-run-json: actual native gateway public option rejection precedes all side effects';
export function publicOutcome(result,trace,workspace){
  assert.equal(result.spawnError,null,'Infrastructure: runner launch');assert.equal(result.timedOut,false,'Infrastructure: runner timeout');assert.equal(result.joined,true);
  assert.equal(trace.length,1,'Exactly one actual public invocation required');const actual=trace[0];
  assert(actual.joined&&!actual.timedOut&&!actual.spawnError,'Infrastructure: public child failed to join');assert.equal(actual.signal,null);
  if(result.exitCode===0){
    assert.equal(actual.exitCode,1);assert.equal(actual.stderr,'');assert.deepEqual(workspace,[]);
    assert.deepEqual(JSON.parse(actual.stdout),{exitCode:1,ok:false,dryRun:true,error:'unsupported_dry_run',message:'--dry-run is supported only for connect; no action was taken.'});
    return {result:'GREEN',reason:'Exact positive public JSON and no-write assertions passed'};
  }
  if(actual.exitCode===1&&actual.stdout===''&&actual.stderr.trim()==='Native CLI command not implemented: model-router'&&workspace.length===0)return {result:'RED',reason:'Actual public model-router operation absent; exact unsupported_dry_run JSON not produced'};
  return {result:'BEHAVIOR_FAILURE_UNCLASSIFIED',reason:'Observed public mismatch needs parent review; not automatically an accepted RED'};
}
