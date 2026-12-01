import fs from 'node:fs';
import path from 'node:path';
import os from 'node:os';
import { spawn } from 'node:child_process';
import { nativeArgs } from './contract.mjs';

export const tempParent = process.platform === 'win32'
  ? 'C:/Users/Administrator/AppData/Local/Temp/opencode' : os.tmpdir();
export function sandbox() {
  const dir = fs.mkdtempSync(path.join(tempParent, 'aios-team-public-'));
  const workspace = path.join(dir, 'workspace');
  const install = path.join(dir, 'install');
  const profile = path.join(dir, 'profile');
  const bin = path.join(dir, 'bin');
  for (const p of [workspace, install, profile, bin]) fs.mkdirSync(p);
  return { dir, workspace, install, profile, bin };
}
export function isolatedEnv(box, rootDir) {
  const windows = process.env.SystemRoot || 'C:/Windows';
  const systemBin = path.join(windows, 'System32');
  if (process.platform === 'win32') for (const n of ['node.exe', 'node.cmd', 'node.bat']) {
    if (fs.existsSync(path.join(systemBin, n))) throw new Error('Node would be reachable on native PATH');
  }
  return {
    SystemRoot: windows, WINDIR: windows, COMSPEC: path.join(systemBin, 'cmd.exe'),
    PATH: process.platform === 'win32' ? `${box.bin};${systemBin}` : box.bin,
    PATHEXT: '.EXE;.CMD;.BAT', TEMP: box.dir, TMP: box.dir, TMPDIR: box.dir,
    USERPROFILE: box.profile, HOME: box.profile, APPDATA: box.profile, LOCALAPPDATA: box.profile,
    AIOS_PROJECT_ROOT: box.workspace, AIOS_ROOT: rootDir, AIOS_ROOT_DIR: rootDir,
    AIOS_EXECUTE_LIVE: '0', AIOS_SUBAGENT_SIMULATE: '0', AIOS_MODEL_ROUTER: '0',
    AIOS_JUDGMENT: '0', AIOS_FIRST_TASK_BOOTSTRAP: '0', AIOS_MODEL_AVAILABILITY: '0',
    AIOS_MODEL_AVAILABILITY_FEEDBACK: '0', AIOS_ENTROPY_AUTO: '0', NO_COLOR: '1',
  };
}
function capture(executable, args, env, cwd) {
  return new Promise((resolve) => {
    const state = { executable, args, cwd, stdout: '', stderr: '', stdoutEOF: false, stderrEOF: false,
      exited: false, closed: false, exitCode: null, timedOut: false, assistedCleanup: false,
      cleanupUncertain: false, error: null, signal: null, ownedByRetainedHandle: true };
    let child;
    let finalDeadline;
    const stdout = [];
    const stderr = [];
    const settle = () => {
      const out = Buffer.concat(stdout);
      const err = Buffer.concat(stderr);
      state.stdout = out.toString('utf8'); state.stderr = err.toString('utf8');
      state.stdoutBase64 = out.toString('base64'); state.stderrBase64 = err.toString('base64');
      state.stdoutBytes = out.length; state.stderrBytes = err.length;
      resolve(state);
    };
    try { child = spawn(executable, args, { cwd, env, windowsHide: true, stdio: ['ignore', 'pipe', 'pipe'] }); }
    catch (e) { resolve({ ...state, error: e.message }); return; }
    state.pid = child.pid;
    child.stdout.on('data', (v) => { stdout.push(v); });
    child.stderr.on('data', (v) => { stderr.push(v); });
    child.stdout.on('end', () => { state.stdoutEOF = true; });
    child.stderr.on('end', () => { state.stderrEOF = true; });
    child.once('error', (e) => { state.error = e.message; state.noProcessCreated = child.pid === undefined; });
    child.once('exit', (code, signal) => { state.exited = true; state.exitCode = code; state.signal = signal; });
    const deadline = setTimeout(() => {
      state.timedOut = true; state.assistedCleanup = true;
      if (!state.exited) child.kill(); // retained fresh handle only; no recovered PID signalling
      else state.cleanupUncertain = true;
      finalDeadline = setTimeout(() => {
        state.cleanupUncertain = true;
        settle(); // owned residue retained; never claim clean or admit replay
      }, 3000);
      finalDeadline.unref();
    }, 30000);
    child.once('close', () => { clearTimeout(deadline); clearTimeout(finalDeadline); state.closed = true; settle(); });
  });
}
export function runOracle(box, entry) {
  return capture(process.execPath, [entry], isolatedEnv(box, path.join(box.dir, 'author')), box.workspace);
}
export function runNative(box, binary) {
  return capture(binary, [...nativeArgs], isolatedEnv(box, box.install), box.workspace);
}
export function dispose(box, run) {
  if (run && (!run.closed || (!run.exited && !run.noProcessCreated) || !run.stdoutEOF || !run.stderrEOF || run.cleanupUncertain)) {
    return { removed: false, retained: box.dir, reason: 'unproved-owned-join' };
  }
  fs.rmSync(box.dir, { recursive: true, force: true });
  return { removed: !fs.existsSync(box.dir), dir: box.dir };
}
