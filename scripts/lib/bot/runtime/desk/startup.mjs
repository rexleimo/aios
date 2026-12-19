import { spawn } from 'node:child_process';
import { createHash } from 'node:crypto';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { setTimeout as wait } from 'node:timers/promises';
import { fileURLToPath } from 'node:url';

const host = fileURLToPath(new URL('./host.mjs', import.meta.url));
const projectKey = project => createHash('sha256').update(project).digest('hex').slice(0, 24);

function existingProjects(desks) {
  const pending = new Set();
  if (!fs.existsSync(desks)) return pending;
  for (const entry of fs.readdirSync(desks, { withFileTypes:true })) {
    if (!entry.isDirectory() || !/^[a-f0-9]{24}$/.test(entry.name)) continue;
    try {
      const folder = path.join(desks, entry.name);
      const state = JSON.parse(fs.readFileSync(path.join(folder, 'state.json'), 'utf8'));
      if (!state.triggers?.some(t => t.enabled === true)) continue;
      // A pre-upgrade host may have published the project only in its owner record.
      const source = state.desktopProject || JSON.parse(fs.readFileSync(path.join(folder, 'owner.json'), 'utf8')).project;
      if (!path.isAbsolute(source)) continue;
      const project = fs.realpathSync(source);
      if (projectKey(project) === entry.name && fs.statSync(project).isDirectory()) pending.add(project);
    } catch {
      // A removed or offline project must not block other reminders.
    }
  }
  return pending;
}

async function responds(dir, project) {
  try {
    const owner = JSON.parse(fs.readFileSync(path.join(dir,'owner.json'),'utf8'));
    if (owner.project !== project || !Number.isSafeInteger(owner.pid) || owner.pid <= 0 ||
        !Number.isInteger(owner.port) || owner.port <= 0 || owner.port > 65535) return false;
    if (String(owner.pid) !== fs.readFileSync(path.join(dir,'instance','pid'),'utf8')) return false;
    process.kill(owner.pid, 0);
    const r = await fetch('http://127.0.0.1:' + owner.port + '/health', {
      signal: AbortSignal.timeout(1200), redirect: 'error',
    });
    return r.ok && (await r.json()).ok === true;
  } catch { return false; }
}

async function ensureRunning(project, stateDir, primary) {
  const dir = path.join(stateDir, 'desks', projectKey(project));
  if (await responds(dir, project)) return true;
  const env = { ...process.env, AIOS_PROJECT_ROOT:project };
  for (const name of ['AIOS_UI_TOKEN','AIOS_UI_PORT','NODE_OPTIONS','NODE_CHANNEL_FD','NEXT_PRIVATE_WORKER']) delete env[name];
  const child = spawn(process.execPath, [host, project, dir, stateDir, primary ? 'login' : 'reminders'], {
    cwd: os.homedir(), windowsHide: true, detached: true, stdio: 'ignore', env,
  });
  let failed = false;
  child.once('error', () => { failed = true; });
  child.unref();
  for (let i=0; i<180 && !failed; i++) {
    await wait(100);
    if (await responds(dir, project)) return true;
    if (child.exitCode) break;
  }
  return false;
}

// Login restores the selected workspace and pending user reminders only.
// Starting a host never resubmits a previous client task or a command approval.
export async function startAtLogin({projectDir, stateDir}) {
  const pending = existingProjects(path.join(stateDir,'desks'));
  let primary;
  try {
    if (fs.statSync(projectDir).isDirectory()) primary = fs.realpathSync(projectDir);
  } catch { /* the startup folder may now be offline */ }
  const projects = new Set(primary ? [primary, ...pending] : pending);
  let ready = 0;
  for (const project of projects) {
    if (await ensureRunning(project, stateDir, project === primary)) ready++;
  }
  return { ok: ready > 0 && ready === projects.size, ready, requested:projects.size };
}
