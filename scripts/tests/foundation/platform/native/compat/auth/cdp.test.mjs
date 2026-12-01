import test from 'node:test';
import {fixture,key,secret,safe,inner} from './fixtures/process.mjs';

test('C: real Go WebSocket queries both default-profile cookies without a website page',async t=>{
  const f=await fixture(t),browser=await f.browser(),session=f.service(browser.url);
  for(const site of ['xiaohongshu','jimeng']){
    const response=inner(await session.tool('browser_check_auth',{site,account:'ignored'}));
    safe(response.auth_state_class==='authenticated' && response.has_credentials_configured===false,'pageless cookie query failed');
  }
  await browser.control({cookie:false});
  safe(inner(await session.tool('browser_check_auth',{site:'jimeng'})).auth_state_class==='login_required','missing cookie state differs');
  await session.finish();
  const state=await browser.state();safe(state.targets===1 && state.external && state.sessions===0 && !state.bad,'target ownership/cleanup violated');
  safe(!state.methods.includes('Page.navigate') && !state.methods.includes('Storage.getCookies'),'check added website navigation or all-cookie authority');
  await browser.close();
});

test('C: real login handles both sites and safe navigation/injection failure',async t=>{
  const f=await fixture(t),browser=await f.browser(),session=f.service(browser.url);
  const password=secret('private-synthetic-"\\<>&');
  await browser.control({username:'用户',password});
  await f.state(Object.fromEntries(['xiaohongshu','jimeng'].flatMap(site=>[[key(site,'default','password'),password],[key(site,'default','username'),'用户']])));
  for(const site of ['xiaohongshu','jimeng'])safe(inner(await session.tool('browser_login',{site})).status==='authenticated','login failed');
  for(const scenario of ['navigation-errorText','exception']){
    await browser.control({scenario});const response=inner(await session.tool('browser_login',{site:'jimeng'}));
    safe(response.status==='error' && response.message===(scenario==='exception'?'Credential injection failed.':'Navigation failed.'),'public CDP failure did not stop auth');
  }
  await session.finish();const state=await browser.state();safe(state.injectionOK && !state.bad && state.targets===1 && state.sessions===0,'login cleanup/DOM contract failed');await browser.close();
});
