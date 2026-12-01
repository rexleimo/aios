// Permanent destination: tests/public/provider.test.mjs. Uses actual external Rex.
import test from 'node:test';
import fs from 'node:fs';
import path from 'node:path';
import assert from 'node:assert/strict';
import {workspace,json,tree,plan} from './harness.mjs';

function begin(root){
 const view=json(plan(root,'auto-gate','--task','Clarify observable acceptance','--explicit-intent','grill','--json'));
 assert.equal(view.capabilityCommand.capabilityId,'software.requirements.clarify');
 fs.writeFileSync(path.join(root,'acceptance.md'),'The isolated public status command returns an observable JSON result.\n');
 return view.capabilityCommand;
}
function evidence(root,command,token=command.executionToken,kind='acceptance-criteria-recorded'){
 return plan(root,'capability-evidence','--activation',command.activationId,'--command-token',token,'--evidence-kind',kind,'--evidence-ref','file:acceptance.md','--json');
}
test('workflow public stale Command token rejects without authority or plan mutation',t=>{
 const root=workspace(t),command=begin(root),before=tree(root),result=evidence(root,command,'deliberately-stale-token');
 assert.equal(result.status,1);assert.deepEqual(tree(root),before);
});
test('workflow public accepted partial evidence rotates token although more evidence remains',t=>{
 const root=workspace(t),command=begin(root),result=json(evidence(root,command));
 assert.equal(result.kind,'aios.rex-capability-result.v1');assert.equal(result.outcome,'blocked');
 assert.notEqual(result.command.executionToken,command.executionToken);
 assert.equal(result.planEvidence.status,'synced');
 assert.equal(evidence(root,command).status,1,'consumed token must not be reused for projection retry');
});
test('workflow public invalid expected-evidence kind cannot create acceptance',t=>{
 const root=workspace(t),command=begin(root),before=tree(root);
 assert.equal(evidence(root,command,command.executionToken,'not-required-by-current-command').status,1);assert.deepEqual(tree(root),before);
});
test('workflow public plan mirror failure is distinguishable from committed Rex state',t=>{
 const root=workspace(t),command=begin(root),active=JSON.parse(fs.readFileSync(path.join(root,'.aios/planning/active.json')));
 // The auto-gate plan can be unkeyed. Give it a source-supported keyed mirror identity.
 active.workItemId='projection';fs.writeFileSync(path.join(root,'.aios/planning/active.json'),JSON.stringify(active)+'\n');
 fs.mkdirSync(path.join(root,'.aios/planning/plans/projection.json'),{recursive:true});
 const result=json(evidence(root,command));assert.equal(result.planEvidence.status,'failed');
 assert.notEqual(result.command.executionToken,command.executionToken);
 assert.equal(evidence(root,command).status,1,'do not advance twice to repair a plan mirror');
});
