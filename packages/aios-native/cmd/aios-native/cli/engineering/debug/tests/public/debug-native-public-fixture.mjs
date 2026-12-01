// Owned IO boundary. No shell, builder, Node business process or product writes.
import fs from 'node:fs';
import path from 'node:path';
import os from 'node:os';
import crypto from 'node:crypto';
import { spawn } from 'node:child_process';
import { nativeRoot, hash, bind, within, verifyBindings } from '../../../../../../../../../.aios/planning/go-native/debug-native-public-files.mjs';

export function isolatedEnvironment(directory) {
  const env = {};
  for (const key of ['SystemRoot', 'SYSTEMROOT', 'WINDIR']) if (process.env[key]) env[key] = process.env[key];
  return { ...env, PATH: path.join(directory, 'no-node-path'), HOME: path.join(directory, 'home'), USERPROFILE: path.join(directory, 'home'),
    APPDATA: path.join(directory, 'state/appdata'), LOCALAPPDATA: path.join(directory, 'state/localappdata'), XDG_STATE_HOME: path.join(directory, 'state'), XDG_CONFIG_HOME: path.join(directory, 'config'), XDG_CACHE_HOME: path.join(directory, 'cache'),
    TEMP: path.join(directory, 'tmp'), TMP: path.join(directory, 'tmp'), TMPDIR: path.join(directory, 'tmp'), TZ: 'UTC',
    AIOS_WORKSPACE_ROOT: path.join(directory, 'workspace'), REXCIL_HOME: path.join(directory, 'state/rexcil'), NO_PROXY: '*', HTTP_PROXY: '', HTTPS_PROXY: '' };
}
export function freshOwned() {
  const approved = process.platform === 'win32' ? 'C:/Users/Administrator/AppData/Local/Temp/opencode' : os.tmpdir();
  const directory = fs.mkdtempSync(path.join(approved, 'debug-native-public-'));
  const token = crypto.randomUUID(), marker = path.join(directory, '.debug-public-owner.json');
  fs.writeFileSync(marker, JSON.stringify({ token, directory, pid: process.pid }), { flag: 'wx' });
  const environment = isolatedEnvironment(directory), children = [];
  for (const value of Object.values(environment)) if (typeof value === 'string' && within(directory, value)) fs.mkdirSync(value, { recursive: true });
  const cwd = path.join(directory, 'cwd'); fs.mkdirSync(cwd);
  return { directory, token, marker, environment, cwd, children, copies: [] };
}
export function copyProduction(owned, admission) {
  for (const entry of [admission.binary, admission.manifest, ...admission.dependencies]) {
    if (!within(nativeRoot, entry.path)) throw Error('copy source outside admitted native bundle');
    const destination = path.join(owned.directory, 'native', path.relative(nativeRoot, entry.path));
    if (!within(owned.directory, destination)) throw Error('copy escaped owned root');
    const bytes = fs.readFileSync(entry.path);
    if (hash(bytes) !== entry.sha256) throw Error('copy source changed');
    fs.mkdirSync(path.dirname(destination), { recursive: true });
    fs.writeFileSync(destination, bytes, { flag: 'wx', mode: 0o755 });
    if (bind(destination).sha256 !== entry.sha256) throw Error('copy bytes mismatch');
    owned.copies.push({ ...bind(destination), source: entry.path });
  }
  const icu = admission.manifest.value.nativeDependencies?.icu;
  if (icu) owned.environment.AIOS_ICU_LIBRARY_DIR = path.dirname(path.join(owned.directory, 'native', icu.manifest));
  return path.join(owned.directory, 'native', path.basename(admission.binary.path));
}
export function decodeStdout(bytes) {
  const frames = [], invalid = [], text = bytes.toString('utf8');
  const lines = text.split('\n');
  const finalTail = lines.pop();
  for (const raw of lines) {
    const line = raw.endsWith('\r') ? raw.slice(0, -1) : raw;
    try { frames.push(JSON.parse(line)); } catch { invalid.push(line); }
  }
  return { frames, invalid, finalTail, utf8Stable: Buffer.from(text, 'utf8').equals(bytes) };
}
export async function runNative(owned, executable, args, input) {
  if (!owned.copies.some(entry => entry.path === executable && path.basename(entry.path) === (process.platform === 'win32' ? 'aios-native.exe' : 'aios-native'))) throw Error('only byte-bound production copy may execute');
  const record = { command: { executable, args, cwd: owned.cwd }, startedAt: new Date().toISOString(), joined: false, shell: false,
    environment: { ...owned.environment }, inputSha256: hash(input), inputBase64: Buffer.from(input).toString('base64') };
  const stdout = [], stderr = []; let total = 0, timedOut = false, infrastructureError;
  const child = spawn(executable, args, { cwd: owned.cwd, env: owned.environment, shell: false, windowsHide: true, stdio: ['pipe', 'pipe', 'pipe'] });
  const row = { child, record }; owned.children.push(row);
  const closed = new Promise(resolve => {
    child.once('error', error => { infrastructureError = { code: error.code, message: error.message }; });
    child.once('close', (code, signal) => { record.exitCode = code; record.signal = signal; record.joined = true; resolve(); });
  });
  row.closed = closed;
  for (const [stream, collection] of [[child.stdout, stdout], [child.stderr, stderr]]) stream.on('data', bytes => {
    total += bytes.length;
    if (total <= 4 * 1024 * 1024) collection.push(Buffer.from(bytes));
    else { infrastructureError = { code: 'FIXTURE_CAPTURE_LIMIT', message: 'bounded fixture output exceeded' }; child.kill('SIGKILL'); }
  });
  child.stdin.on('error', error => {
    record.stdinError = { code: error.code, message: error.message };
    if (!['EPIPE', 'ERR_STREAM_DESTROYED'].includes(error.code)) infrastructureError = record.stdinError;
  });
  record.pid = child.pid ?? null;
  child.stdin.end(input);
  let deadline;
  await Promise.race([closed, new Promise(resolve => { deadline = setTimeout(() => { timedOut = true; child.kill('SIGKILL'); resolve(); }, 15000); })]);
  clearTimeout(deadline);
  if (!record.joined) {
    let joinTimer;
    await Promise.race([closed, new Promise(resolve => { joinTimer = setTimeout(resolve, 5000); })]);
    clearTimeout(joinTimer);
  }
  if (!record.joined) { child.stdin.destroy(); child.stdout.destroy(); child.stderr.destroy(); child.unref(); }
  const out = Buffer.concat(stdout), err = Buffer.concat(stderr);
  Object.assign(record, { endedAt: new Date().toISOString(), timedOut, infrastructureError: infrastructureError || null,
    stdout: out.toString('utf8'), stdoutBase64: out.toString('base64'), stdoutSha256: hash(out), stderr: err.toString('utf8'), stderrBase64: err.toString('base64'), stderrSha256: hash(err) });
  return record;
}
export function checkCopiedBytes(owned) {
  verifyBindings(owned.copies);
  for (const entry of owned.copies) if (bind(entry.source).sha256 !== entry.sha256) throw Error('original native bundle changed');
  return owned.copies.map(entry => ({ ...entry, stable: true }));
}
export async function cleanupOwned(owned) {
  const errors = [];
  for (const { child, record } of owned.children) if (!record.joined) {
    child.kill('SIGKILL'); errors.push(`unjoined owned child: ${record.pid}`);
  }
  const owner = JSON.parse(fs.readFileSync(owned.marker, 'utf8'));
  if (owner.token !== owned.token || owner.directory !== owned.directory || owner.pid !== process.pid) throw Error('owned cleanup marker changed');
  if (errors.length) return { directory: owned.directory, removed: false, children: owned.children.map(row => row.record), errors };
  fs.rmSync(owned.directory, { recursive: true, force: false });
  return { directory: owned.directory, removed: !fs.existsSync(owned.directory), children: owned.children.map(row => ({ pid: row.record.pid, joined: row.record.joined })), errors: [] };
}
