import fs from 'node:fs';
import path from 'node:path';
import {spawn} from 'node:child_process';
import assert from 'node:assert/strict';
import {approvedTemp, bind} from '../artifact.mjs';

export function isolatedEnv(sandbox) {
  const env = {};
  for (const key of ['SystemRoot', 'WINDIR', 'COMSPEC', 'PATHEXT']) if (process.env[key]) env[key] = process.env[key];
  return {...env, PATH: path.join(sandbox, 'no-executables'), HOME: path.join(sandbox, 'home'), USERPROFILE: path.join(sandbox, 'home'),
    TEMP: sandbox, TMP: sandbox, TMPDIR: sandbox, AIOS_HOME: path.join(sandbox, 'state'), AIOS_PROJECT_STATE_DIR: path.join(sandbox, 'state'),
    AIOS_PROJECT_ROOT: path.join(sandbox, 'workspace'), AIOS_WORKSPACE_ROOT: path.join(sandbox, 'workspace'),
    APPDATA: path.join(sandbox, 'home/AppData/Roaming'), LOCALAPPDATA: path.join(sandbox, 'home/AppData/Local'), NO_COLOR: '1',
    GOTOOLCHAIN: 'local', GOPROXY: 'off', GOSUMDB: 'off', GOWORK: 'off'};
}
export function prepareEnvironment(sandbox) {
  for (const name of ['home/AppData/Roaming', 'home/AppData/Local']) fs.mkdirSync(path.join(sandbox, name), {recursive: true});
}

export async function runOwned(executable, args, {sandbox, cwd, env, timeoutMs = 15000, input = ''}) {
  assert.equal(process.platform, 'win32', 'Windows Job owner required for this admitted target');
  assert.ok(path.resolve(sandbox).toLowerCase().startsWith(path.resolve(approvedTemp).toLowerCase() + path.sep));
  const original = bind(executable), operation = fs.mkdtempSync(path.join(sandbox, 'operation-'));
  // 中文注释：PS5 无 BOM 的多字节注释曾吞掉下一行分配；固定 ASCII，且目标仅在确认入 Job 后放行。
  assert.ok(fs.readFileSync(path.join(import.meta.dirname, 'owned-job.ps1')).every(byte => byte < 128), 'PowerShell owner source must be ASCII');
  const file = name => path.join(operation, name);
  const ownerNode = bind(process.execPath), worker = bind(path.join(import.meta.dirname, 'worker.mjs'));
  const spec = {executable: original.path, args, cwd, env, timeoutMs, maxOutputBytes: 1048576, ownerNode: ownerNode.path, worker: worker.path,
    ready: file('ready.json'), targetStart: file('target-start.json'), targetResult: file('target.json'), input: file('stdin'), output: file('stdout'), error: file('stderr'), result: file('result.json')};
  fs.writeFileSync(spec.input, input, {flag: 'wx'}); fs.writeFileSync(file('spec.json'), JSON.stringify(spec), {flag: 'wx'});
  const ownerHome = file('owner-profile'); fs.mkdirSync(ownerHome);
  const shell = path.join(process.env.SystemRoot, 'System32/WindowsPowerShell/v1.0/powershell.exe');
  const child = spawn(shell, ['-NoProfile', '-NonInteractive', '-File', path.join(import.meta.dirname, 'owned-job.ps1'), '-Spec', file('spec.json')],
    {cwd: operation, env: {...env, TEMP: operation, TMP: operation, TMPDIR: operation, HOME: ownerHome, USERPROFILE: ownerHome,
      APPDATA: path.join(ownerHome, 'AppData/Roaming'), LOCALAPPDATA: path.join(ownerHome, 'AppData/Local')},
      shell: false, windowsHide: true, stdio: ['ignore', 'pipe', 'pipe']});
  let stdout = '', stderr = '', spawnError = null, wrapperLimit = false;
  child.stdout.on('data', bytes => {stdout += String(bytes); if (Buffer.byteLength(stdout) > 1048576) {wrapperLimit = true; child.kill();}});
  child.stderr.on('data', bytes => {stderr += String(bytes); if (Buffer.byteLength(stderr) > 1048576) {wrapperLimit = true; child.kill();}});
  child.on('error', error => {spawnError = {name: error.name, code: error.code, message: error.message};});
  let watchdog = false;
  const timer = setTimeout(() => {watchdog = true; child.kill();}, timeoutMs + 15000);
  const closed = await new Promise(resolve => child.once('close', (exitCode, signal) => resolve({exitCode, signal})));
  clearTimeout(timer);
  const wrapper = {pid: child.pid, ...closed, stdout, stderr, readersClosed: child.stdout.destroyed && child.stderr.destroyed};
  if (spawnError || watchdog || wrapperLimit || closed.exitCode !== 0 || !fs.existsSync(spec.result))
    return {executable: original, argv: args, cwd, exitCode: null, signal: closed.signal, stdout: '', stderr: '', joined: false,
      readersClosed: wrapper.readersClosed, spawnError: spawnError || {message: 'job owner did not produce settlement proof'}, timedOut: watchdog, outputLimit: wrapperLimit, wrapper, operation};
  const result = JSON.parse(fs.readFileSync(spec.result, 'utf8').replace(/^\ufeff/u, ''));
  const targetStart = fs.existsSync(spec.targetStart) ? JSON.parse(fs.readFileSync(spec.targetStart)) : {targetPID: null};
  const target = fs.existsSync(spec.targetResult) ? JSON.parse(fs.readFileSync(spec.targetResult)) : {exitCode: null, signal: null, targetPID: targetStart.targetPID, spawnError: {message: 'target completion absent'}};
  const rawOut = fs.existsSync(spec.output) ? fs.readFileSync(spec.output) : Buffer.alloc(0), rawErr = fs.existsSync(spec.error) ? fs.readFileSync(spec.error) : Buffer.alloc(0);
  const value = {...result, ...target, executable: original, argv: args, cwd, stdout: rawOut.toString('utf8'), stderr: rawErr.toString('utf8'),
    stdoutBase64: rawOut.toString('base64'), stderrBase64: rawErr.toString('base64'), spawnError: result.infrastructureError ? {message: result.infrastructureError} : target.spawnError,
    joined: result.jobJoined && result.primaryJoined && wrapper.readersClosed, readersClosed: wrapper.readersClosed, wrapper, operation, ownerNode, worker, targetStart};
  value.outputLimit ||= rawOut.length > spec.maxOutputBytes || rawErr.length > spec.maxOutputBytes;
  assert.equal(bind(executable).sha256, original.sha256, 'executable changed during owned execution');
  assert.equal(bind(ownerNode.path).sha256, ownerNode.sha256); assert.equal(bind(worker.path).sha256, worker.sha256);
  return value;
}
