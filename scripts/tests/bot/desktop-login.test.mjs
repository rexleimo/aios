import assert from 'node:assert/strict';
import { spawnSync } from 'node:child_process';
import { createHash } from 'node:crypto';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { setTimeout as delay } from 'node:timers/promises';
import test from 'node:test';

test('login targets the original desktop, recovers a stale owner and never opens a standalone page', async t => {
  const home = fs.realpathSync(fs.mkdtempSync(path.join(os.tmpdir(), 'aios-desk-login-')));
  const project = path.join(home, 'local project');
  const root = path.join(home, 'state');
  const dir = path.join(root, 'desks', createHash('sha256').update(project).digest('hex').slice(0,24));
  fs.mkdirSync(project);
  const lock = path.join(dir, 'instance');
  fs.mkdirSync(lock, { recursive:true });
  fs.writeFileSync(path.join(lock,'pid'),'2147483646');
  const env = { ...process.env, HOME:home, USERPROFILE:home, APPDATA:home,
    AIOS_DESK_HOME:root, AIOS_PROJECT_ROOT:project, AIOS_BOT_DISABLE_DESKTOP_NOTIFY:'1',
    FORCE_COLOR:'0', NO_COLOR:'1' };
  const owner = () => JSON.parse(fs.readFileSync(path.join(dir,'owner.json'),'utf8'));
  t.after(async () => {
    if (fs.existsSync(path.join(dir,'owner.json'))) {
      const info = owner();
      assert.equal(info.project,project);
      assert.equal(String(info.pid),fs.readFileSync(path.join(lock,'pid'),'utf8'));
      assert.ok(Number.isSafeInteger(info.pid) && info.pid>1 && info.pid!==process.pid);
      process.kill(info.pid,'SIGTERM');
      await delay(200);
    }
    await fs.promises.rm(home, {recursive:true, force:true, maxRetries:8, retryDelay:150});
  });
  function cli(...args) {
    const r = spawnSync(process.execPath, ['scripts/aios.mjs','bot', ...args, '--state-dir',root,'--project',project,'--json'],
      { encoding:'utf8', env, windowsHide:true, timeout:35000 });
    assert.equal(r.status,0,r.stderr);
    return JSON.parse(r.stdout);
  }
  if (['win32','darwin'].includes(process.platform)) {
    const registration = cli('autostart','enable');
    assert.ok(registration.enabled);
    const body = process.platform === 'win32'
      ? spawnSync('powershell.exe', ['-NoProfile','-NonInteractive','-Command',
          '(New-Object -ComObject WScript.Shell).CreateShortcut($env:AIOS_TEST_LINK).Arguments'],
        {encoding:'utf8',env:{...env,AIOS_TEST_LINK:registration.path},windowsHide:true}).stdout
      : fs.readFileSync(registration.path,'utf8');
    assert.match(body,/desktop-start/);
    assert.doesNotMatch(body,/--no-open|--port/);
    assert.equal(cli('autostart','enable').change,false);
    assert.equal(cli('autostart','disable').enabled,false);
  }
  const launch = cli('desktop-start');
  assert.equal(launch.ok,true);
  const first = owner();
  assert.equal(first.project,project);
  assert.equal(cli('desktop-start').ok,true);
  assert.equal(owner().pid,first.pid);
  assert.equal(fs.existsSync(path.join(root,'bot.pid.json')),false);
  const base = 'http://127.0.0.1:'+first.port;
  assert.deepEqual(await (await fetch(base+'/health')).json(),{ok:true});
  assert.equal((await fetch(base+'/')).status,401);
  const bridge = new URL('../../../apps/shell/ui/src/app/api/sessions/bot/bridge.mjs',import.meta.url);
  const gui = spawnSync(process.execPath,['--input-type=module','-e',
    'import { desktopRequest } from '+JSON.stringify(bridge.href)+'; const state=await desktopRequest("current",{action:"state"}); console.log(state.status, state.body.threads.length);'],
    {env,encoding:'utf8',timeout:30000,windowsHide:true});
  assert.equal(gui.status,0,gui.stderr);
  assert.equal(gui.stdout.trim(),'200 0');
  assert.equal(owner().pid,first.pid);
});
