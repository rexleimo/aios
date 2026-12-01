import fs from 'node:fs';
import path from 'node:path';
import os from 'node:os';
import { spawn, spawnSync } from 'node:child_process';
import { once } from 'node:events';
import { randomBytes } from 'node:crypto';
import { sha } from '../guard.mjs';

export const fixturePath = path.join(import.meta.dirname, 'child.mjs');
export const tempParent = 'C:/Users/Administrator/AppData/Local/Temp/opencode';
const powershell = path.join(process.env.SystemRoot || 'C:/Windows', 'System32/WindowsPowerShell/v1.0/powershell.exe');
export function alive(pid) {
  try { process.kill(pid, 0); return { alive: true, reason: 'signal0' }; }
  catch (e) { return { alive: e.code !== 'ESRCH', reason: e.code || 'unprovable' }; }
}
export function osIdentity(pid) {
  if (!Number.isInteger(pid) || pid < 1) throw new Error('owned integer PID required');
  if (process.platform === 'win32') {
    const script = `(Get-Process -Id ${pid} -ErrorAction Stop).StartTime.ToUniversalTime().Ticks.ToString()`;
    const r = spawnSync(powershell, ['-NoProfile', '-NonInteractive', '-Command', script],
      { encoding: 'utf8', timeout: 5000, windowsHide: true, stdio: ['ignore', 'pipe', 'pipe'] });
    const value = String(r.stdout || '').trim();
    return { pid, creationIdentity: r.status === 0 && /^\d+$/.test(value) ? value : null,
      source: 'OS:Get-Process.StartTime.UTC.Ticks', hostIdentity: sha(os.hostname()),
      proof: r.status === 0 && /^\d+$/.test(value) ? 'measured' : 'unprovable',
      probeStatus: r.status, probeError: r.error?.code || null,
      diagnostic: r.status === 0 ? '' : String(r.stderr || '').slice(0, 300) };
  }
  if (process.platform === 'linux') {
    try {
      const stat = fs.readFileSync(`/proc/${pid}/stat`, 'utf8');
      const creationIdentity = stat.slice(stat.lastIndexOf(')') + 1).trim().split(/\s+/)[19];
      const bootIdentity = fs.readFileSync('/proc/sys/kernel/random/boot_id', 'utf8').trim();
      return { pid, creationIdentity, bootIdentity, source: 'OS:proc.startticks+boot-id', proof: 'measured' };
    } catch (e) { return { pid, proof: 'unprovable', reason: e.code }; }
  }
  return { pid, proof: 'unprovable', reason: 'platform-oracle-not-supplied' };
}
export function within(p, dir) {
  const rel = path.relative(dir, p);
  if (!rel || rel.startsWith('..') || path.isAbsolute(rel)) throw new Error('owned temp descendant required');
}
export function makeRig() {
  const dir = fs.mkdtempSync(path.join(tempParent, 'aios-team-native-test-'));
  const nonce = randomBytes(12).toString('hex');
  fs.writeFileSync(path.join(dir, 'events.jsonl'), '');
  const children = new Map();
  const watcher = fs.watch(dir);
  const events = () => fs.readFileSync(path.join(dir, 'events.jsonl'), 'utf8').split(/\r?\n/)
    .filter(Boolean).map((s) => JSON.parse(s)).filter((e) => e.nonce === nonce);
  const waitFor = (predicate, timeoutMs = 7000) => new Promise((resolve, reject) => {
    let timer;
    const inspect = () => {
      const found = events().find(predicate);
      if (found) { watcher.off('change', inspect); clearTimeout(timer); resolve(found); }
    };
    timer = setTimeout(() => { watcher.off('change', inspect); reject(new Error('fixture event deadline')); }, timeoutMs);
    watcher.on('change', inspect); inspect();
  });
  function launch(mode, overrides = {}) {
    const child = spawn(process.execPath, [fixturePath, mode, dir, nonce], { cwd: dir,
      env: process.env, windowsHide: true, stdio: ['ignore', 'pipe', 'pipe'], ...overrides });
    const state = { child, mode, stdout: '', stderr: '', stdoutEOF: false, stderrEOF: false,
      exited: false, closed: false, exitCode: null, identity: null };
    children.set(child, state);
    child.stdout?.on('data', (b) => { state.stdout += b.toString('utf8'); });
    child.stderr?.on('data', (b) => { state.stderr += b.toString('utf8'); });
    child.stdout?.on('end', () => { state.stdoutEOF = true; });
    child.stderr?.on('end', () => { state.stderrEOF = true; });
    state.exit = new Promise((resolve) => child.once('exit', (code, signal) => {
      state.exited = true; state.exitCode = code; state.signal = signal; resolve({ code, signal }); }));
    state.close = new Promise((resolve) => child.once('close', () => { state.closed = true; resolve(); }));
    return state;
  }
  const stopGrandchildren = async () => {
    const grandchildren = events().filter((e) => e.type === 'grandchild-ready');
    const targets = grandchildren.filter((e) => alive(e.pid).alive);
    const joins = targets.map((e) => waitFor((x) => x.pid === e.pid && x.type === 'exiting'));
    fs.writeFileSync(path.join(dir, `stop-${nonce}`), nonce);
    await Promise.all(joins);
    return grandchildren;
  };
  const cleanup = async () => {
    const grandchildren = await stopGrandchildren();
    for (const state of children.values()) {
      if (!state.exited) state.child.kill(); // retained fresh handle only; never signal recovered numeric PID
    }
    await Promise.all([...children.values()].map((s) => s.close));
    const identities = events().filter((e) => e.type === 'started');
    const observations = identities.map((e) => ({ pid: e.pid, mode: e.mode, ...alive(e.pid) }));
    // Waiting on an OS process handle is an exit join, not timer/poll or permission to signal a PID.
    for (const e of observations.filter((v) => v.alive)) {
      if (process.platform !== 'win32') throw new Error('non-Windows reparented-exit join needs native parent adapter');
      const script = `$fixtureProcess = Get-Process -Id ${e.pid} -ErrorAction SilentlyContinue; if ($fixtureProcess) { if (-not $fixtureProcess.WaitForExit(5000)) { exit 9 } }`;
      const r = spawnSync(powershell, ['-NoProfile', '-NonInteractive', '-Command', script],
        { encoding: 'utf8', timeout: 7000, windowsHide: true, stdio: ['ignore', 'pipe', 'pipe'] });
      if (r.status !== 0) throw new Error('owned fixture OS exit join failed');
    }
    const final = identities.map((e) => ({ pid: e.pid, mode: e.mode, ...alive(e.pid) }));
    if (final.some((e) => e.alive)) throw new Error(`owned fixture still alive: ${JSON.stringify(final)}`);
    watcher.close();
    const result = { dir, nonce, identities, grandchildren: grandchildren.map((e) => e.pid),
      final, allDead: true, allChildrenClosed: [...children.values()].every((s) => s.closed),
      childResults: [...children.values()].map((s) => ({ mode: s.mode, exitCode: s.exitCode,
        stdout: s.stdout, stderr: s.stderr, signal: s.signal })),
      readerEOF: [...children.values()].filter((s) => s.child.stdout).every((s) => s.stdoutEOF && s.stderrEOF) };
    fs.rmSync(dir, { recursive: true, force: true });
    result.tempRemoved = !fs.existsSync(dir);
    return result;
  };
  return { dir, nonce, events, waitFor, launch, stopGrandchildren, cleanup, children };
}
