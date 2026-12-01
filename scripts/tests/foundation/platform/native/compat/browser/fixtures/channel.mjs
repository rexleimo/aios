import assert from 'node:assert/strict';
import { once } from 'node:events';
import { StringDecoder } from 'node:string_decoder';

export class Channel {
  constructor(child) {
    this.child = child;
    this.frames = [];
    this.pending = new Map();
    this.trace = [];
    this.buffer = '';
    this.failure = undefined;
    this.exited = child.exitCode !== null || child.signalCode !== null;
    this.closed = child.browserTestClosed ?? once(child, 'close');
    child.stdin.on('error', error => this.fail(error));
    if (this.exited) {
      this.exit = { code: child.exitCode, signal: child.signalCode };
      this.failure = Object.assign(new Error(`browser command exited ${child.exitCode}/${child.signalCode}`), {
        code: 'PUBLIC_ENDPOINT_EXITED', outcome: this.exit,
      });
    }
    const decoder = new StringDecoder('utf8');
    child.stdout.on('data', chunk => this.receive(decoder.write(Buffer.from(chunk))));
    this.receive(decoder.write(Buffer.concat(child.browserTestCapture?.stdout ?? [])));
    child.once('error', error => this.fail(error));
    child.once('exit', (code, signal) => {
      this.exited = true;
      this.exit = { code, signal };
      this.fail(Object.assign(new Error(`browser command exited ${code}/${signal}`), {
        code: 'PUBLIC_ENDPOINT_EXITED', outcome: this.exit,
      }));
    });
  }

  fail(error) {
    this.failure ??= error;
    for (const waiter of this.pending.values()) waiter.reject(error);
    this.pending.clear();
  }

  receive(chunk) {
    this.buffer += chunk;
    for (;;) {
      const end = this.buffer.indexOf('\n');
      if (end < 0) return;
      const line = this.buffer.slice(0, end).replace(/\r$/, '');
      this.buffer = this.buffer.slice(end + 1);
      let frame;
      try { frame = JSON.parse(line); }
      catch (cause) { this.fail(new Error('non-JSON product stdout', { cause })); return; }
      this.frames.push(frame);
      this.trace.push({ direction: 'from-product', frame });
      const key = JSON.stringify(frame.id);
      const waiter = this.pending.get(key);
      if (waiter) {
        this.pending.delete(key);
        waiter.resolve(frame);
      }
    }
  }

  raw(text) {
    assert.equal(this.child.stdin.writable, true, 'public stdin writable');
    this.trace.push({ direction: 'to-product', raw: text });
    this.child.stdin.write(text);
  }

  send(frame) { this.raw(JSON.stringify(frame) + '\n'); }

  request(id, method, params, timeout = 10000) {
    if (this.failure) return Promise.reject(this.failure);
    const key = JSON.stringify(id);
    assert.equal(this.pending.has(key), false, 'fixture ID must be unique while waiting');
    return new Promise((resolve, reject) => {
      const timer = setTimeout(() => {
        this.pending.delete(key);
        reject(Object.assign(new Error(`public response timeout: ${method}`), { code: 'FIXTURE_TIMEOUT' }));
      }, timeout);
      this.pending.set(key, {
        resolve: value => { clearTimeout(timer); resolve(value); },
        reject: error => { clearTimeout(timer); reject(error); },
      });
      try { this.send({ jsonrpc: '2.0', id, method, ...(params === undefined ? {} : { params }) }); }
      catch (error) { clearTimeout(timer); this.pending.delete(key); reject(error); }
    });
  }

  async initialize(version = '2025-11-25', id = 'init') {
    const response = await this.request(id, 'initialize', {
      protocolVersion: version,
      capabilities: {},
      clientInfo: { name: 'browser-native-public-acceptance', version: '1.0.0' },
    });
    assert.deepEqual(response, {
      jsonrpc: '2.0', id,
      result: {
        protocolVersion: ['2025-11-25', '2025-06-18', '2025-03-26', '2024-11-05', '2024-10-07'].includes(version)
          ? version : '2025-11-25',
        capabilities: { tools: {} },
        serverInfo: { name: 'aios-browser-mcp', version: '1.0.0' },
      },
    });
    this.send({ jsonrpc: '2.0', method: 'notifications/initialized' });
    return response;
  }

  async tool(id, name, args = {}, timeout = 40000) {
    const frame = await this.request(id, 'tools/call', { name, arguments: args }, timeout);
    assert.equal(frame.error, undefined, 'tool domain errors use text content');
    assert.equal(frame.result.content.length, 1);
    assert.equal(frame.result.content[0].type, 'text');
    return { value: JSON.parse(frame.result.content[0].text), isError: frame.result.isError, frame };
  }

  async close() {
    const closed = this.closed;
    if (!this.exited) this.child.stdin.end();
    await Promise.race([
      closed,
      new Promise((_, reject) => {
        const timer = setTimeout(() => reject(Object.assign(new Error('owned command did not join at EOF'), {
          code: 'CLEANUP_BLOCKED',
        })), 10000);
        closed.then(() => clearTimeout(timer), () => clearTimeout(timer));
      }),
    ]);
    return this.exit;
  }
}
