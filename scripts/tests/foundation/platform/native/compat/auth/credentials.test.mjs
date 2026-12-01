import test from 'node:test';
import {fixture,key,secret,safe,inner} from './fixtures/process.mjs';

test('B: five real CLI verbs change owned synthetic Keychain state and preserve exact output',async t=>{
  const f=await fixture(t),password=secret('synthetic-password-中文-"\\<>&');
  let r=await f.cli(['set-username','xiaohongshu','用户<>&','ignored']);safe(r.code===0 && r.stdout==='ok\n','set-username failed');
  r=await f.cli(['set','xiaohongshu','default',password]);safe(r.code===0 && r.stdout==='ok\n','set failed');
  r=await f.cli(['get','xiaohongshu']);safe(r.code===0 && r.stdout===password+'\n','get state/output differs');
  const replacement=secret('\ufeff  replacement-canary  \ufeff');
  r=await f.cli(['set','xiaohongshu','default',replacement]);safe(r.code===0,'existing credential replacement failed');
  r=await f.cli(['get','xiaohongshu','default','ignored']);safe(r.code===0 && r.stdout==='replacement-canary\n','Python strip plus CLI JS trim differs');
  r=await f.cli(['list']);safe(r.code===0 && r.stdout==='[\n  {\n    "site": "xiaohongshu",\n    "account": "default",\n    "username": "用户<>&",\n    "has_password": true\n  }\n]\n','list exact JSON differs');
  r=await f.cli(['delete','xiaohongshu']);safe(r.code===0 && r.stdout==='deleted\n','delete failed');
  r=await f.cli(['get','xiaohongshu']);safe(r.code===1 && r.stdout==='','missing get false success');
  r=await f.cli(['list']);safe(r.code===0 && JSON.parse(r.stdout)[0].has_password===false,'username-only entry lost');
  r=await f.cli(['delete','xiaohongshu']);safe(r.code===0,'missing delete must succeed');
  for(const account of ['', ' spaced ', 'custom']){
    r=await f.cli(['set','jimeng',account,password,'ignored']);safe(r.code===0,'exact-label set failed');
    r=await f.cli(['get','jimeng',account]);safe(r.code===0 && r.stdout===password+'\n','account defaulted or trimmed');
  }
  r=await f.cli(['list']);safe(r.code===0 && JSON.parse(r.stdout).length===1,'list included nondefault account');
  r=await f.cli(['set','jimeng','default',password]);safe(r.code===0,'default password-only entry failed');
  r=await f.cli(['list']);const list=JSON.parse(r.stdout);safe(r.code===0 && list.length===2 && list[0].site==='xiaohongshu' && list[1].site==='jimeng' && list[1].username==='(not set)','list source order/password-only presentation differs');
});

test('B: error/status containment and source usage are truthful',async t=>{
  const f=await fixture(t);
  for(const args of [[],['other'],['set'],['get'],['delete'],['set-username']]){
    const r=await f.cli(args);safe(r.code===1 && r.stdout==='' && r.stderr.startsWith('error: '),'usage false success');
  }
  for(const fail of ['denied','add-generic-password','delete-generic-password','jimeng','invalid']){
    await f.state({[key('xiaohongshu','default','password')]:secret('private-fixture-secret')},fail);
    const args=fail==='jimeng'?['list']:fail==='invalid'?['get','xiaohongshu']:['set','xiaohongshu','default','replacement'];
    const r=await f.cli(args);safe(r.code===1 && r.stdout==='' && !r.stderr.includes('private-fixture-secret') && !r.stderr.includes('fixture-private-payload'),'operation leaked or reported success');
  }
});

test('B: actual production Windows/Linux store remains unavailable; constructor success is synthetic',async t=>{
  const f=await fixture(t);
  // Darwin acceptance is a distinct clean-host job; this operational production
  // probe is applicable only to Windows/Linux and never accesses Darwin Keychain.
  if(process.platform==='darwin')throw new Error('Run unsupported-platform job on Windows/Linux; Darwin acceptance requires its clean authorized job');
  for(const args of [['set','jimeng','default','synthetic'],['get','jimeng'],['list'],['delete','jimeng'],['set-username','jimeng','u']]){
    const r=await f.cli(args,{platform:true});safe(r.code===1 && r.stdout==='' && r.stderr==='error: macOS Keychain is unavailable on this platform.\n','production platform boundary false success');
  }
  const service=f.service(undefined,{platform:true});
  for(const name of ['browser_login','browser_check_auth']){
    const response=inner(await service.tool(name,{site:'jimeng'}));safe(response.status==='error' && response.message==='macOS Keychain is unavailable on this platform.','production MCP error differs');
  }
  safe(inner(await service.tool('browser_configure_credentials',{site:'jimeng'})).status==='human_action_required','configure touched platform credentials');
  await service.finish();
});
