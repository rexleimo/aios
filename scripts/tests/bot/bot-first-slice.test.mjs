import assert from 'node:assert/strict';
import { spawn, spawnSync } from 'node:child_process';
import fs from 'node:fs/promises';
import http from 'node:http';
import os from 'node:os';
import path from 'node:path';
import test from 'node:test';

const ROOT = process.cwd();
const BOT_ENTRY = path.join(ROOT, 'scripts', 'aios-bot.mjs');
const CLI = path.join(ROOT, 'scripts', 'aios.mjs');

test('统一入口提供 Bot 帮助和管理界面入口', () => {
  const options = { encoding: 'utf8', windowsHide: true };
  const bot = spawnSync(process.execPath, [CLI, 'bot', '--help'], options);
  assert.equal(bot.status, 0, bot.stderr.split('\n')[0]);
  assert.match(bot.stdout, /start.*status.*stop/s);
  const help = spawnSync(process.execPath, [CLI, '--help'], options);
  assert.match(help.stdout, /aios bot/);
  assert.match(help.stdout, /aios tui.*Deprecated alias/u);
});

test('交互式 aios 和 aios bot 复用原有桌面启动器，不打开独立地址', () => {
  for (const args of [[], ['bot']]) {
    const launch = `
      import { registerHooks } from 'node:module';
      for (const stream of [process.stdin, process.stdout]) Object.defineProperty(stream, 'isTTY', {value:true});
      process.argv = [process.execPath, 'scripts/aios.mjs', ...${JSON.stringify(args)}];
      registerHooks({resolve(id,ctx,next) {
        if (id !== './aios-app.mjs') return next(id,ctx);
        const body = 'export async function runApp() { console.log("native-shell"); return {exitCode:0}; }';
        return {url:'data:text/javascript,'+encodeURIComponent(body),shortCircuit:true};
      }});
      await import('./scripts/aios.mjs');
    `;
    const result = spawnSync(process.execPath, ['--input-type=module','-e',launch], {encoding:'utf8',windowsHide:true,timeout:8000});
    assert.equal(result.status,0);
    assert.equal(result.stdout.trim(),'native-shell');
    assert.doesNotMatch(result.stderr,/token=|17890/);
  }
});

test('显式 aios bot start 重新打开同一本地 Bot，管道输入不会启动浏览器', async (t) => {
  const home = await tempDir('aios-bot-home-');
  const stateDir = path.join(home, '.aios', 'bot');
  const proc = startBotProcess({ stateDir, projectDir: home });
  t.after(async () => {
    await stopProcess(proc.child);
    await fs.rm(home, { recursive: true, force: true });
  });
  const ready = await proc.ready;
  // 仅替代终端标志和系统打开浏览器的动作，实际走 CLI、状态文件与回环服务。
  const probe = `
    import cp from 'node:child_process';
    import { syncBuiltinESMExports } from 'node:module';
    for (const stream of [process.stdin, process.stdout]) {
      Object.defineProperty(stream, 'isTTY', { value: true });
    }
    cp.spawn = (command, args) => {
      const url = new URL(args.at(-1));
      if (url.searchParams.has('token')) console.log(url.origin);
      return { on() {}, unref() {} };
    };
    syncBuiltinESMExports();
    process.argv = [process.execPath, 'scripts/aios.mjs', 'bot', 'start'];
    await import('./scripts/aios.mjs');
  `;
  const options = {
    env: { ...process.env, HOME: home, USERPROFILE: home },
    encoding: 'utf8', windowsHide: true, timeout: 8000,
  };
  const tty = spawnSync(process.execPath, ['--input-type=module', '-e', probe], options);
  assert.equal(tty.status, 0);
  assert.equal(tty.stdout.split(/\r?\n/)[0], new URL(ready.url).origin);
  const piped = spawnSync(process.execPath, [CLI], options);
  assert.match(piped.stdout, /Usage:/);
  assert.doesNotMatch(piped.stdout, /already running|token=/);
});

async function tempDir(prefix) {
  return fs.mkdtemp(path.join(os.tmpdir(), prefix));
}

function runGit(cwd, args) {
  const result = spawnSync('git', args, { cwd, encoding: 'utf8', windowsHide: true });
  if (result.status !== 0) throw new Error(result.stderr || `git ${args.join(' ')} failed`);
  return String(result.stdout || '').trim();
}

