import { execFile } from 'node:child_process';
import { randomUUID } from 'node:crypto';
import path from 'node:path';
import { fileURLToPath } from 'node:url';
import { withLitebox } from './litebox.mjs';

const adapter = fileURLToPath(new URL('./node-child.mjs', import.meta.url));

function parseReply(stdout, id) {
  let data;
  try { data = JSON.parse(stdout); } catch { throw new Error('plugin-invalid-response'); }
  if (data?.id !== id || data.jsonrpc !== '2.0') throw new Error('plugin-invalid-response');
  if (data.error) {
    const known = ['plugin-permission-denied', 'plugin-inbox-limit', 'plugin-output-limit'];
    throw new Error(known.includes(data.error.message) ? data.error.message : 'plugin-execution-failed');
  }
  const { output, inbox = '' } = data.result || {};
  if (typeof output !== 'string' || typeof inbox !== 'string' ||
      Buffer.byteLength(output) > 65536 || Buffer.byteLength(inbox) > 1024) throw new Error('plugin-invalid-response');
  return { output, inbox };
}

export function runRpcPlugin(plugin, input) {
  const id = randomUUID();
  const params = { input, permissions: plugin.permissions };
  const invoke = (file, args, cwd, normalize) => new Promise((resolve, reject) => {
    const proc = execFile(file, args, {
      cwd, windowsHide: true, shell: false, timeout: 5000, killSignal: 'SIGKILL',
      env: {}, maxBuffer: 512 * 1024, encoding: 'utf8',
    }, (error, stdout) => {
      if (error) return reject(new Error(error.killed ? 'plugin-timeout' : 'plugin-crashed'));
      try { resolve(parseReply(normalize ? normalize(stdout) : stdout, id)); } catch (err) { reject(err); }
    });
    proc.stdin.on('error', () => {});
    proc.stdin.end(JSON.stringify({ jsonrpc: '2.0', id, method: 'run', params }) + '\n');
  });
  if (plugin.runtime === 'litebox-v1') return withLitebox(Buffer.from(plugin.module, 'base64'), invoke);
  if (plugin.runtime !== 'node-v1') throw new Error('plugin-runtime-unsupported');
  params.module = plugin.module;
  return invoke(process.execPath, ['--permission', '--no-addons', '--max-old-space-size=48', adapter], path.dirname(adapter));
}
