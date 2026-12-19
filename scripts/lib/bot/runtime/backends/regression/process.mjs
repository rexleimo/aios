import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { execFile, spawn, spawnSync } from 'node:child_process';
import { promisify } from 'node:util';
import { setTimeout as delay } from 'node:timers/promises';
import { createInterface } from 'node:readline';

const windows = process.platform === 'win32';

function testEnv() {
  // In particular, no model credentials, UI token, NODE_OPTIONS or parent test context.
  const allowed = /^(PATH|PATHEXT|HOME|USER(PROFILE|NAME)?|TMP(DIR)?|TEMP|SystemRoot|WINDIR|COMSPEC|LOCALAPPDATA|APPDATA|Program(Files(\(x86\))?|Data|W6432)|SystemDrive|HOMEDRIVE|HOMEPATH|LANG|LC_ALL|OS|PROCESSOR_ARCHITECTURE|NUMBER_OF_PROCESSORS|COMPUTERNAME|TZ|SHELL)$/i;
  return Object.fromEntries(Object.entries(process.env).filter(([key]) => allowed.test(key)));
}

export function desktopGuard() {
  if (!windows) return null;
  const file = path.join(os.homedir(), 'DevResourceGuard', 'guard.py');
  if (!fs.existsSync(file)) return null;
  const root = path.join(os.homedir(), 'AppData', 'Local', 'Programs', 'Python');
  const python = fs.readdirSync(root).filter(name => /^Python\d+$/.test(name)).sort().reverse()
    .map(name => path.join(root, name, 'python.exe')).find(name => fs.existsSync(name));
  if (!python) throw new Error('guard-unavailable');
  return [python, '-I', '-S', file];
}

export async function waitForAdmission(guard, signal, onWait) {
  if (!guard) return;
  const [exe, ...args] = guard;
  while (true) {
    const { stdout } = await promisify(execFile)(exe, [...args,'status'], {
      signal, cwd: path.dirname(exe), windowsHide: true, env: testEnv(), timeout: 10000,
    });
    const status = JSON.parse(stdout);
    if (status.test === 'OK') return;
    if (typeof status.test !== 'string') throw new Error('guard-unavailable');
    onWait();
    await delay(5000, undefined, { signal });
  }
}

function stop(child) {
  if (!child.pid || child.exitCode !== null || child.signalCode !== null) return;
  if (windows) {
    const exe = path.join(process.env.SystemRoot, 'System32', 'taskkill.exe');
    const result = spawnSync(exe, ['/PID', String(child.pid), '/T', '/F'], {
      windowsHide: true, timeout: 5000, stdio: 'ignore',
    });
    if (result.status !== 0) child.kill();
  } else {
    try { process.kill(-child.pid, 'SIGKILL'); } catch { child.kill(); }
  }
}

export function runSuite(cwd, guard, signal, onEvent) {
  signal.throwIfAborted();
  const command = [process.execPath, 'scripts/run-test-suite.mjs', 'regression', '--desktop'];
  const [exe, ...args] = guard ? [...guard, 'run', 'test', ...command] : command;
  return new Promise((resolve, reject) => {
    const child = spawn(exe, args, { cwd, env: testEnv(), shell: false, windowsHide: true,
      detached: !windows, stdio: ['ignore','pipe','pipe'] });
    const cancel = () => stop(child);
    signal.addEventListener('abort', cancel, { once: true });
    let invalid = false;
    const lines = createInterface({ input: child.stdout, crlfDelay: Infinity });
    lines.on('line', line => {
      if (!line || invalid) return;
      try { onEvent(JSON.parse(line)); }
      catch { invalid = true; cancel(); }
    });
    // The ordinary runner writes an execution receipt to stderr, along with
    // possible private diagnostics. Only retain the fixed cleanup status.
    let cleanup;
    createInterface({ input: child.stderr, crlfDelay: Infinity }).on('line', line => {
      if (line.startsWith('[test-suite] regression:')) {
        cleanup = line.endsWith('temp_sandbox=removed') ? 'removed' : 'kept';
      }
    });
    child.once('error', reject);
    child.once('close', code => {
      signal.removeEventListener('abort', cancel);
      resolve({ code, invalid, cleanup });
    });
  });
}