async function createRepo() {
  const dir = await tempDir('aios-bot-repo-');
  runGit(dir, ['init']);
  runGit(dir, ['config', 'user.email', 'bot-test@example.invalid']);
  runGit(dir, ['config', 'user.name', 'Bot Test']);
  await fs.writeFile(path.join(dir, 'README.md'), '# fixture\n', 'utf8');
  runGit(dir, ['add', 'README.md']);
  runGit(dir, ['commit', '-m', 'init']);
  return dir;
}

async function startMockModel() {
  const requests = [];
  const server = http.createServer((req, res) => {
    let raw = '';
    req.on('data', (chunk) => { raw += chunk; });
    req.on('end', () => {
      let body = {};
      try { body = JSON.parse(raw || '{}'); } catch {}
      requests.push({ method: req.method, url: req.url, body, authenticated: Boolean(req.headers.authorization) });
      if (!String(req.url || '').endsWith('/chat/completions')) {
        res.writeHead(404, { 'content-type': 'application/json' });
        res.end(JSON.stringify({ error: 'not found' }));
        return;
      }
      if (body.stream) {
        res.writeHead(200, { 'content-type': 'text/event-stream', 'cache-control': 'no-cache' });
        res.write(`data: ${JSON.stringify({ choices: [{ delta: { content: '收到' } }] })}\n\n`);
        res.write(`data: ${JSON.stringify({ choices: [{ delta: { content: '，已处理。' } }] })}\n\n`);
        res.write('data: [DONE]\n\n');
        res.end();
        return;
      }
      res.writeHead(200, { 'content-type': 'application/json' });
      res.end(JSON.stringify({ choices: [{ message: { role: 'assistant', content: 'pong' } }] }));
    });
  });
  await new Promise((resolve) => server.listen(0, '127.0.0.1', resolve));
  const { port } = server.address();
  return {
    baseUrl: `http://127.0.0.1:${port}/v1`,
    requests,
    close: () => new Promise((resolve) => server.close(resolve)),
  };
}

function startBotProcess({ stateDir, projectDir, workerConfigPath, extraArgs = [] }) {
  const args = [
    CLI, 'bot', 'start',
    '--host', '127.0.0.1',
    '--port', '0',
    '--state-dir', stateDir,
    '--project', projectDir,
    '--no-open',
    '--json',
    ...(workerConfigPath ? ['--worker-config', workerConfigPath] : []),
    ...extraArgs,
  ];
  const child = spawn(process.execPath, args, { cwd: ROOT, stdio: ['ignore', 'pipe', 'pipe'] });
  let stdout = '';
  let stderr = '';
  child.stderr.on('data', (chunk) => { stderr += chunk; });
  const ready = new Promise((resolve, reject) => {
    const timer = setTimeout(() => reject(new Error(`bot start timeout: ${stderr}`)), 8000);
    child.stdout.on('data', (chunk) => {
      stdout += chunk;
      const line = stdout.split(/\r?\n/)[0];
      if (!line) return;
      try {
        const info = JSON.parse(line);
        if (info.url && info.port) {
          clearTimeout(timer);
          resolve({ ...info, token: new URL(info.url).searchParams.get('token') });
        }
      } catch {}
    });
    child.once('exit', (code) => {
      clearTimeout(timer);
      reject(new Error(`bot exited early (${code}): ${stderr}`));
    });
  });
  return { child, ready, getStderr: () => stderr };
}

async function stopProcess(proc) {
  if (!proc || proc.exitCode !== null) return;
  proc.kill('SIGTERM');
  await Promise.race([
    new Promise((resolve) => proc.once('exit', resolve)),
    new Promise((resolve) => setTimeout(resolve, 2000)),
  ]);
  if (proc.exitCode === null) proc.kill('SIGKILL');
}

async function botFetch(baseUrl, token, route, { method = 'GET', body } = {}) {
  const response = await fetch(new URL(route, baseUrl), {
    method,
    headers: {
      ...(token ? { authorization: `Bearer ${token}` } : {}),
      ...(body !== undefined ? { 'content-type': 'application/json' } : {}),
    },
    ...(body !== undefined ? { body: JSON.stringify(body) } : {}),
  });
  const text = await response.text();
  let json = null;
  try { json = JSON.parse(text); } catch {}
  return { status: response.status, text, json, headers: response.headers };
}

async function waitFor(fn, { timeout = 6000, interval = 50 } = {}) {
  const started = Date.now();
  let lastError;
  while (Date.now() - started < timeout) {
    try {
      const value = await fn();
      if (value) return value;
    } catch (error) {
      lastError = error;
    }
    await new Promise((resolve) => setTimeout(resolve, interval));
  }
  throw lastError || new Error('waitFor timeout');
}

