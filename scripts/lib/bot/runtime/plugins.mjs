import fs from 'node:fs';
import path from 'node:path';
import { createHash } from 'node:crypto';
import { execFile } from 'node:child_process';
import { fileURLToPath } from 'node:url';
import { newId, nowIso } from '../store.mjs';
import { runRpcPlugin } from './backends/rpc.mjs';
import { liteboxStatus, guestFormat } from './backends/litebox.mjs';

const child = fileURLToPath(new URL('./plugin-child.mjs', import.meta.url));
const validId = id => typeof id === 'string' && /^[a-z][a-z0-9-]{0,47}$/.test(id);
let active = 0;

function directory(root) {
  const dir = path.join(root, 'trusted-wasm');
  const stat = fs.lstatSync(dir, { throwIfNoEntry: false });
  if (stat && !stat.isDirectory()) throw new Error('invalid-plugin-directory');
  return dir;
}

function inspect(bytes) {
  const plugin = JSON.parse(bytes.toString('utf8'));
  if (!validId(plugin.id) || !['wasm-v1', 'node-v1', 'litebox-v1'].includes(plugin.runtime) || !Array.isArray(plugin.permissions) ||
      plugin.permissions.some(grant => grant !== 'inbox.write') || typeof plugin.module !== 'string' ||
      !plugin.module) throw new Error('invalid-plugin-manifest');
  const binary = Buffer.from(plugin.module, 'base64');
  if (binary.toString('base64') !== plugin.module) throw new Error('invalid-plugin-encoding');
  if (plugin.runtime === 'wasm-v1' && !plugin.module.startsWith('AGFzbQ')) throw new Error('invalid-plugin-manifest');
  if (plugin.runtime === 'litebox-v1') guestFormat(binary);
  if (plugin.runtime === 'node-v1') new TextDecoder('utf8', { fatal: true }).decode(binary);
  return { id: plugin.id, runtime: plugin.runtime, permissions: plugin.permissions,
    sha256: createHash('sha256').update(bytes).digest('hex'), module: plugin.module };
}

function read(file) {
  const stat = fs.lstatSync(file);
  if (!stat.isFile() || stat.size > 24 * 1024 * 1024) throw new Error('invalid-plugin-file');
  return fs.readFileSync(file);
}

function load(root, id) {
  if (!validId(id)) throw new Error('invalid-plugin-id');
  const dir = directory(root);
  const sha = read(path.join(dir, id + '.pin')).toString();
  if (!/^[a-f0-9]{64}$/.test(sha)) throw new Error('invalid-trust-pin');
  const plugin = inspect(read(path.join(dir, sha + '.json')));
  if (plugin.sha256 !== sha || plugin.id !== id) throw new Error('plugin-integrity-failed');
  return plugin;
}

function summary({ id, permissions, runtime, sha256, module }) {
  if (runtime === 'litebox-v1') return { id, permissions, runtime, sha256, format: guestFormat(Buffer.from(module, 'base64')) };
  if (runtime === 'node-v1') return { id, permissions, runtime, sha256, warning: 'Trusted Node.js only. Network access is possible.' };
  return { id, permissions, runtime, sha256 };
}

export function listPlugins(root) {
  const dir = directory(root);
  if (!fs.existsSync(dir)) return [];
  return fs.readdirSync(dir).filter(name => name.endsWith('.pin')).map(name => {
    const id = name.slice(0, -4);
    try { return summary(load(root, id)); }
    catch { return { id, disabled: true, error: 'plugin-integrity-failed' }; }
  });
}

function execute(plugin, input) {
  if (plugin.runtime !== 'wasm-v1') return runRpcPlugin(plugin, input);
  return new Promise((resolve, reject) => {
    const proc = execFile(process.execPath, [
      '--max-old-space-size=48', '--wasm-max-mem-pages=256', child,
    ], { windowsHide: true, timeout: 3000, killSignal: 'SIGKILL', maxBuffer: 512 * 1024,
      env: {}, cwd: path.dirname(child) }, (error, stdout) => {
      if (error) return reject(new Error(error.killed ? 'plugin-timeout' : 'plugin-crashed'));
      try { resolve(JSON.parse(stdout)); } catch { reject(new Error('plugin-invalid-response')); }
    });
    proc.stdin.on('error', () => {});
    proc.stdin.end(JSON.stringify({ module: plugin.module, permissions: plugin.permissions, input }));
  });
}

export async function runPlugin(root, id, input = '', store) {
  if (active >= 2) throw new Error('plugins-busy');
  if (typeof input !== 'string' || Buffer.byteLength(input) > 65536) throw new Error('invalid-plugin-input');
  active++;
  try {
    const plugin = load(root, id);
    const result = await execute(plugin, input);
    if (result.error) throw new Error(result.error);
    if (result.inbox) {
      if (!plugin.permissions.includes('inbox.write')) throw new Error('plugin-permission-denied');
      if (!store) throw new Error('inbox-requires-bot-ui');
      store.state.inbox.push({ id: newId('inbox'), kind: 'plugin', title: id, body: store.redact(result.inbox),
        status: 'open', read: false, createdAt: nowIso() });
    }
    store?.audit('plugin-completed', { id, sha256: plugin.sha256 });
    return result.output;
  } catch (error) {
    const reason = error.message.startsWith('plugin-') ? error.message : 'plugin-unavailable';
    store?.audit('plugin-denied', { id, reason });
    throw new Error(reason);
  } finally {
    active--;
    store?.save();
  }
}

export async function pluginCommand(action = 'list', flags, root) {
  if (action === 'pack') {
    if (typeof flags.file !== 'string' || typeof flags.out !== 'string') throw new Error('expected --file and --out');
    const bytes = Buffer.from(JSON.stringify({
      id: flags.id, runtime: flags.runtime, permissions: flags.inbox === true ? ['inbox.write'] : [],
      module: read(flags.file).toString('base64'),
    }));
    if (bytes.length > 24 * 1024 * 1024) throw new Error('plugin-bundle-too-large');
    const plugin = inspect(bytes);
    fs.writeFileSync(flags.out, bytes, { flag: 'wx', mode: 0o600 });
    return summary(plugin);
  }
  if (action === 'runtimes') return { runtimes: {
    'wasm-v1': { available: true },
    'node-v1': { available: process.allowedNodeEnvironmentFlags.has('--permission'), networkIsolated: false },
    'litebox-v1': liteboxStatus(),
  } };
  const dir = directory(root);
  if (action === 'list') return { plugins: listPlugins(root) };
  if (action === 'run') return { output: await runPlugin(root, flags.id, flags.input) };
  if (action === 'remove' && validId(flags.id)) {
    fs.unlinkSync(path.join(dir, flags.id + '.pin'));
    return { removed: flags.id };
  }
  if (!['inspect', 'install'].includes(action) || typeof flags.file !== 'string') throw new Error('expected plugin action and file');
  const bytes = read(flags.file);
  const plugin = inspect(bytes);
  if (action === 'inspect') return summary(plugin);
  if (flags.trust !== plugin.sha256) throw new Error('plugin-trust-required: inspect first, then --trust SHA256');
  fs.mkdirSync(dir, { recursive: true, mode: 0o700 });
  const target = path.join(dir, plugin.sha256 + '.json');
  if (!fs.existsSync(target)) fs.writeFileSync(target, bytes, { mode: 0o600, flag: 'wx' });
  if (!read(target).equals(bytes)) throw new Error('plugin-integrity-failed');
  fs.writeFileSync(path.join(dir, plugin.id + '.pin'), plugin.sha256, { mode: 0o600, flag: 'wx' });
  return summary(plugin);
}
