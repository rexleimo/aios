import assert from 'node:assert/strict';
import http from 'node:http';
import { once } from 'node:events';
import { createRequire } from 'node:module';
import path from 'node:path';

// Pass through actual Chrome; optional named response fault remains at CDP boundary.
export async function openRelay(context, endpoint, fault = null) {
  const require = createRequire(path.join(context.root, 'mcp-server/package.json'));
  const { WebSocket, WebSocketServer } = require('ws');
  const webSockets = new WebSocketServer({ noServer: true, perMessageDeflate: false });
  const pairs = new Set(), requests = [], barriers = [];
  const server = http.createServer((request, response) => {
    if (request.url !== '/json/version') { response.writeHead(404).end(); return; }
    response.setHeader('content-type', 'application/json');
    response.end(JSON.stringify({ webSocketDebuggerUrl: `ws://127.0.0.1:${server.address().port}/relay` }));
  });
  server.on('upgrade', (request, socket, head) => webSockets.handleUpgrade(request, socket, head, downstream => {
    const upstream = new WebSocket(endpoint);
    const pair = { downstream, upstream };
    pairs.add(pair);
    const outgoing = [];
    upstream.on('open', () => { for (const frame of outgoing.splice(0)) upstream.send(frame); });
    downstream.on('message', bytes => {
      const frame = JSON.parse(bytes);
      requests.push(frame);
      for (const waiter of barriers.slice()) if (requests.length > waiter.after && waiter.predicate(frame)) waiter.resolve(frame);
      const replacement = fault?.(frame);
      if (replacement) downstream.send(JSON.stringify(replacement));
      else if (upstream.readyState === WebSocket.OPEN) upstream.send(bytes.toString());
      else outgoing.push(bytes.toString());
    });
    upstream.on('message', bytes => { if (downstream.readyState === WebSocket.OPEN) downstream.send(bytes.toString()); });
    const joined = Promise.all([new Promise(resolve => upstream.once('close', resolve)), new Promise(resolve => downstream.once('close', resolve))]);
    pair.joined = joined;
    joined.then(() => pairs.delete(pair));
    downstream.on('close', () => upstream.close());
    upstream.on('close', () => downstream.close());
    upstream.on('error', error => { pair.error = error.message; downstream.close(); });
    downstream.on('error', error => { pair.error = error.message; upstream.close(); });
  }));
  server.listen(0, '127.0.0.1'); await once(server, 'listening');
  const resource = {
    url: `http://127.0.0.1:${server.address().port}`, requests,
    next(predicate, after = requests.length) {
      const found = requests.slice(after).find(predicate);
      if (found) return Promise.resolve(found);
      return new Promise((resolve, reject) => {
        const remove = () => { const index = barriers.indexOf(waiter); if (index >= 0) barriers.splice(index, 1); };
        const waiter = { predicate, after, resolve: value => { clearTimeout(timer); remove(); resolve(value); } };
        const timer = setTimeout(() => { remove(); reject(new Error('real Chrome CDP action admission barrier timeout')); }, 5000);
        barriers.push(waiter);
      });
    },
    async close() {
      const joined = [...pairs].map(pair => {
        pair.downstream.close(); pair.upstream.close(); return pair.joined;
      });
      await Promise.all(joined);
      await new Promise(resolve => webSockets.close(resolve));
      await new Promise((resolve, reject) => server.close(error => error ? reject(error) : resolve()));
      assert.equal(pairs.size, 0); assert.equal(barriers.length, 0);
    },
  };
  context.owned.own(resource);
  return resource;
}
