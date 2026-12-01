import { workerData } from 'node:worker_threads';
import { spawn } from 'node:child_process';

const { port, signal, options } = workerData;
const state = new Int32Array(signal);
let failed = false, disposing = false, stderr = '';
const header = Buffer.allocUnsafe(8);
let headerBytes = 0, payload = null, payloadBytes = 0;
const child = spawn(options.executable, ['memo-api', '--session'], {
  cwd: options.cwd, env: options.environment, windowsHide: true, stdio: ['pipe', 'pipe', 'pipe'],
});
function post(message) { port.postMessage(message); Atomics.add(state, 0, 1); Atomics.notify(state, 0); }
function fail(error) {
  if (failed) return;
  failed = true;
  post({ kind: 'transport-error', message: String(error?.message || error) });
  child.stdin.destroy();
  if (!child.killed) child.kill();
}
function write(envelope) {
  const payload = Buffer.from(JSON.stringify(envelope), 'utf8');
  const header = Buffer.allocUnsafe(8); header.writeBigUInt64BE(BigInt(payload.length));
  child.stdin.write(header); child.stdin.write(payload);
}
child.on('error', fail);
child.stdin.on('error', fail);
child.stdout.on('error', fail);
child.stderr.setEncoding('utf8');
child.stderr.on('data', chunk => { stderr += chunk; });
child.stdout.on('data', chunk => {
  try {
    let offset = 0;
    while (offset < chunk.length) {
      if (payload === null) {
        const width = Math.min(8 - headerBytes, chunk.length - offset);
        chunk.copy(header, headerBytes, offset, offset + width); headerBytes += width; offset += width;
        if (headerBytes < 8) continue;
        const length = header.readBigUInt64BE();
        if (length > BigInt(Number.MAX_SAFE_INTEGER)) throw new Error('Memo frame length cannot be represented');
        payload = Buffer.allocUnsafe(Number(length)); payloadBytes = 0;
      }
      const width = Math.min(payload.length - payloadBytes, chunk.length - offset);
      chunk.copy(payload, payloadBytes, offset, offset + width); payloadBytes += width; offset += width;
      if (payloadBytes === payload.length) {
        const text = new TextDecoder('utf-8', { fatal: true }).decode(payload);
        post(JSON.parse(text)); payload = null; payloadBytes = 0; headerBytes = 0;
      }
    }
  } catch (error) { fail(error); }
});
child.on('close', (code, stoppedBy) => {
  if (disposing && code === 0 && !stoppedBy && payload === null && headerBytes === 0) post({ kind: 'disposed' });
  else fail(new Error(`Memo child exited code=${code} signal=${stoppedBy || ''}${stderr ? `: ${stderr}` : ''}`));
  port.close();
});
port.on('message', message => {
  if (message.kind === 'dispose') {
    disposing = true;
    child.stdin.end();
    return;
  }
  if (failed || disposing) { post({ kind: 'transport-error', message: 'Memo child is closed' }); return; }
  try { write(message.envelope); } catch (error) { fail(error); }
});
