import assert from 'node:assert/strict';
import { spawn, spawnSync } from 'node:child_process';
import path from 'node:path';
import { fileURLToPath } from 'node:url';
import { resolveNativeRuntime } from '../../../../lib/foundation/platform/native-runtime.mjs';

export const root = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '../../../../..');
export const binary = resolveNativeRuntime(root, { service: 'shell', command: 'cli', completeArtifact: true });
const cleanups = new WeakMap();

export function cleanup(t, action) {
  if (!cleanups.has(t)) {
    cleanups.set(t, []);
    t.after(async () => {
      const errors = [];
      for (const dispose of cleanups.get(t).reverse()) {
        try { await dispose(); } catch (error) { errors.push(error); }
      }
      if (errors.length) throw new AggregateError(errors, 'Native test cleanup failed');
    });
  }
  cleanups.get(t).push(action);
}

class Connection {
  constructor({ command = binary, args = ['shell'], cwd, env } = {}) {
    this.pending = new Map();
    this.buffer = '';
    this.stderr = '';
    this.child = spawn(command, args, { cwd, env, stdio: ['pipe', 'pipe', 'pipe'], windowsHide: true });
    this.closed = new Promise(resolve => this.child.once('close', code => {
      this.rejectPending(new Error(`MCP closed with code ${code}; ${this.stderr}`));
      resolve(code);
    }));
    this.child.stdout.setEncoding('utf8');
    this.child.stderr.setEncoding('utf8');
    this.child.stderr.on('data', data => { this.stderr = (this.stderr + data).slice(-2048); });
    this.child.on('error', error => this.rejectPending(error));
    this.child.stdin.on('error', error => this.rejectPending(error));
    this.child.stdout.on('data', data => {
      this.buffer += data;
      let end;
      while ((end = this.buffer.indexOf('\n')) >= 0) {
        const line = this.buffer.slice(0, end);
        this.buffer = this.buffer.slice(end + 1);
        try {
          const response = JSON.parse(line);
          const pending = this.pending.get(response.id);
          if (pending) {
            this.pending.delete(response.id);
            pending.resolve(response);
          }
        } catch (error) {
          this.rejectPending(error);
        }
      }
    });
  }

  rejectPending(error) {
    for (const pending of this.pending.values()) pending.reject(error);
    this.pending.clear();
  }

  request(id, method, params = {}) {
    return new Promise((resolve, reject) => {
      if (this.pending.has(id)) return reject(new Error('Duplicate test request ID'));
      const timer = setTimeout(() => {
        this.pending.delete(id);
        reject(new Error(`Native MCP ${method} timed out; ${this.stderr}`));
      }, 10_000);
      this.pending.set(id, {
        resolve: value => { clearTimeout(timer); resolve(value); },
        reject: error => { clearTimeout(timer); reject(error); },
      });
      this.send({ jsonrpc: '2.0', id, method, params });
    });
  }

  send(message) {
    this.child.stdin.write(`${JSON.stringify(message)}\n`);
  }

  async close() {
    if (!this.child.stdin.destroyed && !this.child.stdin.writableEnded) this.child.stdin.end();
    let timer;
    let code;
    try {
      code = await Promise.race([this.closed, new Promise(resolve => { timer = setTimeout(() => resolve('timeout'), 5000); })]);
    } finally {
      clearTimeout(timer);
    }
    if (code === 'timeout') {
      if (process.platform === 'win32') {
        spawnSync('taskkill', ['/PID', String(this.child.pid), '/T', '/F'], { windowsHide: true, stdio: 'ignore' });
      } else {
        this.child.kill('SIGKILL');
      }
      throw new Error('Native MCP failed to stop after EOF');
    }
  }
}

export function connect(t, options) {
  const connection = new Connection(options);
  cleanup(t, () => connection.close());
  return connection;
}

export function text(response) {
  assert.equal(response.error, undefined, JSON.stringify(response));
  return response.result.content.map(item => item.text).join('\n');
}
