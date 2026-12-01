import assert from 'node:assert/strict';
import test from 'node:test';
import { byteUpstream } from '../upstream.mjs';
import { OwnedResources } from '../owners/resources.mjs';
test('CONTROL actual owned loopback bytes preserve framing and close all sockets',async t=>{
  const upstream=await byteUpstream();t.after(()=>upstream.close());
  const chunks=[Uint8Array.of(0xff,0x00),new TextEncoder().encode('data: fixture\r\n\r\n')];
  upstream.script([{status:201,headers:{'content-type':'application/octet-stream'},chunks}]);
  const response=await fetch(upstream.base+'/synthetic?one=1&one=2',{method:'POST',body:'fixture'});
  assert.equal(response.status,201);assert.deepEqual(new Uint8Array(await response.arrayBuffer()),new Uint8Array(Buffer.concat(chunks)));assert.equal(upstream.pending(),0);assert.equal(upstream.calls.length,1);assert.equal(upstream.calls[0].path,'/synthetic?one=1&one=2');assert.equal(upstream.calls[0].body.toString(),'fixture');
});
test('CONTROL cleanup failure cannot become pass and concurrent close shares completion',async()=>{
  const owners=new OwnedResources();let closed=0;owners.own('good',async()=>{closed++;});owners.own('bad',async()=>{throw new Error('synthetic cleanup failure');});
  const first=owners.close();assert.equal(first,owners.close());await assert.rejects(first,AggregateError);assert.equal(closed,1);assert.equal(owners.state.find(item=>item.id==='bad').joined,false);
});
