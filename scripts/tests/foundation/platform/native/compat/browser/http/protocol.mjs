import assert from 'node:assert/strict';
import net from 'node:net';
import { once } from 'node:events';
import { randomUUID } from 'node:crypto';
import { gzipSync, deflateSync, brotliCompressSync } from 'node:zlib';
import { peer } from '../fixtures/browser.mjs';

async function unusedPort() {
  const server = net.createServer();
  server.listen(0, '127.0.0.1');
  await once(server, 'listening');
  const port = server.address().port;
  await new Promise(resolve => server.close(resolve));
  return port;
}

export async function httpPeer(context, implementation, profiles = {}) {
  const port = await unusedPort(), token = randomUUID();
  const browser = await peer(context, implementation, profiles, {
    MCP_HTTP: '1', MCP_HTTP_HOST: '127.0.0.1', MCP_HTTP_PORT: String(port), MCP_HTTP_TOKEN: token,
  });
  const url = `http://127.0.0.1:${port}/mcp`;
  const base = { authorization: `Bearer ${token}`, accept: 'application/json, text/event-stream', 'content-type': 'application/json' };
  let ready = false;
  const deadline = Date.now() + 5000;
  while (!ready && Date.now() < deadline) {
    try {
      const response = await fetch(url, { headers: base, signal: AbortSignal.timeout(1000) });
      assert.equal(response.status, 400, 'owned listener startup session baseline');
      await response.arrayBuffer(); ready = true;
    } catch (error) {
      if (browser.child.exitCode !== null) throw error;
      await new Promise(resolve => setTimeout(resolve, 20));
    }
  }
  assert.equal(ready, true, 'owned HTTP listener ready, no port takeover or retry into foreign server');
  async function request(method, body, headers = {}) {
    if (method === 'GET') {
      const controller = new AbortController();
      const timer = setTimeout(() => controller.abort(), 5000);
      try { return await fetch(url, { method, headers: { ...base, ...headers }, signal: controller.signal }); }
      finally { clearTimeout(timer); }
    }
    return fetch(url, { method, body, headers: { ...base, ...headers }, signal: AbortSignal.timeout(5000) });
  }
  const init = await request('POST', JSON.stringify({ jsonrpc: '2.0', id: 'http-init', method: 'initialize', params: {
    protocolVersion: '2025-11-25', capabilities: {}, clientInfo: { name: 'browser-http-acceptance', version: '1' },
  } }));
  assert.equal(init.status, 200);
  const session = init.headers.get('mcp-session-id');
  assert.match(session, /^[0-9a-f]{8}-[0-9a-f-]{27}$/);
  const text = await init.text();
  const frame = frames(text)[0];
  assert.deepEqual(frame.result, { protocolVersion: '2025-11-25', capabilities: { tools: {} }, serverInfo: { name: 'aios-browser-mcp', version: '1.0.0' } });
  return { browser, request, session, base, port, token };
}

export function frames(text) {
  assert.equal(/^id:/m.test(text), false, 'no event IDs without event store');
  return text.split(/\r?\n/).filter(line => line.startsWith('data:')).map(line => JSON.parse(line.slice(5).trim()));
}

export async function assertHTTPContract(context) {
  const observed = {};
  for (const implementation of ['legacy', 'native']) {
    const fixture = await httpPeer(context, implementation);
    const { request, session, token, browser } = fixture;
    const sid = { 'mcp-session-id': session };
    const requestJSON = JSON.stringify({ jsonrpc: '2.0', id: 'ping', method: 'ping' });
    const unauthorized = await request('POST', requestJSON, { authorization: 'Bearer wrong' });
    assert.equal(unauthorized.status, 401);
    assert.deepEqual(await unauthorized.json(), { jsonrpc: '2.0', error: { code: -32001, message: 'Unauthorized' }, id: null });
    const unknown = await request('POST', requestJSON, { 'mcp-session-id': 'not-owned-session' });
    assert.equal(unknown.status, 404);
    assert.deepEqual(await unknown.json(), { jsonrpc: '2.0', error: { code: -32004, message: 'Not Found: Unknown session' }, id: null });
    const noSession = await request('POST', requestJSON);
    assert.equal(noSession.status, 400);
    assert.equal((await noSession.json()).error.message, 'Bad Request: No valid session ID provided');
    const foreignOrigin = await request('POST', requestJSON, { ...sid, origin: 'https://fixture.invalid', authorization: `bEaReR   ${token}` });
    assert.equal(foreignOrigin.status, 200);
    assert.deepEqual(frames(await foreignOrigin.text()), [{ jsonrpc: '2.0', id: 'ping', result: {} }]);
    for (const [headers, status] of [[{ accept: 'application/json' }, 406], [{ 'content-type': 'text/plain' }, 415], [{ 'mcp-protocol-version': 'unknown' }, 400]]) {
      const response = await request('POST', requestJSON, { ...sid, ...headers });
      assert.equal(response.status, status); await response.arrayBuffer();
    }
    const notify = await request('POST', JSON.stringify({ jsonrpc: '2.0', method: 'notifications/initialized' }), sid);
    assert.equal(notify.status, 202); assert.equal(await notify.text(), '');
    const first = await request('GET', undefined, sid);
    assert.equal(first.status, 200);
    const second = await request('GET', undefined, sid);
    assert.equal(second.status, 409); await second.arrayBuffer();
    const unsupported = await request('PUT', undefined, sid);
    assert.equal(unsupported.status, 405); assert.equal(unsupported.headers.get('allow'), 'GET, POST, DELETE');
    await unsupported.arrayBuffer();
    const limits = [];
    for (const size of [102399, 102400, 102401]) {
      const stub = { jsonrpc: '2.0', id: `size-${size}`, method: 'ping', params: { padding: '' } };
      const serialized = JSON.stringify(stub);
      stub.params.padding = 'x'.repeat(size - Buffer.byteLength(serialized));
      const bytes = Buffer.from(JSON.stringify(stub));
      assert.equal(bytes.length, size);
      for (const [encoding, payload] of [['identity', bytes], ['gzip', gzipSync(bytes)], ['deflate', deflateSync(bytes)], ['br', brotliCompressSync(bytes)]]) {
        const response = await request('POST', payload, { ...sid, 'content-encoding': encoding });
        assert.equal(response.status, size <= 102400 ? 200 : 413, `${implementation} decoded size ${size}/${encoding}`);
        limits.push([size, encoding, response.status]); await response.arrayBuffer();
      }
    }
    const removed = await request('DELETE', undefined, sid);
    assert.equal(removed.status, 200); assert.equal(await removed.text(), '');
    await first.body.cancel();
    const after = await request('POST', requestJSON, sid);
    assert.equal(after.status, 404); await after.arrayBuffer();
    // BR-STD-011: EOF is a browser drain, not HTTP shutdown; another initialization succeeds.
    browser.child.stdin.end();
    const survived = await request('POST', JSON.stringify({ jsonrpc: '2.0', id: 'after-eof', method: 'initialize', params: {
      protocolVersion: '2025-11-25', capabilities: {}, clientInfo: { name: 'after-eof', version: '1' },
    } }));
    assert.equal(survived.status, 200);
    assert.equal(frames(await survived.text())[0].result.serverInfo.name, 'aios-browser-mcp');
    observed[implementation] = { limits, eofHTTPAlive: true, noOriginGate: true };
  }
  assert.deepEqual(observed.native, observed.legacy);
  return observed;
}
