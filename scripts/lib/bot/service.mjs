import crypto from 'node:crypto';
import fs from 'node:fs';
import http from 'node:http';
import path from 'node:path';
import { spawn } from 'node:child_process';

import { createStore, newId, nowIso, appendConversation } from './store.mjs';
import { createChatStream, normalizeBaseUrl, parseSseDataLines, verifyProvider } from './model.mjs';
import { loadWorkerConfig } from './policy.mjs';
import { createWorkerRunner } from './worker.mjs';
import { createTriggerService } from './triggers.mjs';
import { BOT_PAGE_HTML } from './ui.mjs';
import { discoverClients, publicWorkers } from './runtime/clients.mjs';
import { listPlugins, runPlugin } from './runtime/plugins.mjs';
import { requestCheck } from './runtime/backends/approval.mjs';
import { createDesk } from './runtime/desk/sessions.mjs';

const MAX_BODY = 2 * 1024 * 1024;

function safeEqual(a, b) {
  const left = Buffer.from(String(a || ''));
  const right = Buffer.from(String(b || ''));
  if (left.length === 0 || left.length !== right.length) return false;
  return crypto.timingSafeEqual(left, right);
}

function sendJson(res, status, payload) {
  const body = JSON.stringify(payload);
  res.writeHead(status, {
    'content-type': 'application/json; charset=utf-8',
    'cache-control': 'no-store',
  });
  res.end(body);
}

function readBody(req) {
  return new Promise((resolve, reject) => {
    let size = 0;
    const chunks = [];
    req.on('data', (chunk) => {
      size += chunk.length;
      if (size > MAX_BODY) {
        reject(Object.assign(new Error('body-too-large'), { status: 413 }));
        req.destroy();
        return;
      }
      chunks.push(chunk);
    });
    req.on('end', () => {
      const text = Buffer.concat(chunks).toString('utf8').trim();
      if (!text) return resolve({});
      try {
        const parsed = JSON.parse(text);
        resolve(parsed && typeof parsed === 'object' ? parsed : {});
      } catch {
        reject(Object.assign(new Error('invalid-json'), { status: 400 }));
      }
    });
    req.on('error', reject);
  });
}

function loadWorkers(workerConfigPath) {
  if (!workerConfigPath) return { workers: [], rejected: [] };
  try {
    const raw = JSON.parse(fs.readFileSync(workerConfigPath, 'utf8'));
    const entries = Array.isArray(raw) ? raw : Array.isArray(raw.workers) ? raw.workers : [];
    return loadWorkerConfig(entries);
  } catch {
    return { workers: [], rejected: [{ id: 'worker-config', reason: 'unreadable-config' }] };
  }
}

function safeDecodeParam(raw) {
  try {
    return { ok: true, value: decodeURIComponent(raw) };
  } catch {
    return { ok: false, error: 'invalid-encoding' };
  }
}

export function bestEffortNotify(title, body) {
  if (process.env.AIOS_BOT_DISABLE_DESKTOP_NOTIFY === '1') return;
  if (process.env.NODE_TEST_CONTEXT) return;
  try {
    const safeTitle = String(title || 'AIOS Bot').replace(/[\r\n]/g, ' ').slice(0, 120);
    const safeBody = String(body || '').replace(/[\r\n]/g, ' ').slice(0, 300);
    let command;
    let args;
    let extraEnv;
    if (process.platform === 'win32') {
      command = 'powershell.exe';
      const script = 'Add-Type -AssemblyName System.Windows.Forms; $n = New-Object System.Windows.Forms.NotifyIcon; $n.Icon = [System.Drawing.SystemIcons]::Information; $n.Visible = $true; $n.ShowBalloonTip(3000, [string]$env:AIOS_NOTIFY_TITLE, [string]$env:AIOS_NOTIFY_BODY, [System.Windows.Forms.ToolTipIcon]::Info); Start-Sleep -Seconds 4; $n.Dispose()';
      args = ['-NoProfile', '-NonInteractive', '-WindowStyle', 'Hidden', '-Command', script];
      extraEnv = { ...process.env, AIOS_NOTIFY_TITLE: safeTitle, AIOS_NOTIFY_BODY: safeBody };
    } else if (process.platform === 'darwin') {
      command = 'osascript';
      args = ['-e', 'on run argv', '-e', 'display notification (item 2 of argv) with title (item 1 of argv)', '-e', 'end run', safeTitle, safeBody];
    } else {
      command = 'notify-send';
      args = ['--', safeTitle, safeBody];
    }
    const child = spawn(command, args, { detached: true, stdio: 'ignore', windowsHide: true, ...(extraEnv ? { env: extraEnv } : {}) });
    child.on('error', () => {});
    child.unref();
  } catch {
    // best-effort desktop notification only
  }
}

