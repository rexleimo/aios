import assert from 'node:assert/strict';
import { spawn, execFile } from 'node:child_process';
import { once } from 'node:events';
import fs from 'node:fs/promises';
import os from 'node:os';
import path from 'node:path';
import { promisify } from 'node:util';
import { randomUUID } from 'node:crypto';

const execute = promisify(execFile);

export async function identity(pid) {
  assert.ok(Number.isInteger(pid) && pid > 0);
  if (process.platform === 'win32') {
    const script = `$p=Get-CimInstance Win32_Process -Filter 'ProcessId=${pid}'; if($p){[pscustomobject]@{pid=$p.ProcessId;parent=$p.ParentProcessId;created=$p.CreationDate.ToUniversalTime().ToString('o');path=$p.ExecutablePath;argv=$p.CommandLine}|ConvertTo-Json -Compress}`;
    const { stdout } = await execute('powershell.exe', ['-NoProfile', '-NonInteractive', '-Command', script], {
      windowsHide: true, timeout: 10000,
    });
    return stdout.trim() ? JSON.parse(stdout) : null;
  }
  if (process.platform === 'linux') {
    try {
      const stat = await fs.readFile(`/proc/${pid}/stat`, 'utf8');
      const fields = stat.slice(stat.lastIndexOf(')') + 2).split(' ');
      return { pid, parent: Number(fields[1]), created: fields[19], path: await fs.readlink(`/proc/${pid}/exe`) };
    } catch (error) { if (error.code === 'ENOENT') return null; throw error; }
  }
  throw Object.assign(new Error('actual process-identity fixture not admitted on this platform'), { code: 'PLATFORM_NOT_RUN' });
}

export function sameIdentity(left, right) {
  return Boolean(left && right && left.pid === right.pid && String(left.created) === String(right.created) && left.path === right.path);
}

export async function descendants(parent) {
  if (!sameIdentity(parent, await identity(parent.pid))) return [];
  let pids;
  if (process.platform === 'win32') {
    const { stdout } = await execute('powershell.exe', ['-NoProfile', '-NonInteractive', '-Command',
      `@(Get-CimInstance Win32_Process -Filter 'ParentProcessId=${parent.pid}' | ForEach-Object {$_.ProcessId}) | ConvertTo-Json -Compress`],
    { windowsHide: true, timeout: 10000 });
    const parsed = stdout.trim() ? JSON.parse(stdout) : [];
    pids = Array.isArray(parsed) ? parsed : [parsed];
  } else {
    const children = await fs.readFile(`/proc/${parent.pid}/task/${parent.pid}/children`, 'utf8');
    pids = children.trim() ? children.trim().split(/\s+/).map(Number) : [];
  }
  const rows = [];
  for (const pid of pids) {
    const child = await identity(pid);
    if (child && child.parent === parent.pid) rows.push(child, ...await descendants(child));
  }
  return rows;
}

export async function freshRoot() {
  const approved = process.platform === 'win32' && path.basename(os.tmpdir()).toLowerCase() !== 'opencode'
    ? path.join(os.tmpdir(), 'opencode') : os.tmpdir();
  await fs.mkdir(approved, { recursive: true });
  const directory = await fs.mkdtemp(path.join(approved, 'aios-browser-test-'));
  const token = randomUUID();
  await fs.writeFile(path.join(directory, '.browser-test-owner.json'), JSON.stringify({ token, pid: process.pid, directory }));
  const children = [];
  const resources = [];
  return {
    directory, token, children, resources,
    own(resource) { resources.push(resource); return resource; },
    async spawn(executable, argv, options = {}) {
      const child = spawn(executable, argv, { windowsHide: true, stdio: ['pipe', 'pipe', 'pipe'], ...options });
      child.browserTestCapture = { stdout: [], stderr: [] };
      child.stdout.on('data', bytes => child.browserTestCapture.stdout.push(Buffer.from(bytes)));
      child.stderr.on('data', bytes => child.browserTestCapture.stderr.push(Buffer.from(bytes)));
      const closed = once(child, 'close');
      child.browserTestClosed = closed;
      await once(child, 'spawn');
      const original = await identity(child.pid);
      // A short-lived missing-command process may already have exited; close still joins it.
      const row = { child, executable, argv, pid: child.pid, original, closed, joined: false };
      children.push(row);
      closed.then(() => { row.joined = true; }, () => { row.joined = true; });
      return child;
    },
    async cleanup() {
      const errors = [];
      for (const resource of resources.slice().reverse()) {
        try { await resource.close(); } catch (error) { errors.push(String(error)); }
      }
      for (const row of children) {
        const tracked = row.original ? await descendants(row.original).catch(error => {
          errors.push(`owned descendant inspection failed for ${row.pid}: ${error}`);
          return [];
        }) : [];
        row.descendants = tracked;
        if (row.child.stdin.writable) row.child.stdin.end();
        if (!row.joined) {
          const now = await identity(row.pid);
          if (sameIdentity(row.original, now)) row.child.kill('SIGTERM');
          else if (now) errors.push(`refused PID reuse or unidentified process ${row.pid}`);
        }
        let timer;
        try {
          await Promise.race([row.closed, new Promise((_, reject) => {
            timer = setTimeout(() => reject(new Error(`owned PID ${row.pid} not joined`)), 10000);
          })]);
        } catch (error) {
          errors.push(String(error));
          row.child.stdin.destroy(); row.child.stdout.destroy(); row.child.stderr.destroy();
          row.child.unref();
        }
        finally { clearTimeout(timer); }
        for (const original of tracked) {
          const current = await identity(original.pid);
          if (sameIdentity(original, current)) errors.push(`owned descendant not joined: ${original.pid}/${original.created}`);
        }
      }
      const owner = JSON.parse(await fs.readFile(path.join(directory, '.browser-test-owner.json'), 'utf8'));
      assert.equal(owner.token, token);
      const report = { directory, ownerPID: process.pid, children: children.map(row => ({ pid: row.pid, identity: row.original, joined: row.joined, descendants: row.descendants })), errors };
      if (errors.length) throw Object.assign(new Error('owned cleanup incomplete; Temp retained'), { code: 'CLEANUP_BLOCKED', report });
      await fs.rm(directory, { recursive: true, force: false });
      report.removed = true;
      return report;
    },
  };
}
