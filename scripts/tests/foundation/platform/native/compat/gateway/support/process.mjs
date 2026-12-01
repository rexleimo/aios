import { spawn } from 'node:child_process';
import fs from 'node:fs';
import path from 'node:path';
import { fileURLToPath } from 'node:url';
import { sha } from './bindings.mjs';

async function windowsJob(executable, args, options) {
  const { cwd, env, timeoutMs, input } = options;
  const operation = fs.mkdtempSync(path.join(env.TEMP, 'owned-process-'));
  const location = name => path.join(operation, name);
  const spec = { executable, args, cwd, timeoutMs, input: location('stdin'), output: location('stdout'), error: location('stderr'), result: location('result.json') };
  fs.writeFileSync(spec.input, input);
  fs.writeFileSync(location('spec.json'), JSON.stringify(spec));
  const powershell = path.join(process.env.SystemRoot, 'System32/WindowsPowerShell/v1.0/powershell.exe');
  const child = spawn(powershell, ['-NoProfile', '-NonInteractive', '-ExecutionPolicy', 'Bypass', '-File', fileURLToPath(new URL('./owned-job.ps1', import.meta.url)), '-Spec', location('spec.json')], { cwd: operation, env, windowsHide: true, stdio: ['ignore', 'pipe', 'pipe'], shell: false });
  let wrapperStdout = '', wrapperStderr = '', error = null, wrapperTimedOut = false;
  child.stdout.setEncoding('utf8').on('data', text => { wrapperStdout += text; });
  child.stderr.setEncoding('utf8').on('data', text => { wrapperStderr += text; });
  child.on('error', value => { error = { message: value.message, code: value.code }; });
  const timer = setTimeout(() => { wrapperTimedOut = true; if (child.exitCode === null && child.signalCode === null) child.kill('SIGKILL'); }, timeoutMs + 20000);
  const closed = await new Promise(resolve => child.once('close', (status, signal) => resolve({ status, signal })));
  clearTimeout(timer);
  if (error || wrapperTimedOut || closed.status !== 0 || !fs.existsSync(spec.result)) return { exitCode: null, signal: closed.signal, stdout: '', stderr: wrapperStderr, spawnError: error ?? { message: 'Owned Windows job wrapper failed' }, timedOut: wrapperTimedOut, joined: false, wrapper: { ...closed, stdout: wrapperStdout, stderr: wrapperStderr, pid: child.pid } };
  const record = JSON.parse(fs.readFileSync(spec.result, 'utf8').replace(/^\ufeff/u, ''));
  return { ...record, stdout: fs.readFileSync(spec.output, 'utf8'), stderr: fs.readFileSync(spec.error, 'utf8'), signal: null, spawnError: null, joined: record.primaryJoined && record.jobJoined, wrapper: { pid: child.pid, ...closed, joined: true }, jobContainment: 'Created suspended, assigned before resume; kernel active-process count reached zero; kill by owned job handle only' };
}

export async function runOwned(executable, args, { cwd, env, timeoutMs = 30000, traceFile, input = '' } = {}) {
  const startedAt = new Date().toISOString();
  const started = performance.now();
  const executableHash = fs.existsSync(executable) ? sha(fs.readFileSync(executable)) : null;
  if (process.platform === 'win32') {
    const result = await windowsJob(executable, args, { cwd, env, timeoutMs, input });
    const observation = { executable, executableHash, argv: [...args], cwd, startedAt, ...result, elapsedMs: performance.now() - started, closedAt: new Date().toISOString() };
    if (traceFile) fs.appendFileSync(traceFile, JSON.stringify(observation) + '\n'); return observation;
  }
  const child = spawn(executable, args, { cwd, env, windowsHide: true, stdio: ['pipe', 'pipe', 'pipe'], shell: false });
  const identity = { pid: child.pid ?? null, executable, executableHash, argv: [...args], cwd, startedAt, spawnfile: child.spawnfile, spawnargs: child.spawnargs };
  let stdout = '', stderr = '', spawnError = null, timedOut = false;
  child.stdout.setEncoding('utf8').on('data', value => { stdout += value; });
  child.stderr.setEncoding('utf8').on('data', value => { stderr += value; });
  child.on('error', error => { spawnError = { code: error.code, message: error.message }; });
  child.stdin.on('error', () => {});
  child.stdin.end(input);
  const timer = setTimeout(() => {
    timedOut = true;
    // 中文注释：只终止本函数持有且尚未退出的子进程，绝不按进程名或外部 PID 清理。
    if (child.exitCode === null && child.signalCode === null && child.pid === identity.pid) child.kill('SIGKILL');
  }, timeoutMs);
  const result = await new Promise(resolve => child.once('close', (exitCode, signal) => resolve({ exitCode, signal })));
  clearTimeout(timer);
  const observation = { ...identity, ...result, stdout, stderr, spawnError, timedOut, elapsedMs: performance.now() - started, joined: true, closedAt: new Date().toISOString() };
  if (traceFile) fs.appendFileSync(traceFile, JSON.stringify(observation) + '\n');
  return observation;
}

export function isolatedEnv(sandbox) {
  const env = {};
  for (const name of ['SystemRoot', 'WINDIR', 'COMSPEC', 'PATHEXT']) if (process.env[name]) env[name] = process.env[name];
  return { ...env, PATH: path.join(sandbox, 'no-runtime'), USERPROFILE: sandbox, HOME: sandbox, TMP: sandbox, TEMP: sandbox, TMPDIR: sandbox, AIOS_PROJECT_ROOT: sandbox, AIOS_WORKSPACE_ROOT: sandbox, AIOS_GATEWAY_STATE_DIR: path.join(sandbox, 'state'), NO_COLOR: '1' };
}
