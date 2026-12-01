import assert from 'node:assert/strict';
import fs from 'node:fs';
import path from 'node:path';
import { draftRoot } from '../../support/bindings.mjs';
const domains = ['public','wire','routing','boundaries','lifetime','retry','compatibility'];
export const inventory = domains.flatMap(domain => JSON.parse(fs.readFileSync(path.join(draftRoot,domain,'inventory.json'))).cases);
export const required = new Map(inventory.map(item => [item.id,item]));
assert.equal(inventory.length,500);assert.equal(required.size,500);
export function scenario(id, execute, notes = {}) {
  assert(required.has(id),'Unknown frozen ID: '+id);assert.equal(typeof execute,'function');
  return {id,execute,body:'EXECUTABLE_SCENARIO_DRAFT',execution:'NOT_RUN_NATIVE_ADMISSION_FORBIDDEN',...notes};
}
export function combine(groups) {
  const all=groups.flat(), seen=new Set();
  for(const item of all){assert(!seen.has(item.id),'Duplicate runnable ID: '+item.id);seen.add(item.id);}
  return all;
}
export function auditOutcomes(events, ids) {
  const expected=new Set(ids), seen=new Set();
  for(const event of events){
    if(!['test:pass','test:fail'].includes(event.type))continue;
    if(event.data.details?.type==='suite')continue;
    assert(expected.has(event.data.name),'Unexpected test outcome: '+event.data.name);
    assert(!seen.has(event.data.name),'Duplicate test outcome');seen.add(event.data.name);
    assert.equal(event.type,'test:pass');assert(!event.data.skip&&!event.data.todo);
    assert(!event.data.details?.error&&!event.data.details?.cancelled);
  }
  assert.deepEqual([...seen].sort(),[...expected].sort(),'Omitted/skip/cancelled case');
  for(const event of events.filter(item=>item.type==='test:summary')){
    assert.equal(event.data.counts.failed,0);assert.equal(event.data.counts.skipped,0);assert.equal(event.data.counts.cancelled,0);assert.equal(event.data.counts.todo,0);
  }
}