test('本地 bot 服务：认证、onboarding、流式聊天、记忆持久化与 stop/status', async (t) => {
  const root = await tempDir('aios-bot-state-');
  const repo = await createRepo();
  const mock = await startMockModel();
  let proc;
  t.after(async () => {
    await stopProcess(proc?.child);
    await mock.close();
    await fs.rm(root, { recursive: true, force: true });
    await fs.rm(repo, { recursive: true, force: true });
  });

  proc = startBotProcess({ stateDir: root, projectDir: repo });
  const ready = await proc.ready;
  assert.equal(ready.host, '127.0.0.1');
  assert.ok(ready.url.includes('token='));

  const unauthorizedPage = await fetch(ready.url.split('?')[0]);
  assert.equal(unauthorizedPage.status, 401);
  const page = await fetch(ready.url);
  assert.equal(page.status, 200);
  const html = await page.text();
  assert.match(html, /AIOS Bot/);
  assert.match(html, /name="baseUrl"/);
  assert.match(html, /name="model"/);
  assert.match(html, /type="password"/);

  const unauthorizedApi = await botFetch(ready.url, '', '/api/state');
  assert.equal(unauthorizedApi.status, 401);

  const invalid = await botFetch(ready.url, ready.token, '/api/onboarding', {
    method: 'POST', body: { model: 'test', baseUrl: 'invalid' },
  });
  assert.equal(invalid.status, 400);
  const onboarding = await botFetch(ready.url, ready.token, '/api/onboarding', {
    method: 'POST',
    body: {
      name: '小助',
      provider: 'openai-compatible',
      model: 'mock-model',
      baseUrl: mock.baseUrl,
      apiKey: 'sk-test-secret-should-not-leak',
    },
  });
  assert.equal(onboarding.status, 200, onboarding.text);
  assert.equal(onboarding.json.identity.name, '小助');
  assert.equal(onboarding.json.config.provider, 'openai-compatible');
  assert.equal(JSON.stringify(onboarding.json).includes('sk-test-secret-should-not-leak'), false);
  assert.equal(mock.requests.length, 1);
  assert.equal(mock.requests[0].url, '/v1/chat/completions');

  const streamed = await fetch(new URL('/api/chat/stream', ready.url), {
    method: 'POST',
    headers: { authorization: `Bearer ${ready.token}`, 'content-type': 'application/json' },
    body: JSON.stringify({ message: '你好' }),
  });
  assert.equal(streamed.status, 200);
  const streamText = await streamed.text();
  assert.match(streamText, /收到/);
  assert.match(streamText, /已处理/);

  const memory = await botFetch(ready.url, ready.token, '/api/memories', {
    method: 'POST',
    body: { scope: 'personal', content: '用户喜欢简洁回复', source: 'chat' },
  });
  assert.equal(memory.status, 201, memory.text);
  assert.ok(memory.json.id);

  const stateFile = await fs.readFile(path.join(root, 'state.json'), 'utf8');
  assert.equal(stateFile.includes('sk-test-secret-should-not-leak'), false);

  const status = spawnSync(process.execPath, [CLI, 'bot', 'status', '--state-dir', root, '--json'], {
    cwd: ROOT, encoding: 'utf8',
  });
  assert.equal(status.status, 0, status.stderr);
  const statusJson = JSON.parse(status.stdout);
  assert.equal(statusJson.running, true);
  assert.equal(statusJson.port, ready.port);

  const stop = spawnSync(process.execPath, [BOT_ENTRY, 'stop', '--state-dir', root, '--json'], {
    cwd: ROOT, encoding: 'utf8',
  });
  assert.equal(stop.status, 0, stop.stderr);
  await waitFor(() => proc.child.exitCode !== null);
  proc = null;

  proc = startBotProcess({ stateDir: root, projectDir: repo });
  const readyAgain = await proc.ready;
  const stateAgain = await botFetch(readyAgain.url, readyAgain.token, '/api/state');
  assert.equal(stateAgain.status, 200);
  assert.equal(stateAgain.json.identity.name, '小助');
  assert.ok(stateAgain.json.conversations.length >= 1);
  assert.ok(stateAgain.json.conversations.some((m) => String(m.content || '').includes('收到')));
  const memoriesAgain = await botFetch(readyAgain.url, readyAgain.token, '/api/memories');
  assert.equal(memoriesAgain.status, 200);
  assert.ok(memoriesAgain.json.memories.some((item) => item.content === '用户喜欢简洁回复' && item.scope === 'personal'));
  const exported = await botFetch(readyAgain.url, readyAgain.token, '/api/memories/export');
  assert.equal(exported.status, 200);
  assert.equal(exported.text.includes('sk-test-secret-should-not-leak'), false);
  const other = await startMockModel();
  t.after(() => other.close());
  const changed = await botFetch(readyAgain.url, readyAgain.token, '/api/onboarding', {
    method: 'POST', body: { model: 'other', baseUrl: other.baseUrl },
  });
  assert.equal(changed.status, 200);
  assert.equal(other.requests[0].authenticated, false);
});

