import assert from 'node:assert/strict';
import http from 'node:http';
import { once } from 'node:events';
import { createRequire } from 'node:module';
import path from 'node:path';

// Actual loopback CDP peer. Script controls wire facts, never product results.
export async function openWire(root) {
  const require = createRequire(path.join(root, 'mcp-server/package.json'));
  const { WebSocketServer } = require('ws');
  const requests = [];
  const claimed = new Set();
  const waiters = [];
  const sockets = new Set();
  const webSockets = new WebSocketServer({ noServer: true, perMessageDeflate: false });
  const server = http.createServer((request, response) => {
    if (request.url !== '/json/version') { response.writeHead(404).end(); return; }
    response.setHeader('content-type', 'application/json');
    response.end(JSON.stringify({ webSocketDebuggerUrl: `ws://127.0.0.1:${server.address().port}/devtools/browser/fixture` }));
  });
  server.on('upgrade', (request, socket, head) => {
    webSockets.handleUpgrade(request, socket, head, ws => webSockets.emit('connection', ws, request));
  });
  webSockets.on('connection', socket => {
    sockets.add(socket);
    socket.on('close', () => sockets.delete(socket));
    socket.on('message', bytes => {
      const frame = JSON.parse(bytes.toString());
      const row = { frame, socket };
      requests.push(row);
      for (let index = 0; index < waiters.length; index++) {
        const waiter = waiters[index];
        if (waiter.predicate(frame)) {
          waiters.splice(index, 1);
          clearTimeout(waiter.timer);
          claimed.add(row);
          waiter.resolve(row);
          break;
        }
      }
    });
  });
  server.listen(0, '127.0.0.1');
  await once(server, 'listening');
  const port = server.address().port;
  return {
    port, url: `http://127.0.0.1:${port}`, wsURL: `ws://127.0.0.1:${port}/devtools/browser/fixture`, requests,
    next(predicate) {
      const existing = requests.find(row => !claimed.has(row) && predicate(row.frame));
      if (existing) { claimed.add(existing); return Promise.resolve(existing); }
      return new Promise((resolve, reject) => {
        const entry = { predicate, resolve };
        entry.timer = setTimeout(() => {
          const index = waiters.indexOf(entry);
          if (index >= 0) waiters.splice(index, 1);
          reject(new Error('wire barrier timed out after 5 seconds'));
        }, 5000);
        waiters.push(entry);
      });
    },
    reply(row, result, overrides = {}) {
      row.socket.send(JSON.stringify({ id: row.frame.id, ...(row.frame.sessionId ? { sessionId: row.frame.sessionId } : {}), result, ...overrides }));
    },
    event(row, method, params, sessionId = row.frame.sessionId) {
      row.socket.send(JSON.stringify({ method, params, ...(sessionId ? { sessionId } : {}) }));
    },
    async close() {
      const gone = [...sockets].map(socket => {
        const closed = once(socket, 'close');
        socket.close();
        return closed;
      });
      const closeLimit = setTimeout(() => {
        for (const socket of sockets) socket.terminate(); // Only own synthetic sockets.
      }, 1000);
      await Promise.all(gone);
      clearTimeout(closeLimit);
      await new Promise(resolve => webSockets.close(resolve));
      await new Promise((resolve, reject) => server.close(error => error ? reject(error) : resolve()));
      assert.equal(sockets.size, 0);
      assert.equal(server.listening, false);
      assert.equal(waiters.length, 0, 'unjoined wire barriers');
      return { port, listenersClosed: true, socketsJoined: true, fixturePID: process.pid };
    },
  };
}
