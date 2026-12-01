import { spawnSync, spawn, type ChildProcess } from 'node:child_process';
import { mkdtempSync, rmSync } from 'node:fs';
import { tmpdir } from 'node:os';
import path from 'node:path';
import { fileURLToPath } from 'node:url';
import { randomUUID } from 'node:crypto';
import net from 'node:net';
import { Values, type Graph } from './values.js';
// Shared resolver owns hash-bound artifact selection. This package supplies no
// business fallback when its native build is unavailable.
// @ts-ignore shared installation module is ESM JavaScript
import { resolveNativeRuntime } from '../../../../scripts/lib/foundation/platform/native-runtime.mjs';

const root = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '../../../..');
export function binary(): string {
  const result = resolveNativeRuntime(root, { service: 'debug-hub', command: 'debug-hub-api' });
  if (!result) throw new Error('Native Debug runtime unavailable; build or update the native runtime.');
  return result;
}
export function nativeSync(args: string[], input?: unknown): any {
  const result = spawnSync(binary(), args, { windowsHide: true, encoding: 'utf8', input: input === undefined ? undefined : JSON.stringify(input), maxBuffer: 32 * 1024 * 1024 });
  if (result.error) throw result.error;
  if (result.status !== 0) throw new Error(result.stderr.trim() || `Native Debug transport exited ${result.status}`);
  return JSON.parse(result.stdout);
}
type Target = { value: WeakRef<object>; retained?: object };
export class Peer {
  readonly values = new Values();
  private sequence = 0;
  private targets = new Map<string, Target>();
  private owners = new WeakMap<object, string>();
  private pending = new Map<string, { resolve(value: any): void; reject(error: any): void }>();
  private child: ChildProcess;
  private socket: net.Socket;
  private directory: string;
  private rendezvous: string;
  private token = randomUUID();
  private ready: Promise<void>;
  private busy = 0;
  private keepAlive = false;
  private stopped = false;
  private fatal?: Error;
  constructor() {
    this.directory = mkdtempSync(path.join(tmpdir(), 'aios-debug-peer-'));
    this.rendezvous = path.join(this.directory, 'ready.json');
    this.child = spawn(binary(), ['debug-hub-api', 'serve', '--owner', this.token, '--rendezvous', this.rendezvous], {
      windowsHide: true, cwd: tmpdir(), stdio: ['pipe', 'ignore', 'pipe'],
    });
    this.child.on('error', error => this.fail(error));
    let diagnostic = '';
    this.child.stderr!.on('data', bytes => { diagnostic = (diagnostic + bytes).slice(-8192); });
    this.child.once('exit', (code, signal) => {
      if (!this.stopped) this.fail(new Error(diagnostic.trim() || `Native Debug peer exited ${code ?? signal}`));
      rmSync(this.directory, { recursive: true, force: true });
    });
    const endpoint = nativeSync(['debug-hub-api', 'await-ready', '--owner', this.token, '--rendezvous', this.rendezvous]);
    const [host, port] = endpoint.address.split(':');
    if (host !== '127.0.0.1' || endpoint.token !== this.token) throw new Error('Invalid owned Debug rendezvous');
    this.socket = net.connect({ host, port: Number(port) });
    this.ready = new Promise((resolve, reject) => {
      this.socket.once('error', reject);
      this.socket.once('connect', () => { this.send({ type: 'attach' }); });
      const attached = (message: any) => { if (message.type === 'attached') { resolve(); } };
      this.attached = attached;
    });
    let buffer = '';
    this.socket.setEncoding('utf8');
    this.socket.on('data', chunk => {
      buffer += chunk;
      let newline: number;
      while ((newline = buffer.indexOf('\n')) >= 0) {
        const frame = buffer.slice(0, newline); buffer = buffer.slice(newline + 1);
        this.receive(JSON.parse(frame));
      }
    });
    this.socket.on('error', error => this.fail(error));
    process.once('beforeExit', () => {
      this.stopped = true;
      this.child.ref();
      this.child.stdin!.end();
      this.socket.destroy();
    });
    this.child.unref();
    (this.child.stderr as net.Socket).unref?.();
  }
  private attached?: (message: any) => void;
  own(target: object): string { let id = this.owners.get(target); if (!id) { id = `owner:${++this.sequence}`; this.owners.set(target, id); this.targets.set(id, { value: new WeakRef(target) }); } return id; }
  target(id: string): any { const entry = this.targets.get(id); const target = entry?.retained ?? entry?.value.deref(); if (!target) throw new Error('Caller-owned Debug extension is no longer available'); return target; }
  private send(message: any): void { this.socket.write(JSON.stringify({ ...message, token: this.token }) + '\n'); }
  private refs(): void {
    const retained = this.busy > 0 || this.keepAlive;
    if (retained) { this.socket.ref(); (this.child.stdin as net.Socket).ref?.(); }
    else { this.socket.unref(); (this.child.stdin as net.Socket).unref?.(); }
  }
  private fail(error: Error): void { this.fatal = error; for (const p of this.pending.values()) p.reject(error); this.pending.clear(); }
  sync(op: string, body: unknown): any {
    if (this.fatal) throw this.fatal;
    const frame = nativeSync(['debug-hub-api', 'request', '--rendezvous', this.rendezvous], { token: this.token, id: `s:${++this.sequence}`, op, body });
    if (frame.error) throw this.values.failure(frame.error);
    return this.values.decode(frame.value);
  }
  async call(op: string, body: unknown): Promise<any> {
    this.busy++; this.refs();
    try {
      await this.ready;
      if (this.fatal) throw this.fatal;
      const id = `a:${++this.sequence}`;
      return await new Promise((resolve, reject) => { this.pending.set(id, { resolve, reject }); this.send({ id, op, body }); });
    } finally { this.busy--; this.refs(); }
  }
  private receive(message: any): void {
    if (message.type === 'attached') { this.attached?.(message); return; }
    if (message.type === 'status') {
      this.keepAlive = message.keepAlive;
      for (const [id, target] of this.targets) target.retained = message.retain.includes(id) ? target.value.deref() : undefined;
      if (!message.busy && this.busy === 0) this.values.clear();
      this.refs(); return;
    }
    if (message.type === 'response') {
      const entry = this.pending.get(message.id); this.pending.delete(message.id);
      if (message.error) entry?.reject(this.values.failure(message.error));
      else entry?.resolve(this.values.decode(message.value));
      return;
    }
    if (message.type === 'callback') void this.callback(message);
  }
  action(message: any): any {
    if (message.initial) this.values.decode(message.initial);
    const value = this.values.get(message.reference);
    if (message.action === 'listener') return this.target(message.owner).invoke(message.listener, value);
    if (message.action === 'serialize-reference') return JSON.stringify(value);
    throw new Error('Unknown native Debug event action');
  }
  private async callback(message: any): Promise<void> {
    let args: any[] = [];
    const frame: any = { type: 'callbackResult', id: message.id };
    try {
      let result: any;
      switch (message.action) {
        case 'cwd': result = process.cwd(); break;
        case 'serialize': result = JSON.stringify(this.values.decode(message.value), null, message.indent); break;
        case 'set-property': { const target = this.values.decode(message.target); target[message.key] = this.values.decode(message.value); result = target; break; }
        case 'method': {
          args = message.arguments.map((g: Graph) => this.values.decode(g));
          const target = this.target(message.owner);
          result = await Reflect.apply(target[message.method], target, args);
          break;
        }
        case 'event-emit': result = this.target(message.owner).emit('log', this.values.decode(message.value)); break;
        case 'error-describe': { const error = this.values.get(message.reference); result = error instanceof Error ? error.message : String(error); break; }
        default: result = this.action(message); break;
      }
      frame.value = this.values.encode(result);
      frame.arguments = args.map(arg => this.values.encode(arg));
    } catch (error) { frame.error = this.values.error(error); }
    this.send(frame);
  }
}
let current: Peer | undefined;
export function peer(): Peer { return current ??= new Peer(); }