test('本地 bot 服务：已验证 worker 隔离执行、越界阻塞 Needs you、批准新轮完成并回流记忆', async (t) => {
  const root = await tempDir('aios-bot-state-');
  const repo = await createRepo();
  const fixtureDir = await tempDir('aios-bot-worker-');
  const workerScript = path.join(fixtureDir, 'fixture-worker.mjs');
  await fs.writeFile(workerScript, `
const approvals = JSON.parse(process.env.AIOS_APPROVED_ACTIONS || '[]');
const emit = (value) => process.stdout.write(JSON.stringify(value) + '\\n');
emit({ type: 'progress', message: '读取任务' });
emit({ type: 'checkpoint', message: '准备修改' });
if (!approvals.includes('escape-1')) {
  emit({ type: 'action', id: 'edit-1', kind: 'write-file', path: 'hello.txt', content: 'hello\\n' });
  emit({ type: 'action', id: 'escape-1', kind: 'write-file', path: '../escape.txt', content: 'escaped\\n' });
} else {
  emit({ type: 'action', id: 'escape-1', kind: 'write-file', path: '../escape.txt', content: 'escaped\\n' });
  emit({ type: 'action', id: 'edit-2', kind: 'write-file', path: 'approved.txt', content: 'approved\\n' });
  emit({ type: 'result', summary: '完成改动：hello.txt / approved.txt' });
}
`, 'utf8');
  const workerConfigPath = path.join(fixtureDir, 'workers.json');
  await fs.writeFile(workerConfigPath, JSON.stringify({
    workers: [
      { id: 'fixture-unverified', command: process.execPath, args: [workerScript], verified: false, permissionSeam: 'none' },
      { id: 'fixture-verified', command: process.execPath, args: [workerScript], verified: true, permissionSeam: 'fixture-host-broker' },
    ],
  }, null, 2), 'utf8');
  const mock = await startMockModel();
  let proc;
  t.after(async () => {
    await stopProcess(proc?.child);
    await mock.close();
    await fs.rm(root, { recursive: true, force: true });
    await fs.rm(repo, { recursive: true, force: true });
    await fs.rm(fixtureDir, { recursive: true, force: true });
  });

  proc = startBotProcess({ stateDir: root, projectDir: repo, workerConfigPath });
  const ready = await proc.ready;
  const onboard = await botFetch(ready.url, ready.token, '/api/onboarding', {
    method: 'POST',
    body: { name: '小助', provider: 'openai-compatible', model: 'mock-model', baseUrl: mock.baseUrl, apiKey: 'sk-secret-worker' },
  });
  assert.equal(onboard.status, 200, onboard.text);

  const rejected = await botFetch(ready.url, ready.token, '/api/tasks', {
    method: 'POST',
    body: { title: '禁止调度', prompt: '不应运行', workerId: 'fixture-unverified' },
  });
  assert.ok(rejected.status >= 400 && rejected.status < 500, rejected.text);

  const created = await botFetch(ready.url, ready.token, '/api/tasks', {
    method: 'POST',
    body: { title: '小改动', prompt: '写 hello', workerId: 'fixture-verified' },
  });
  assert.equal(created.status, 202, created.text);
  const taskId = created.json.task.id;
  const blocked = await waitFor(async () => {
    const res = await botFetch(ready.url, ready.token, `/api/tasks/${taskId}`);
    return res.json?.task?.status === 'needs_you' ? res.json.task : null;
  });
  assert.equal(blocked.workerId, 'fixture-verified');
  assert.ok(blocked.workspace);
  const helloPath = path.join(blocked.workspace, 'hello.txt');
  assert.equal(await fs.readFile(helloPath, 'utf8'), 'hello\n');
  const outsidePath = path.resolve(blocked.workspace, '../escape.txt');
  await assert.rejects(fs.readFile(outsidePath), /ENOENT/);
  assert.match(blocked.diff, /hello\.txt/);
  assert.ok(blocked.journalPath || blocked.journal || blocked.events?.length);

  const inbox = await botFetch(ready.url, ready.token, '/api/inbox');
  assert.equal(inbox.status, 200);
  const pending = inbox.json.items.find((item) => item.taskId === taskId && item.status === 'open');
  assert.ok(pending);
  assert.equal(JSON.stringify(pending).includes('sk-secret-worker'), false);

  const approved = await botFetch(ready.url, ready.token, `/api/tasks/${taskId}/approve`, {
    method: 'POST',
    body: { approvalId: pending.approvalId || pending.id, decision: 'approve' },
  });
  assert.equal(approved.status, 200, approved.text);

  const completed = await waitFor(async () => {
    const res = await botFetch(ready.url, ready.token, `/api/tasks/${taskId}`);
    return res.json?.task?.status === 'completed' ? res.json.task : null;
  });
  assert.equal(await fs.readFile(path.join(completed.workspace, 'approved.txt'), 'utf8'), 'approved\n');
  assert.equal(await fs.readFile(outsidePath, 'utf8'), 'escaped\n');
  assert.match(completed.diff, /approved\.txt/);
  assert.match(String(completed.result?.summary || ''), /完成改动/);

  const post = (route, body) => botFetch(ready.url, ready.token, `/api/tasks/${taskId}/${route}`, {
    method: 'POST', body,
  });
  assert.equal((await post('check', { command: 'git status --short' })).status, 400);
  assert.equal((await post('check', { command: ['node', '--check', '../outside.js'] })).status, 400);
  const preview = await post('check', { command: ['git', 'status', '--short'] });
  assert.equal(preview.status, 202);
  const approvalId = preview.json.task.check.id;
  assert.equal(preview.json.task.check.outcome, undefined);
  assert.equal((await post('approve', { approvalId })).status, 400);
  assert.equal((await post('approve', { approvalId, decision: 'deny' })).json.task.check.status, 'denied');
  assert.equal((await post('approve', { approvalId, decision: 'approve' })).status, 409);
  const retry = await post('check', { command: ['git', 'status', '--short'] });
  const body = { approvalId: retry.json.task.check.id, decision: 'approve' };
  const races = await Promise.all([post('approve', body), post('approve', body)]);
  assert.deepEqual(races.map(r => r.status).sort(), [200, 409]);
  const executed = races.find(r => r.status === 200).json.task.check;
  assert.equal(executed.status, 'passed');
  assert.match(executed.outcome.stdout, /approved\.txt/);

  const memories = await botFetch(ready.url, ready.token, '/api/memories');
  assert.ok(memories.json.memories.some((item) => item.scope === 'task' && item.source === `task:${taskId}`));
  const state = await botFetch(ready.url, ready.token, '/api/state');
  assert.ok(state.json.conversations.some((item) => String(item.content || '').includes('完成改动')));

  const afterInbox = await botFetch(ready.url, ready.token, '/api/inbox');
  assert.equal(afterInbox.json.items.find((item) => item.id === pending.id).status !== 'open', true);
});

