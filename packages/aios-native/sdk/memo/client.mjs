import { Worker, MessageChannel, receiveMessageOnPort } from 'node:worker_threads';
import { spawnSync } from 'node:child_process';
import { encodeValue, decodeValue, encodeError, decodeError } from './values.mjs';

function environment(input) {
  return Object.fromEntries(Object.entries(input).filter(([, value]) => value !== undefined).map(([key, value]) => [key, String(value)]));
}
function aborted(reason) { const error = new Error(String(reason?.message || reason || 'The operation was aborted')); error.name = 'AbortError'; return error; }

export class NativeMemoClient {
  #worker; #port; #signal; #options; #environment; #pending = new Map(); #sequence = 0; #closed = false; #dispose;
  constructor({ executable, cwd = process.cwd(), environment: env = process.env } = {}) {
    if (typeof executable !== 'string' || !executable) throw new TypeError('Memo native executable is required');
    this.#options = { executable, cwd, environment: environment(env) };
    this.#environment = env;
    const { port1, port2 } = new MessageChannel();
    this.#port = port1; this.#signal = new Int32Array(new SharedArrayBuffer(4));
    this.#worker = new Worker(new URL('./worker-bootstrap.mjs', import.meta.url), {
      workerData: { port: port2, signal: this.#signal.buffer, options: this.#options }, transferList: [port2],
    });
    this.#port.on('message', message => this.#receive(message));
    this.#worker.on('error', error => this.#fail(error));
    this.#worker.on('exit', code => {
      // Worker exit and MessagePort delivery use separate event queues. Consume
      // the terminal message before interpreting an exited transport as failure.
      this.#drain();
      if (!this.#closed) this.#fail(new Error(`Memo transport worker exited (${code})`));
    });
    this.#idle();
  }
  #idle() { if (this.#pending.size === 0 && !this.#dispose) { this.#port.unref(); this.#worker.unref(); } }
  #drain() {
    let incoming;
    while ((incoming = receiveMessageOnPort(this.#port))) this.#receive(incoming.message);
  }
  #live() { this.#port.ref(); this.#worker.ref(); }
  #create(operation, args, options, resolve, reject) {
    if (this.#closed) throw new Error('Memo session is disposed');
    const id = `memo:${++this.#sequence}`, callbacks = new Map();
    const register = fn => { const key = `${id}:function:${callbacks.size + 1}`; callbacks.set(key, fn); return ['function', key]; };
    const record = { id, callbacks, register, resolve, reject, done: false, result: undefined, failure: undefined, cleanup: () => {} };
    const envelope = {
      schemaVersion: 1, kind: 'call', requestId: id, operation,
      workspace: options.workspace ?? this.#options.cwd,
      environment: environment(options.environment ?? this.#environment), arguments: encodeValue(args, register),
    };
    this.#pending.set(id, record); this.#live();
    if (options.signal) {
      const cancel = () => this.#port.postMessage({ envelope: { schemaVersion: 1, kind: 'cancel', requestId: id } });
      options.signal.addEventListener('abort', cancel, { once: true });
      record.cleanup = () => options.signal.removeEventListener('abort', cancel);
    }
    this.#port.postMessage({ envelope });
    return record;
  }
  #settle(record, result, failure) {
    if (record.done) return;
    record.done = true; record.result = result; record.failure = failure; record.cleanup();
    this.#pending.delete(record.id); record.callbacks.clear();
    if (failure) record.reject?.(failure); else record.resolve?.(result);
    this.#idle();
  }
  #resolveHandle(record, kind, id) {
    if (kind !== 'function' || !record.callbacks.has(id)) throw new Error(`Unknown Memo callback handle ${kind}:${id}`);
    return record.callbacks.get(id);
  }
  #receive(message) {
    if (message.kind === 'disposed') { this.#closed = true; this.#dispose?.resolve(); this.#port.close(); return; }
    if (message.kind === 'transport-error') { this.#fail(new Error(message.message)); return; }
    if (message.schemaVersion !== 1 || !['response', 'callback'].includes(message.kind)) { this.#fail(new Error('Invalid Memo response envelope')); return; }
    const record = this.#pending.get(message.requestId);
    if (!record) { this.#fail(new Error('Memo response refers to an inactive request')); return; }
    const resolve = (kind, id) => this.#resolveHandle(record, kind, id);
    if (message.kind === 'callback') {
      let value;
      try {
        const callback = decodeValue(message.handle, resolve), args = decodeValue(message.arguments, resolve);
        value = Reflect.apply(callback, undefined, args);
      } catch (error) { this.#callback(record, message.callbackId, undefined, error); return; }
      if (value && typeof value.then === 'function') Promise.resolve(value).then(result => this.#callback(record, message.callbackId, result), error => this.#callback(record, message.callbackId, undefined, error));
      else this.#callback(record, message.callbackId, value);
      return;
    }
    try {
      if (!message.ok) this.#settle(record, undefined, decodeError(message.error, resolve));
      else this.#settle(record, decodeValue(message.result, resolve));
    } catch (error) { this.#settle(record, undefined, error); }
  }
  #callback(record, callbackId, result, error) {
    if (record.done || this.#closed) return;
    try {
      const envelope = { schemaVersion: 1, kind: 'callback-result', requestId: record.id, callbackId };
      if (error) envelope.error = encodeError(error, record.register); else envelope.result = encodeValue(result, record.register);
      this.#port.postMessage({ envelope });
    } catch (failure) {
      this.#port.postMessage({ envelope: { schemaVersion: 1, kind: 'callback-result', requestId: record.id, callbackId, error: encodeError(failure) } });
    }
  }
  #fail(error) {
    if (this.#closed) return;
    this.#closed = true;
    for (const record of this.#pending.values()) this.#settle(record, undefined, error);
    this.#dispose?.reject(error); this.#port.close(); void this.#worker.terminate();
    Atomics.add(this.#signal, 0, 1); Atomics.notify(this.#signal, 0);
  }
  callSync(operation, args = [], options = {}) {
    if (options.signal?.aborted) throw aborted(options.signal.reason);
    const record = this.#create(operation, args, options);
    while (!record.done) {
      const version = Atomics.load(this.#signal, 0);
      this.#drain();
      if (!record.done) Atomics.wait(this.#signal, 0, version);
    }
    if (record.failure) throw record.failure;
    return record.result;
  }
  call(operation, args = [], options = {}) {
    if (options.signal?.aborted) return Promise.reject(aborted(options.signal.reason));
    return new Promise((resolve, reject) => { try { this.#create(operation, args, options, resolve, reject); } catch (error) { reject(error); } });
  }
  runGui(plan) {
    let started, startupError;
    try { started = this.callSync('memo.v1:gui.start', [plan]); } catch (error) { startupError = error; }
    let stopped = false;
    const kill = (signal = 'SIGTERM') => {
      if (!started || stopped) return;
      this.callSync('memo.v1:gui.kill', [started.id, signal]); stopped = true;
    };
    const sigint = () => kill('SIGINT'), sigterm = () => kill('SIGTERM');
    let promise;
    if (startupError) promise = Promise.reject(startupError);
    else {
      process.once('SIGINT', sigint); process.once('SIGTERM', sigterm);
      promise = this.call('memo.v1:gui.wait', [started.id, {
        stdout: bytes => process.stdout.write(bytes), stderr: bytes => process.stderr.write(bytes),
      }]).then(() => undefined).finally(() => {
        stopped = true; process.off('SIGINT', sigint); process.off('SIGTERM', sigterm);
      });
    }
    promise.kill = kill;
    Object.defineProperty(promise, 'pid', { get() { return started?.pid ?? null; } });
    return promise;
  }
  async dispose() {
    if (this.#closed) return;
    if (this.#dispose) return this.#dispose.promise;
    const record = {}; record.promise = new Promise((resolve, reject) => Object.assign(record, { resolve, reject })); this.#dispose = record;
    for (const pending of this.#pending.values()) this.#port.postMessage({ envelope: { schemaVersion: 1, kind: 'cancel', requestId: pending.id } });
    this.#live(); this.#port.postMessage({ kind: 'dispose' });
    await record.promise;
    await this.#worker.terminate();
  }
}

export function callMemoOneShot({ executable, cwd = process.cwd(), environment: env = process.env }, operation, args = []) {
  const request = { schemaVersion: 1, kind: 'call', requestId: 'one-shot', operation, workspace: cwd, environment: environment(env), arguments: encodeValue(args) };
  const payload = Buffer.from(JSON.stringify(request)), header = Buffer.allocUnsafe(8); header.writeBigUInt64BE(BigInt(payload.length));
  const result = spawnSync(executable, ['memo-api'], { cwd, env: environment(env), input: Buffer.concat([header, payload]), maxBuffer: Infinity, windowsHide: true });
  if (result.error) throw result.error;
  if (result.status !== 0 || result.signal) throw new Error(`Memo one-shot exited code=${result.status} signal=${result.signal || ''}: ${result.stderr}`);
  if (result.stdout.length < 8) throw new Error('Memo one-shot returned an incomplete header');
  const length = result.stdout.readBigUInt64BE();
  if (length !== BigInt(result.stdout.length - 8)) throw new Error('Memo one-shot frame length mismatch');
  const response = JSON.parse(new TextDecoder('utf-8', { fatal: true }).decode(result.stdout.subarray(8)));
  if (response.schemaVersion !== 1 || response.requestId !== 'one-shot' || response.kind !== 'response') throw new Error('Memo one-shot response mismatch');
  if (!response.ok) throw decodeError(response.error);
  return decodeValue(response.result);
}