export function createBotService({ stateDir, projectDir, workerConfigPath = '', host = '127.0.0.1', port = 17890, notifier,
  desktopOnly = false, pluginRoot = stateDir } = {}) {
  const store = createStore({ stateDir });
  const project = projectDir || process.cwd();
  const configuredWorkerPath = workerConfigPath || '';
  const workerLoad = loadWorkers(configuredWorkerPath);
  const notify = notifier || bestEffortNotify;
  for (const rejected of workerLoad.rejected) {
    store.audit('worker-config-rejected', rejected);
  }
  const workers = configuredWorkerPath && workerLoad.workers.length ? workerLoad.workers : discoverClients();
  for (const task of store.state.tasks) {
    if (['running', 'queued', 'checkpoint'].includes(task.status)) {
      task.status = 'failed';
      task.error = 'bot-restarted';
      if (task.check?.status === 'executing') task.check.status = 'interrupted';
      store.save();
    }
  }
  const runner = createWorkerRunner({ store, projectDir: project, workers, notify });
  let workerWatcher;
  let workerReloadTimer;
  let workerPollTimer;
  let workerSignature = '';
  function reloadWorkers() {
    if (!configuredWorkerPath) return;
    const next = loadWorkers(configuredWorkerPath).workers;
    const resolved = next.length ? next : discoverClients();
    workers.splice(0, workers.length, ...resolved);
    runner.reloadWorkers(workers);
  }
  if (configuredWorkerPath) {
    if (process.platform === 'win32') {
      // Windows fs.watch can assert when a temporary parent directory is removed
      // during test or desktop shutdown. Polling keeps the same hot-reload seam
      // without holding a native directory watcher over the project lifecycle.
      try {
        const stat = fs.statSync(configuredWorkerPath);
        workerSignature = `${stat.mtimeMs}:${stat.size}`;
      } catch { /* the file may not exist until the first GUI save */ }
      workerPollTimer = setInterval(() => {
        let signature = '';
        try {
          const stat = fs.statSync(configuredWorkerPath);
          signature = `${stat.mtimeMs}:${stat.size}`;
        } catch { /* the file may not exist until the first GUI save */ }
        if (signature && signature !== workerSignature) {
          workerSignature = signature;
          clearTimeout(workerReloadTimer);
          workerReloadTimer = setTimeout(reloadWorkers, 50);
        }
      }, 100);
      workerPollTimer.unref?.();
    } else {
      try {
        workerWatcher = fs.watch(path.dirname(configuredWorkerPath), { persistent: false }, (_event, name) => {
          if (String(name || '') !== path.basename(configuredWorkerPath)) return;
          clearTimeout(workerReloadTimer);
          workerReloadTimer = setTimeout(reloadWorkers, 50);
        });
      } catch { /* the parent directory may be created by the first GUI save */ }
    }
  }
  const triggers = createTriggerService({ store, notify });
  const desk = createDesk({store,project,workers,runner,triggers,pluginRoot});
  let server = null;
  let info = null;
  let lastRequest = Date.now();

  function authorized(req, url) {
    const header = String(req.headers.authorization || '');
    const bearer = header.startsWith('Bearer ') ? header.slice(7).trim() : '';
    const queryToken = url.searchParams.get('token') || '';
    return safeEqual(bearer, store.token) || safeEqual(queryToken, store.token);
  }

  function redacted(payload) {
    return store.redact(payload);
  }

  async function handleOnboarding(req, res) {
    const body = await readBody(req);
    const name = String(body.name || store.state.identity?.name || 'AIOS Bot').trim().slice(0, 80);
    const provider = String(body.provider || 'openai-compatible').trim();
    const model = String(body.model || '').trim();
    const baseUrlRaw = String(body.baseUrl || '').trim();
    if (!model || !baseUrlRaw) return sendJson(res, 400, { error: 'provider-config-required' });
    let baseUrl;
    try { baseUrl = normalizeBaseUrl(baseUrlRaw); } catch { return sendJson(res, 400, { error: 'invalid-base-url' }); }
    const apiKey = typeof body.apiKey === 'string' ? body.apiKey.trim() : '';
    const sameEndpoint = store.state.config?.baseUrl === baseUrl;
    const effectiveKey = apiKey || (sameEndpoint ? store.getSecret('providerApiKey') : '');
    try {
      await verifyProvider({ config: { provider, model, baseUrl }, apiKey: effectiveKey });
    } catch (error) {
      store.audit('onboarding-verify-failed', { error: String(error.message || error) });
      store.save();
      return sendJson(res, 502, { error: 'provider-verification-failed' });
    }
    if (apiKey || !sameEndpoint) store.setSecrets({ providerApiKey: apiKey });
    const existing = store.state.identity;
    store.state.identity = {
      id: existing?.id || newId('identity'),
      name,
      createdAt: existing?.createdAt || nowIso(),
      updatedAt: nowIso(),
    };
    store.state.config = {
      provider,
      model,
      baseUrl,
      updatedAt: nowIso(),
    };
    store.audit('onboarding-completed', { provider, model });
    store.save();
    return sendJson(res, 200, { identity: store.state.identity, config: store.state.config });
  }

  async function handleChatStream(req, res) {
    const body = await readBody(req);
    const text = String(body.message || '').trim();
    if (!text) return sendJson(res, 400, { error: 'message-required' });
    if (!store.state.config) return sendJson(res, 400, { error: 'onboarding-required' });
    appendConversation(store, { role: 'user', content: text });
    const messages = store.state.conversations.slice(-20).map((message) => ({
      role: message.role,
      content: message.content,
    }));
    let upstream;
    try {
      upstream = await createChatStream({
        config: store.state.config,
        apiKey: store.getSecret('providerApiKey'),
        messages,
      });
    } catch {
      return sendJson(res, 502, { error: 'provider-unreachable' });
    }
    if (!upstream.ok || !upstream.body) {
      return sendJson(res, 502, { error: `provider-stream-failed:${upstream.status}` });
    }
    res.writeHead(200, {
      'content-type': 'text/event-stream; charset=utf-8',
      'cache-control': 'no-store',
      connection: 'keep-alive',
    });
    const reader = upstream.body.getReader();
    const decoder = new TextDecoder();
    const parseState = { buffer: '' };
    let full = '';
    try {
      for (;;) {
        const { value, done } = await reader.read();
        if (done) break;
        const pieces = parseSseDataLines(decoder.decode(value, { stream: true }), parseState);
        for (const piece of pieces) {
          if (piece.content) {
            full += piece.content;
            res.write(`data: ${JSON.stringify({ type: 'delta', content: store.redact(piece.content) })}\n\n`);
          }
        }
      }
      const tail = parseSseDataLines(decoder.decode(), parseState, { flush: true });
      for (const piece of tail) {
        if (piece.content) {
          full += piece.content;
          res.write(`data: ${JSON.stringify({ type: 'delta', content: store.redact(piece.content) })}\n\n`);
        }
      }
    } catch {
      res.write(`data: ${JSON.stringify({ type: 'error', error: 'stream-interrupted' })}\n\n`);
      res.end();
      return;
    }
    const assistant = store.redact(full || '（无回复）');
    appendConversation(store, { role: 'assistant', content: assistant });
    res.write(`data: ${JSON.stringify({ type: 'done', content: assistant })}\n\n`);
    res.write('data: [DONE]\n\n');
    res.end();
  }

  function handleMemories(req, res, method, pathname) {
    if (pathname === '/api/memories' && method === 'GET') {
      return sendJson(res, 200, redacted({ memories: store.state.memories }));
    }
    if (pathname === '/api/memories/export' && method === 'GET') {
      const exportBody = redacted({ exportedAt: nowIso(), memories: store.state.memories });
      const text = JSON.stringify(exportBody, null, 2);
      res.writeHead(200, { 'content-type': 'application/json; charset=utf-8', 'cache-control': 'no-store' });
      res.end(text);
      return true;
    }
    if (pathname === '/api/memories' && method === 'POST') {
      return readBody(req).then((body) => {
        const content = String(body.content || '').trim();
        if (!content) return sendJson(res, 400, { error: 'content-required' });
        const memory = {
          id: newId('mem'),
          scope: String(body.scope || 'personal'),
          ...(body.scopeId ? { scopeId: String(body.scopeId) } : {}),
          content: store.redact(content),
          source: String(body.source || 'user'),
          createdAt: nowIso(),
        };
        store.state.memories.push(memory);
        store.audit('memory-created', { memoryId: memory.id, scope: memory.scope });
        store.save();
        return sendJson(res, 201, redacted(memory));
      });
    }
    const match = /^\/api\/memories\/([^/]+)$/.exec(pathname);
    if (match && (method === 'PATCH' || method === 'DELETE')) {
      const decoded = safeDecodeParam(match[1]);
      if (!decoded.ok) return sendJson(res, 400, { error: decoded.error });
      const id = decoded.value;
      return readBody(req).then((body) => {
        const index = store.state.memories.findIndex((item) => item.id === id);
        if (index < 0) return sendJson(res, 404, { error: 'memory-not-found' });
        if (method === 'DELETE') {
          const [removed] = store.state.memories.splice(index, 1);
          store.audit('memory-deleted', { memoryId: id });
          store.save();
          return sendJson(res, 200, { deleted: true, memory: redacted(removed) });
        }
        const memory = store.state.memories[index];
        if (typeof body.content === 'string' && body.content.trim()) memory.content = store.redact(body.content.trim());
        if (typeof body.scope === 'string') memory.scope = body.scope;
        memory.updatedAt = nowIso();
        store.save();
        return sendJson(res, 200, redacted({ memory }));
      });
    }
    return false;
  }

  async function handleTasks(req, res, method, pathname) {
    if (pathname === '/api/tasks' && method === 'GET') {
      return sendJson(res, 200, redacted({ tasks: store.state.tasks }));
    }
    if (pathname === '/api/tasks' && method === 'POST') {
      const body = await readBody(req);
      const result = await runner.createTask({
        title: body.title,
        prompt: body.prompt,
        workerId: body.workerId,
        files: body.files,
      });
      if (!result.ok) return sendJson(res, result.status || 400, { error: result.error });
      return sendJson(res, 202, redacted({ task: result.task }));
    }
    const checkMatch = /^\/api\/tasks\/([^/]+)\/check$/.exec(pathname);
    if (checkMatch && method === 'POST') {
      const { command } = await readBody(req);
      const result = requestCheck(store, runner.getTask(checkMatch[1]), command);
      return sendJson(res, result.status, result.ok ? redacted({ task: result.task }) : { error: result.error });
    }
    const approveMatch = /^\/api\/tasks\/([^/]+)\/approve$/.exec(pathname);
    if (approveMatch && method === 'POST') {
      const decoded = safeDecodeParam(approveMatch[1]);
      if (!decoded.ok) return sendJson(res, 400, { error: decoded.error });
      const body = await readBody(req);
      const result = await runner.approveTask(decoded.value, {
        approvalId: body.approvalId,
        decision: body.decision,
      });
      if (!result.ok) return sendJson(res, result.status || 400, { error: result.error });
      return sendJson(res, result.status || 200, redacted({ task: result.task }));
    }
    const taskMatch = /^\/api\/tasks\/([^/]+)$/.exec(pathname);
    if (taskMatch && method === 'GET') {
      const decoded = safeDecodeParam(taskMatch[1]);
      if (!decoded.ok) return sendJson(res, 400, { error: decoded.error });
      const task = runner.getTask(decoded.value);
      if (!task) return sendJson(res, 404, { error: 'task-not-found' });
      return sendJson(res, 200, redacted({ task }));
    }
    return false;
  }

  function handleInbox(req, res, method, pathname) {
    if (pathname === '/api/inbox' && method === 'GET') {
      return sendJson(res, 200, redacted({ items: store.state.inbox }));
    }
    const match = /^\/api\/inbox\/([^/]+)\/read$/.exec(pathname);
    if (match && method === 'POST') {
      const decoded = safeDecodeParam(match[1]);
      if (!decoded.ok) return sendJson(res, 400, { error: decoded.error });
      const item = store.state.inbox.find((entry) => entry.id === decoded.value);
      if (!item) return sendJson(res, 404, { error: 'inbox-item-not-found' });
      item.read = true;
      item.updatedAt = nowIso();
      store.save();
      return sendJson(res, 200, redacted({ item }));
    }
    return false;
  }

  async function handleTriggers(req, res, method, pathname) {
    if (pathname === '/api/triggers' && method === 'GET') {
      return sendJson(res, 200, redacted({ triggers: store.state.triggers }));
    }
    if (pathname === '/api/triggers' && method === 'POST') {
      const body = await readBody(req);
      const result = triggers.createTrigger(body);
      if (!result.ok) return sendJson(res, result.status || 400, { error: result.error });
      return sendJson(res, result.status || 201, redacted({ trigger: result.trigger }));
    }
    const match = /^\/api\/triggers\/([^/]+)$/.exec(pathname);
    if (match && method === 'PATCH') {
      const decoded = safeDecodeParam(match[1]);
      if (!decoded.ok) return sendJson(res, 400, { error: decoded.error });
      const body = await readBody(req);
      const result = triggers.patchTrigger(decoded.value, body);
      if (!result.ok) return sendJson(res, result.status || 400, { error: result.error });
      return sendJson(res, result.status || 200, redacted({ trigger: result.trigger }));
    }
    if (match && method === 'DELETE') {
      const decoded = safeDecodeParam(match[1]);
      if (!decoded.ok) return sendJson(res, 400, { error: decoded.error });
      const index = store.state.triggers.findIndex((item) => item.id === decoded.value);
      if (index < 0) return sendJson(res, 404, { error: 'trigger-not-found' });
      const [removed] = store.state.triggers.splice(index, 1);
      store.save();
      return sendJson(res, 200, { deleted: true, trigger: redacted(removed) });
    }
    return false;
  }

  async function handler(req, res) {
    try {
      const url = new URL(req.url || '/', 'http://127.0.0.1');
      const method = String(req.method || 'GET').toUpperCase();
      const pathname = url.pathname;
      if (pathname === '/health' && method === 'GET') {
        const nonce = url.searchParams.get('challenge');
        if (desktopOnly && /^[0-9a-f]{36}$/.test(nonce || '')) {
          return sendJson(res, 200, { proof:crypto.createHmac('sha256',store.token).update(nonce).digest('hex') });
        }
        return sendJson(res, 200, { ok: true });
      }
      if (!authorized(req, url)) {
        if (pathname.startsWith('/api/')) return sendJson(res, 401, { error: 'unauthorized' });
        res.writeHead(401, { 'content-type': 'text/plain; charset=utf-8' });
        return res.end('Unauthorized');
      }
      if (pathname === '/api/desk' && method === 'POST') {
        if (!String(req.headers.authorization || '').startsWith('Bearer ') || req.headers.origin ||
          !safeEqual(String(req.headers.authorization).slice(7),store.token)) return sendJson(res,403,{error:'desktop-only'});
        try {
          const body = await readBody(req);
          lastRequest = Date.now();
          return sendJson(res, 200, await desk.handle(body));
        } catch (error) {
          return sendJson(res, error.status || 400, {error: /^[a-z][a-z0-9-]+$/.test(error.message) ? error.message : 'desk-operation-failed'});
        }
      }
      if (desktopOnly) return sendJson(res,404,{error:'not-found'});
      if (pathname === '/' && method === 'GET') {
        res.writeHead(200, { 'content-type': 'text/html; charset=utf-8', 'cache-control': 'no-store' });
        return res.end(BOT_PAGE_HTML);
      }
      if (pathname === '/api/state' && method === 'GET') {
        return sendJson(res, 200, redacted(store.cleanView()));
      }
      if (pathname === '/api/runtime' && method === 'GET') {
        return sendJson(res, 200, { projectDir: project, workers: publicWorkers(workers), plugins: listPlugins(stateDir) });
      }
      if (pathname === '/api/plugins/run' && method === 'POST') {
        const { id, input } = await readBody(req);
        try {
          const output = await runPlugin(stateDir, id, input, store);
          return sendJson(res, 200, { output: store.redact(output) });
        } catch (error) {
          return sendJson(res, 400, { error: error.message });
        }
      }
      if (pathname === '/api/shutdown' && method === 'POST') {
        sendJson(res, 200, { stopping: true });
        setTimeout(() => { void stop(); }, 10);
        return;
      }
      if (pathname === '/api/onboarding' && method === 'POST') {
        return await handleOnboarding(req, res);
      }
      if (pathname === '/api/chat/stream' && method === 'POST') {
        return await handleChatStream(req, res);
      }
      if (pathname.startsWith('/api/memories')) {
        const handled = handleMemories(req, res, method, pathname);
        if (handled !== false) return await handled;
      }
      if (pathname.startsWith('/api/tasks')) {
        const handled = await handleTasks(req, res, method, pathname);
        if (handled !== false) return handled;
      }
      if (pathname.startsWith('/api/inbox')) {
        const handled = handleInbox(req, res, method, pathname);
        if (handled !== false) return handled;
      }
      if (pathname.startsWith('/api/triggers')) {
        const handled = await handleTriggers(req, res, method, pathname);
        if (handled !== false) return handled;
      }
      return sendJson(res, 404, { error: 'not-found' });
    } catch (error) {
      if (res.headersSent) {
        try { res.end(); } catch {}
        return;
      }
      return sendJson(res, error?.status || 500, { error: 'request-failed' });
    }
  }

  async function start() {
    if (server) return info;
    server = http.createServer((req, res) => { void handler(req, res); });
    await new Promise((resolve, reject) => {
      const onError = (error) => reject(error);
      server.once('error', onError);
      server.listen(Number(port) || 0, host, () => {
        server.off('error', onError);
        resolve();
      });
    });
    const address = server.address();
    const actualPort = typeof address === 'object' && address ? address.port : Number(port);
    info = {
      host,
      port: actualPort,
      url: `http://${host}:${actualPort}/?token=${encodeURIComponent(store.token)}`,
      stateDir: store.root,
      projectDir: project,
    };
    triggers.start();
    return info;
  }

  async function stop() {
    desk.close();
    triggers.stop();
    clearTimeout(workerReloadTimer);
    clearInterval(workerPollTimer);
    workerWatcher?.close();
    runner.shutdown();
    if (!server) return;
    server.closeIdleConnections?.();
    await new Promise((resolve) => server.close(() => resolve()));
    server = null;
  }

  return { start, stop, getInfo: () => info, lastUse: () => lastRequest, store, runner, triggers, workers };
}
