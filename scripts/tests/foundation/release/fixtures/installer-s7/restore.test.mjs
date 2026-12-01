import test from 'node:test';
import assert from 'node:assert/strict';
import fs from 'node:fs';
import path from 'node:path';
import {fixture,assertRecovery,inventory} from './fixture.mjs';
const windowsTest=process.platform==='win32'?test:test.skip;

for(const scenario of ['partial-copy','readback-mismatch','inventory-error','parent-error']){
 windowsTest(`public PowerShell S7 retains every recovery item on ${scenario}`,()=>assertRecovery(fixture({scenario})));
}
windowsTest('public PowerShell S7 verifies all preserved items then removes only its retired tree',()=>{
 const r=fixture();assert.equal(r.status,0,r.stderr);assert.equal(r.retired.length,0);assert.match(r.stdout,/\[ok\] Installed AIOS/);
 const selected=r.before.filter(e=>e.path!=='old-runtime.txt');assert.deepEqual(inventory(r.install).filter(e=>!['scripts','scripts/install-contextdb-shell.ps1','VERSION','postinstall.txt'].includes(e.path)),selected);
 assert.equal(fs.readFileSync(path.join(r.install,'postinstall.txt'),'utf8'),'ran');
});
windowsTest('public PowerShell S7 restores user data over shipped preserved directories without nesting',()=>{
 const r=fixture({shipped:true});assert.equal(r.status,0,r.stderr);assert.equal(r.retired.length,0);
 assert.equal(fs.existsSync(path.join(r.install,'.aios/shipped.txt')),false);assert.equal(fs.readFileSync(path.join(r.install,'.aios/memo/user.json'),'utf8'),'{"user":"edits"}');
 assert.equal(fs.existsSync(path.join(r.install,'.aios/.aios')),false);
});
windowsTest('public PowerShell S7 cleanup warning retains recovery but remains complete after readback',()=>{
 const r=fixture({scenario:'cleanup-warning'});assert.equal(r.status,0,r.stderr);assert.equal(r.retired.length,1);assert.deepEqual(inventory(r.retired[0]),r.before);assert.match(r.stdout,/\[ok\] Installed AIOS/);assert.match(r.stdout,/retired install dir could not be removed/);
});
windowsTest('public PowerShell S7 does not promise rollback after verified restore and postinstall failure',()=>{
 const r=fixture({scenario:'postinstall-error'});assert.notEqual(r.status,0);assert.equal(r.retired.length,0);assert.match(r.stderr,/synthetic post-install failure/);assert.doesNotMatch(r.stdout,/\[ok\] Installed AIOS/);assert.equal(fs.readFileSync(path.join(r.install,'.browser-profiles/user.txt'),'utf8'),'original-user-bytes!');
});
windowsTest('public PowerShell bootstrap remains standalone through Invoke-Expression',()=>{
 const r=fixture({oneLiner:true});assert.equal(r.status,0,r.stderr);assert.equal(r.retired.length,0);assert.match(r.stdout,/\[ok\] Installed AIOS/);assert.equal(fs.existsSync(path.join(r.install,'.aios/empty')),true);
});
windowsTest('public PowerShell first install needs no recovery source',()=>{
 const r=fixture({existing:false});assert.equal(r.status,0,r.stderr);assert.equal(r.retired.length,0);assert.match(r.stdout,/\[ok\] Installed AIOS/);
});
