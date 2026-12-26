// Started by the existing GUI or the user's login item. A detached owner keeps approvals, timers
// and workers alive across WebView reloads. No independent page is served.
import fs from 'node:fs';
import path from 'node:path';
import { createBotService } from '../../service.mjs';
import { pathToFileURL } from 'node:url';

function clearStaleOwner(lock) {
  const pidFile = path.join(lock, 'pid');
  const stat = fs.lstatSync(lock, { throwIfNoEntry: false });
  if (!stat?.isDirectory()) return;
  try {
    const pid = Number(fs.readFileSync(pidFile, 'utf8'));
    if (!Number.isSafeInteger(pid) || pid <= 0 || pid > 2147483647) return;
    try { process.kill(pid, 0); return; } catch (e) { if (e.code !== 'ESRCH') return; }
    if (fs.readFileSync(pidFile,'utf8') !== String(pid)) return;
    fs.unlinkSync(pidFile);
  } catch (e) {
    if (e.code !== 'ENOENT' || Date.now() - stat.mtimeMs < 30000) return;
  }
  try { fs.rmdirSync(lock); } catch (e) {
    if (!['ENOENT','ENOTEMPTY','EEXIST'].includes(e.code)) throw e;
  }
}

export async function startDesktopHost({project,dir,pluginRoot,keepAlive=false}) {
  fs.mkdirSync(dir,{recursive:true,mode:0o700});
  const lock = path.join(dir,'instance');
  const record = path.join(dir,'owner.json');
  clearStaleOwner(lock);
  try { fs.mkdirSync(lock,{mode:0o700}); }
  catch (e) { if(e.code==='EEXIST') return; throw e; }
  fs.writeFileSync(path.join(lock,'pid'),String(process.pid));
  function release() {
    try {
      if (fs.readFileSync(path.join(lock,'pid'),'utf8')!==String(process.pid)) return;
      fs.rmSync(record,{force:true});
      fs.unlinkSync(path.join(lock,'pid'));
      fs.rmdirSync(lock);
    } catch { /* stale owner recovery on next start */ }
  }
  process.once('exit',release);
  const workerConfigPath = path.join(pluginRoot, 'local-agents.json');
  const service = createBotService({stateDir:dir, projectDir:project, port:0, desktopOnly:true,pluginRoot,workerConfigPath});
  const info=await service.start();
  service.store.state.desktopProject = project;
  service.store.save();
  const tmp=record+'.'+process.pid;
  fs.writeFileSync(tmp,JSON.stringify({pid:process.pid,project,port:info.port}),{mode:0o600});
  fs.renameSync(tmp,record);
  let closing=false;
  async function stop(){
    if(closing) return;
    closing=true;
    await service.stop();
    release();
    process.exit(0);
  }
  process.once('SIGTERM',stop);
  process.once('SIGINT',stop);
  if (!keepAlive) setInterval(()=>{
    const state=service.store.state;
    if (state.triggers.some(t=>t.enabled)) return;
    if (state.tasks.some(t=>['queued','running','checkpoint'].includes(t.status))) return;
    if (Date.now()-service.lastUse()>15*60*1000) void stop();
  },60000).unref();
  return service;
}

if (process.argv[1] && import.meta.url===pathToFileURL(process.argv[1]).href) {
  const [project,dir,pluginRoot,mode]=process.argv.slice(2);
  await startDesktopHost({project,dir,pluginRoot,keepAlive:mode==='login'});
}
