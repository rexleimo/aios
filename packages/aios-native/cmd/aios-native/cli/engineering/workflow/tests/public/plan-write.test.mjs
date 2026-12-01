// Permanent destination: tests/public/plan-write.test.mjs. Parent admission required.
import test from 'node:test';
import fs from 'node:fs';
import path from 'node:path';
import assert from 'node:assert/strict';
import {workspace,json,seed,tree,legacyPlan,start,plan} from './harness.mjs';

test('workflow public keyed identity reuses one ledger across changed objective text',t=>{
 const root=workspace(t),first=start(root,'Scope One');
 json(plan(root,'add-evidence','--kind','note','--value','Observable local note','--json'));
 const second=json(plan(root,'start','--title','Different objective wording','--work-item','scope-one','--json'));
 assert.equal(second.relativePath,first.relativePath);assert.equal(second.workItemId,'scope-one');
 assert.deepEqual(second.ledger,{created:false,recovered:false});assert.equal(second.evidence.length,1);
 assert.equal(fs.readdirSync(path.join(root,'docs/plans')).length,1);
 assert.deepEqual(JSON.parse(fs.readFileSync(path.join(root,'.aios/planning/active.json'))),JSON.parse(fs.readFileSync(path.join(root,'.aios/planning/plans/scope-one.json'))));
});
test('workflow public blank and unsafe declared ids reject before any plan write',t=>{
 const root=workspace(t),before=tree(root);
 for(const id of ['','../other','a/b']){const result=plan(root,'start','--title','Refuse invalid identity','--work-item',id,'--json');assert.equal(result.status,1);assert.deepEqual(tree(root),before);}
});
test('workflow public corrupt keyed mirror re-adopts the original document and scaffold',t=>{
 const root=workspace(t),first=start(root);
 fs.writeFileSync(path.join(root,'.aios/planning/plans/public-scope.json'),'{broken-keyed');
 const recovered=start(root);assert.equal(recovered.relativePath,first.relativePath);
 assert.deepEqual(recovered.ledger,{created:false,recovered:true});assert.equal(recovered.evidence.length,0);
 assert.equal(fs.readdirSync(path.join(root,'docs/plans')).length,1);
});
for(const version of [2,3,7])test('workflow public schema '+version+' explicit write upgrades without losing retained fields',t=>{
 const root=workspace(t);seed(root,legacyPlan(version));const state=json(plan(root,'set-status','--status','approved','--json'));
 assert.equal(state.schemaVersion,Math.max(3,version));assert.deepEqual(state.retained,legacyPlan(version).retained);
 assert.deepEqual(state.tasks[0].targets,[]);assert.deepEqual(state.tasks[0].contextRequirements,[]);
});
test('workflow public second mirror failure preserves active write and removes reserved Markdown',t=>{
 const root=workspace(t);fs.mkdirSync(path.join(root,'.aios/planning/plans/mirror.json'),{recursive:true});
 const result=plan(root,'start','--title','Mirror failure','--work-item','mirror','--json');assert.equal(result.status,1);
 assert(fs.existsSync(path.join(root,'.aios/planning/active.json')));
 assert.equal(fs.readdirSync(path.join(root,'docs/plans')).length,0);
 assert(fs.statSync(path.join(root,'.aios/planning/plans/mirror.json')).isDirectory());
});
test('workflow public force done is bookkeeping and creates no Rex acceptance',t=>{
 const root=workspace(t);start(root);
 assert.equal(plan(root,'set-status','--status','done','--json').status,1);
 const forced=json(plan(root,'set-status','--status','done','--force','--json'));assert.equal(forced.status,'done');
 assert.equal(fs.existsSync(path.join(root,'.rex-harness')),false);
});
test('workflow public conflicting automatic work-item declarations reject before persistence',t=>{
 const root=workspace(t),before=tree(root);
 const result=plan(root,'auto-gate','--task','Create declared work','--explicit-intent','plan','--work-item','one','--new-work-item','--json');
 assert.equal(result.status,1);assert.match(result.stderr,/cannot combine/);assert.deepEqual(tree(root),before);
});
test('workflow public planned dry-run and alias do not create a ledger or activation',t=>{
 const root=workspace(t),before=tree(root);
 for(const name of ['auto-gate','always-on']){const view=json(plan(root,name,'--task','Plan the declared work','--explicit-intent','plan','--dry-run','--json'));assert.equal(view.decision.disposition,'planned');assert.deepEqual(tree(root),before);}
});
test('workflow public corrupt active state retains automatic source creation behavior',t=>{
 const root=workspace(t);seed(root,'{broken-active');
 const view=json(plan(root,'auto-gate','--task','Create the declared plan','--explicit-intent','plan','--json'));
 assert.equal(view.created,true);assert(view.plan?.relativePath);assert(fs.existsSync(path.join(root,view.plan.relativePath)));
 assert.equal(view.plan.schemaVersion,3,'do not introduce a new corruption-rejection gate');
});
