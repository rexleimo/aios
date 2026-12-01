// Permanent destination: tests/public/plan-read.test.mjs. Not executed as a draft.
import test from 'node:test';
import fs from 'node:fs';
import path from 'node:path';
import assert from 'node:assert/strict';
import {workspace,invoke,json,seed,tree,legacyPlan,start,plan} from './harness.mjs';

test('workflow public empty status: Go main returns null and writes nothing',t=>{
 const root=workspace(t),before=tree(root);
 const result=invoke(root,['plan','status','--json'],{env:{PATH:''}});
 assert.deepEqual(json(result),{active:null});assert.equal(result.stderr,'');assert.deepEqual(tree(root),before);
});
test('workflow public corrupted read retains null without repair',t=>{
 const root=workspace(t);seed(root,'{invalid-json');const before=tree(root);
 assert.deepEqual(json(plan(root,'status','--json')),{active:null});assert.deepEqual(tree(root),before);
});
test('workflow public unreadable-as-file directory retains null behavior',t=>{
 const root=workspace(t);fs.mkdirSync(path.join(root,'.aios/planning/active.json'),{recursive:true});const before=tree(root);
 assert.deepEqual(json(plan(root,'status','--json')),{active:null});assert.deepEqual(tree(root),before);
});
for(const version of [1,2,3,7])test('workflow public schema '+version+' read preserves source semantics',t=>{
 const root=workspace(t);seed(root,legacyPlan(version));const before=tree(root),view=json(plan(root,'status','--json'));
 assert.equal(view.schemaVersion,version===1?3:version);
 if(version>=2)assert.deepEqual(view.retained,legacyPlan(version).retained);
 assert.deepEqual(tree(root),before,'read must not upgrade canonical bytes');
});
test('workflow public status refuses write flags without changing state',t=>{
 const root=workspace(t);seed(root,legacyPlan(2));const before=tree(root),result=plan(root,'status','--status','done','--json');
 assert.equal(result.status,1);assert.match(result.stderr,/plan status is read-only/);assert.deepEqual(tree(root),before);
});
test('workflow public show/review and gate/check-done aliases preserve distinct results',t=>{
 const root=workspace(t);start(root);const before=tree(root);
 assert.deepEqual(json(plan(root,'show','--json')),json(plan(root,'review','--json')));
 assert.deepEqual(json(plan(root,'gate','--json'),1),json(plan(root,'check-done','--json'),1));
 assert.deepEqual(tree(root),before);
});
test('workflow public HTML review writes only the source-derived review artifact',t=>{
 const root=workspace(t);start(root);const before=tree(root);const result=plan(root,'show','--html');
 assert.equal(result.status,0);assert(fs.existsSync(path.join(root,'.aios/planning/review.html')));
 const after=tree(root);delete after['.aios/planning/review.html'];assert.deepEqual(after,before);
});
test('workflow public unknown flags and unknown subcommands cannot silently become status',t=>{
 const root=workspace(t),before=tree(root);
 for(const args of [['status','--not-a-plan-flag'],['unrecognized-command','--json']]){
  const result=plan(root,...args);assert.notEqual(result.status,0);assert.deepEqual(tree(root),before);
 }
});
test('workflow public explicit direct evaluation is read only without external runtime',t=>{
 const root=workspace(t),before=tree(root);
 const result=invoke(root,['plan','auto-gate','--explicit-intent','read-only','--task','Inspect public state','--json'],{env:{PATH:''}}),view=json(result);
 assert.equal(view.decision.disposition,'direct');assert.equal(view.decision.persistence,'none');assert.deepEqual(tree(root),before);
});
