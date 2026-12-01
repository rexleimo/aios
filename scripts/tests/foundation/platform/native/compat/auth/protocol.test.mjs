import test from 'node:test';
import assert from 'node:assert/strict';
import fs from 'node:fs/promises';
import {fixture,safe,inner} from './fixtures/process.mjs';

test('A01/A02: real ServeService preserves frozen initialize/schema/configure while stdin stays open',async t=>{
  const f=await fixture(t),s=f.service(),oracle=JSON.parse(await fs.readFile(new URL('./fixtures/legacy.json',import.meta.url),'utf8'));
  assert.deepEqual((await s.request('initialize',{protocolVersion:'old'})).result,oracle.initialize);
  assert.deepEqual((await s.request('tools/list')).result.tools,oracle.tools);
  safe((await s.tool('browser_configure_credentials',{site:'xiaohongshu'})).result.content[0].text===oracle.configure,'exact frozen inner configure text differs');
  safe(!s.child.stdin.writableEnded,'stdin ended before response barrier');await s.finish();
});

test('A03-A07/A13: validation, legacy errors, ignored frames, UTF16 and unbounded framing',async t=>{
  const f=await fixture(t),s=f.service();s.next=100;
  s.raw('\ninvalid-json\n');s.send({id:1,method:'initialize'});
  await s.until(()=>s.frames.some(f=>f.id===1));safe(s.frames.find(f=>f.id===1).result.protocolVersion==='2025-03-26','omitted jsonrpc rejected');
  s.send({jsonrpc:'2.0',id:2,method:'notifications/initialized'});
  s.send({jsonrpc:'2.0',method:'ping'});await s.until(()=>s.frames.some(f=>f.id===null));safe(s.frames.find(f=>f.id===null).error.message==='Unknown method: ping','source ping/idless policy differs');
  for(const input of [null,[],true,{jsonrpc:3,id:7,method:'tools/list'},{jsonrpc:'2.0',id:true,method:'tools/list'}]){
    const before=s.frames.length;s.send(input);await s.until(()=>s.frames.length>before);safe(s.frames.at(-1).error.code===-32600,'invalid envelope/ID did not fail safely');
  }
  for(const [index,argumentsValue] of [null,[],true,{site:3},{site:'jimeng',account:null}].entries()){
    await t.test(`malformed arguments ${index}`,async()=>{
      const frame=await s.request('tools/call',{name:'browser_login',arguments:argumentsValue});safe(frame.error.code===-32602 && frame.error.message==='Invalid tool arguments','invalid arguments error differs');
    });
  }
  safe((await s.request('unknown-\ud800')).error.message==='Unknown method: unknown-\ud800','unknown method UTF16 lost');
  safe((await s.tool('tool-\ud800',{})).result.content[0].text==='Unknown tool: tool-\ud800','unknown tool UTF16 lost');
  safe((await s.tool('other',{})).result.isError===true,'unknown tool source error differs');
  safe((await s.tool('browser_login',{site:'other'})).result.content[0].text==='Unsupported site: other. Supported: xiaohongshu, jimeng','unsupported site text differs');
  const frame=await s.tool('browser_configure_credentials',{site:'jimeng',account:'\ud800中😀\x7f<>&',ignored:'x'.repeat(4*1024*1024+1)});
  safe(frame.result.content[0].text.includes('\\ud800\\u4e2d\\ud83d\\ude00\\u007f<>&'),'Python inner UTF16 presentation differs');
  const account=inner(await s.tool('browser_configure_credentials',{site:'jimeng',account:''}));safe(account.account==='' && account.message.includes('AIOS_CRED_JIMENG_USERNAME'),'empty-account guidance differs');
  const invalid=Buffer.from([0xe2,0x82,0xff]);
  s.raw(Buffer.concat([Buffer.from('{"id":88,"method":"tools/call","params":{"name":"browser_check_auth","arguments":{"site":"'),invalid,Buffer.from('"}}}\n')]));
  await s.until(()=>s.frames.some(frame=>frame.id===88));safe(s.frames.find(frame=>frame.id===88).result.content[0].text==='Unsupported site: '+invalid.toString('utf8'),'MCP byte decoding differs from Node');
  const frames=await s.finish();safe(!frames.some(f=>f.id===2),'initialized with ID unexpectedly replied');
  const final=f.service();final.raw('{"id":9,"method":"initialize"}');await final.finish();safe(final.frames.length===1,'final unterminated synchronous frame lost');
});