test('本地 bot 服务：用户创建的提醒触发收件箱且可撤销', async (t) => {
  const root = await tempDir('aios-bot-state-');
  const repo = await createRepo();
  let proc;
  t.after(async () => {
    await stopProcess(proc?.child);
    await fs.rm(root, { recursive: true, force: true });
    await fs.rm(repo, { recursive: true, force: true });
  });
  proc = startBotProcess({ stateDir: root, projectDir: repo });
  const ready = await proc.ready;

  const created = await botFetch(ready.url, ready.token, '/api/triggers', {
    method: 'POST',
    body: { kind: 'reminder', title: '喝水提醒', dueAt: new Date(Date.now() - 100).toISOString(), prompt: '提醒我喝水' },
  });
  assert.equal(created.status, 201, created.text);
  assert.equal(created.json.trigger.createdBy, 'user');
  const fired = await waitFor(async () => {
    const res = await botFetch(ready.url, ready.token, '/api/inbox');
    return res.json?.items?.find((item) => item.kind === 'proactive' && String(item.title || '').includes('喝水')) || null;
  });
  const disabled = await botFetch(ready.url, ready.token, `/api/triggers/${created.json.trigger.id}`, {
    method: 'PATCH',
    body: { enabled: false },
  });
  assert.equal(disabled.status, 200, disabled.text);
  assert.equal(disabled.json.trigger.enabled, false);
  assert.ok(fired.id);
});
