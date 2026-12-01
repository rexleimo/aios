import assert from 'node:assert/strict';
import test from 'node:test';
import { auditOutcomes,combine,scenario,required } from '../registry.mjs';
test('CONTROL positive all terminal outcomes exactly once',()=>{auditOutcomes([{type:'test:pass',data:{name:'a',details:{type:'test'}}}],['a']);});
test('CONTROL rejects omitted/duplicate/skip/todo/fail/cancelled/unknown outcomes',()=>{
  const pass={type:'test:pass',data:{name:'a',details:{type:'test'}}};
  for(const events of [[],[pass,pass],[{...pass,data:{...pass.data,skip:true}}],[{...pass,data:{...pass.data,todo:true}}],[{type:'test:fail',data:pass.data}],[pass,{type:'test:summary',data:{counts:{failed:0,skipped:0,cancelled:1,todo:0}}}],[{...pass,data:{...pass.data,name:'foreign'}}]])assert.throws(()=>auditOutcomes(events,['a']));
});
test('CONTROL duplicate registration and unknown IDs cannot inflate500',()=>{
  assert.equal(required.size,500);const example=scenario('PUB-dry-run-json',async()=>{});assert.throws(()=>combine([[example],[example]]));assert.throws(()=>scenario('NOT-A-FROZEN-ID',async()=>{}));
});