test('A08/A09/A11/A12: canonical cancellation, duplicate suppression, asynchronous controls and EOF cleanup',async t=>{
  const f=await fixture(t),b=await f.browser();
  for(const [id,cancelID] of [['1e0',1],['"\\u0078"','x'],['null',null]]){
    await b.control({hold:true});const s=f.service(b.url);s.next=100;
    s.raw(`{"jsonrpc":"2.0","id":${id},"method":"tools/call","params":{"name":"browser_check_auth","arguments":{"site":"jimeng"}}}\n`);
    await b.waitHeld();
    safe((await s.request('tools/list')).result.tools.length===3,'slow auth blocked unrelated list');
    s.send({jsonrpc:'2.0',method:'notifications/cancelled',params:{requestId:cancelID,reason:'ignored-private-text'}});
    await s.finish();safe(!s.frames.some(frame=>frame.id===cancelID),'cancelled call emitted response');
    await b.control({release:true});const state=await b.state();safe(state.targets===1 && state.sessions===0 && !state.bad,'cancel did not clean owned target');
  }
  await b.control({hold:true});const dup=f.service(b.url);dup.next=100;
  dup.raw('{"id":1e0,"method":"tools/call","params":{"name":"browser_check_auth","arguments":{"site":"jimeng"}}}\n');await b.waitHeld();
  dup.send({id:1,method:'tools/call',params:{name:'browser_check_auth',arguments:{site:'jimeng'}}});
  await dup.until(()=>dup.frames.some(frame=>frame.id===1));safe(dup.frames.find(frame=>frame.id===1).error.code===-32600,'duplicate canonical ID executed');
  await dup.finish();safe(dup.frames.filter(frame=>frame.id===1).length===1,'EOF emitted cancelled duplicate original');await b.control({release:true});
  const state=await b.state();safe(state.targets===1 && state.external && state.sessions===0 && !state.bad,'EOF leaked target or touched user page');await b.close();
});

test('A10/A11: simultaneous IDless calls remain distinct from explicit null; completion wins before later cancel',async t=>{
  const f=await fixture(t),b=await f.browser(),s=f.service(b.url);s.next=100;
  await b.control({hold:true});
  for(const site of ['xiaohongshu','jimeng'])s.send({method:'tools/call',params:{name:'browser_check_auth',arguments:{site}}});
  await b.waitHeld();await b.waitHeld();
  s.send({id:null,method:'tools/call',params:{name:'browser_configure_credentials',arguments:{site:'jimeng',account:'marker'}}});
  await s.until(()=>s.frames.length===1);safe(inner(s.frames[0]).account==='marker','IDless requests collided with explicit null');
  await b.control({release:true});await b.control({release:true});await s.until(()=>s.frames.length===3);
  safe(s.frames.every(frame=>frame.id===null) && new Set(s.frames.filter(frame=>inner(frame).auth_state_class).map(frame=>inner(frame).site)).size===2,'IDless responses lost or cross-cancelled');
  const done=await s.tool('browser_configure_credentials',{site:'jimeng'});
  s.send({method:'notifications/cancelled',params:{requestId:done.id}});
  s.send({id:done.id,method:'tools/call',params:{name:'browser_configure_credentials',arguments:{site:'jimeng'}}});
  await s.until(()=>s.frames.filter(frame=>frame.id===done.id).length===2);await s.finish();
  const state=await b.state();safe(state.targets===1 && state.sessions===0 && !state.bad,'IDless cleanup violated ownership');await b.close();
});

test('A08/C13: numeric1 cancellation leaves string1 operation independently completable',async t=>{
  const f=await fixture(t),b=await f.browser(),s=f.service(b.url);s.next=100;await b.control({hold:true});
  for(const id of [1,'1'])s.send({id,method:'tools/call',params:{name:'browser_check_auth',arguments:{site:'jimeng'}}});
  await b.waitHeld();await b.waitHeld();
  s.send({method:'notifications/cancelled',params:{requestId:1}});
  await s.request('tools/list');
  await b.control({release:true});await b.control({release:true});
  await s.until(()=>s.frames.some(frame=>frame.id==='1'));safe(inner(s.frames.find(frame=>frame.id==='1')).auth_state_class==='authenticated','numeric cancellation crossed into string ID');
  await s.finish();safe(!s.frames.some(frame=>frame.id===1),'cancelled numeric request emitted response');
  const state=await b.state();safe(state.targets===1 && state.sessions===0 && !state.bad,'cross-request cleanup violated ownership');await b.close();
});

test('A12: broken public stdout cancels active work and releases owned target',async t=>{
  const f=await fixture(t),b=await f.browser(),s=f.service(b.url);await b.control({hold:true});
  s.send({id:1,method:'tools/call',params:{name:'browser_check_auth',arguments:{site:'jimeng'}}});await b.waitHeld();
  await s.breakOutput();
  const state=await b.state();safe(state.targets===1 && state.external && state.sessions===0 && !state.bad,'output failure leaked or closed unrelated target');
  await b.control({release:true});await b.close();
});
