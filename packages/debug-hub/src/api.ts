import { readFile } from 'node:fs/promises';
import { createServer, type IncomingMessage, type ServerResponse } from 'node:http';
import { dirname, join } from 'node:path';
import { fileURLToPath } from 'node:url';
import type { EventBus } from './events.js';
import type { Storage } from './storage.js';
import type { LogEntry, LogLevel } from './types.js';

const VALID_LEVELS = new Set<LogLevel>(['debug', 'info', 'warn', 'error', 'fatal']);
const UI_PATH = join(dirname(fileURLToPath(import.meta.url)), 'ui.html');

export interface ApiServer {
  listen(port: number): Promise<void>;
  close(): Promise<void>;
  address(): { port: number };
  storage: Storage;
}

function isValidLog(value: unknown): value is LogEntry {
  if (!value || typeof value !== 'object' || Array.isArray(value)) return false;
  const v = value as Record<string, unknown>;
  return (
    typeof v.id === 'string' &&
    typeof v.timestamp === 'number' &&
    typeof v.level === 'string' &&
    VALID_LEVELS.has(v.level as LogLevel) &&
    typeof v.message === 'string'
  );
}

async function readBody(req: IncomingMessage): Promise<string> {
  const chunks: Buffer[] = [];
  for await (const chunk of req) {
    chunks.push(typeof chunk === 'string' ? Buffer.from(chunk) : chunk);
  }
  return Buffer.concat(chunks).toString('utf-8');
}

function sendJson(res: ServerResponse, status: number, payload: unknown): void {
  res.writeHead(status, { 'Content-Type': 'application/json' });
  res.end(JSON.stringify(payload));
}

export function createApiServer(storage: Storage, events: EventBus): ApiServer {
  const sseClients = new Set<ServerResponse>();
  const unsubscribe = events.on('log', (entry) => {
    const frame = `data: ${JSON.stringify(entry)}\n\n`;
    for (const client of sseClients) {
      try {
        client.write(frame);
      } catch {
        sseClients.delete(client);
      }
    }
  });

  const server = createServer(async (req, res) => {
    const method = req.method ?? 'GET';
    const url = new URL(req.url ?? '/', 'http://127.0.0.1');
    const pathname = url.pathname;

    try {
      if (method === 'GET' && pathname === '/api/events') {
        res.writeHead(200, {
          'Content-Type': 'text/event-stream',
          'Cache-Control': 'no-cache',
          Connection: 'keep-alive',
        });
        sseClients.add(res);
        req.once('close', () => sseClients.delete(res));
        return;
      }

      if (method === 'POST' && (pathname === '/api/logs/single' || pathname === '/api/logs')) {
        let body: unknown;
        try {
          body = JSON.parse(await readBody(req));
        } catch {
          sendJson(res, 400, { error: 'Invalid JSON body' });
          return;
        }
        if (pathname === '/api/logs/single') {
          if (!isValidLog(body)) {
            sendJson(res, 400, { error: 'Invalid log entry: missing or invalid id/timestamp/level/message' });
            return;
          }
          await storage.writeLog(body);
          events.emit('log', body);
          sendJson(res, 200, { success: true });
          return;
        }
        if (!Array.isArray(body)) {
          sendJson(res, 400, { error: 'Invalid request: expected an array of log entries' });
          return;
        }
        let written = 0;
        for (const entry of body) {
          if (!isValidLog(entry)) continue;
          await storage.writeLog(entry);
          events.emit('log', entry);
          written++;
        }
        sendJson(res, 200, { success: true, count: written, skipped: body.length - written });
        return;
      }

      if (method === 'GET' && pathname === '/api/traces') {
        sendJson(res, 200, await storage.listTraces());
        return;
      }

      if (method === 'GET' && pathname.startsWith('/api/traces/') && !pathname.slice('/api/traces/'.length).includes('/')) {
        const traceId = pathname.slice('/api/traces/'.length);
        const trace = await storage.getTrace(traceId);
        if (!trace) {
          sendJson(res, 404, { error: 'Trace not found' });
          return;
        }
        sendJson(res, 200, trace);
        return;
      }

      if (method === 'GET' && pathname === '/api/logs/search') {
        const rawLevel = url.searchParams.get('level');
        const level = rawLevel && VALID_LEVELS.has(rawLevel as LogLevel) ? (rawLevel as LogLevel) : undefined;
        const sinceRaw = url.searchParams.get('since');
        const limitRaw = url.searchParams.get('limit');
        const results = await storage.searchLogs({
          keyword: url.searchParams.get('keyword') ?? undefined,
          level,
          since: sinceRaw ? Number(sinceRaw) : undefined,
          module: url.searchParams.get('module') ?? undefined,
          traceId: url.searchParams.get('traceId') ?? undefined,
          limit: limitRaw ? Number(limitRaw) : undefined,
        });
        sendJson(res, 200, results);
        return;
      }

      if (method === 'GET' && pathname === '/api/stats') {
        sendJson(res, 200, await storage.getStats());
        return;
      }

      if (method === 'GET' && pathname === '/api/health') {
        sendJson(res, 200, await storage.getHealth());
        return;
      }

      if (method === 'DELETE' && pathname === '/api/logs') {
        await storage.clearLogs();
        sendJson(res, 200, { success: true });
        return;
      }

      if (method === 'GET' && (pathname === '/' || pathname === '/index.html')) {
        const html = await readFile(UI_PATH);
        res.writeHead(200, { 'Content-Type': 'text/html' });
        res.end(html);
        return;
      }

      sendJson(res, 404, { error: 'Not found' });
    } catch (err) {
      sendJson(res, 500, { error: err instanceof Error ? err.message : String(err) });
    }
  });

  let boundPort = 0;

  return {
    storage,
    listen(port: number): Promise<void> {
      return new Promise((resolveListen, rejectListen) => {
        const onError = (err: Error) => rejectListen(err);
        server.once('error', onError);
        server.listen(port, '127.0.0.1', () => {
          server.off('error', onError);
          const addr = server.address();
          boundPort = addr && typeof addr === 'object' ? addr.port : port;
          resolveListen();
        });
      });
    },
    async close(): Promise<void> {
      unsubscribe();
      for (const client of sseClients) client.end();
      sseClients.clear();
      storage.cancelPendingTraces();
      if (!server.listening) return;
      await new Promise<void>((resolveClose, rejectClose) => {
        server.close((err) => (err ? rejectClose(err) : resolveClose()));
      });
    },
    address(): { port: number } {
      const addr = server.address();
      return { port: addr && typeof addr === 'object' ? addr.port : boundPort };
    },
  };
}
