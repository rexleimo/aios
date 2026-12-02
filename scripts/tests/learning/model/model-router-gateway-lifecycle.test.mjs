// 网关后台托管生命周期（#44）：start/status/stop 的客观事实判定。
// 单元用注入 impl（零进程）；末尾一条真实集成（起真网关→查状态→停→端口关闭），零扣费、必清理。
import assert from 'node:assert/strict';
import { createHash } from 'node:crypto';
import { EventEmitter } from 'node:events';
import fs from 'node:fs';
import http from 'node:http';
import net from 'node:net';
import os from 'node:os';
import path from 'node:path';
import test from 'node:test';

import { resolveNativeRuntime } from '../../../lib/foundation/platform/native-runtime.mjs';
import { claudeSettings, piModels } from '../../../lib/tooling/model-router/connect/artifacts.mjs';
import {
  GATEWAY_DEFAULT_PORT,
  GATEWAY_HOST,
  buildGatewayLaunchSpec,
  describeConnect,
  gatewayPidPath,
  gatewayStatus,
  isPidAlive,
  probePort,
  readGatewayPid,
  resolveAiosScript,
  startGatewayDaemon,
  stopGatewayDaemon,
  waitForPort,
} from '../../../lib/tooling/model-router/lifecycle/daemon.mjs';

const fakeRuntime = () => ({ command: '/native/aios-native', args: ['gateway'] });

// 内存 fs：只实现生命周期用到的几个方法，键是绝对路径。
function memFs(seed = {}) {
  const files = new Map(Object.entries(seed));
  const dirs = new Set();
  return {
    files,
    readFileSync: (file) => {
      if (!files.has(file)) { const error = new Error('ENOENT'); error.code = 'ENOENT'; throw error; }
      return files.get(file);
    },
    writeFileSync: (file, content) => { files.set(file, String(content)); },
    existsSync: (file) => files.has(file),
    unlinkSync: (file) => { if (!files.delete(file)) { const error = new Error('ENOENT'); error.code = 'ENOENT'; throw error; } },
    mkdirSync: (dir) => { dirs.add(dir); },
  };
}

function fakeSocket({ open }) {
  const socket = new EventEmitter();
  socket.destroy = () => {};
  queueMicrotask(() => {
    if (open) socket.emit('connect');
    else socket.emit('error', Object.assign(new Error('ECONNREFUSED'), { code: 'ECONNREFUSED' }));
  });
  return socket;
}

const pidRecord = (pid, port = GATEWAY_DEFAULT_PORT) => JSON.stringify({ pid, port, url: `http://127.0.0.1:${port}`, startedAt: 'x' });

test('isPidAlive：signal 0 探测；ESRCH=死，EPERM=活（属别人），非法 pid=死', () => {
  assert.equal(isPidAlive(123, () => {}), true);
  assert.equal(isPidAlive(123, () => { throw Object.assign(new Error('x'), { code: 'ESRCH' }); }), false);
  assert.equal(isPidAlive(123, () => { throw Object.assign(new Error('x'), { code: 'EPERM' }); }), true);
  assert.equal(isPidAlive(0, () => {}), false);
  assert.equal(isPidAlive(-1, () => {}), false);
});

test('probePort：连上=true，拒绝/超时=false，且 socket 被销毁', async () => {
  let destroyed = 0;
  const connectImpl = (opts, onConnect) => {
    const socket = fakeSocket({ open: true });
    const originalDestroy = socket.destroy;
    socket.destroy = () => { destroyed += 1; originalDestroy(); };
    queueMicrotask(() => onConnect?.());
    return socket;
  };
  assert.equal(await probePort(8686, { connectImpl }), true);
  assert.ok(destroyed >= 1);
  assert.equal(await probePort(8686, { connectImpl: () => fakeSocket({ open: false }) }), false);
});

test('waitForPort：达到期望即返回 true；始终不达则超时 false（不无限等）', async () => {
  let calls = 0;
  const probeImpl = async () => { calls += 1; return calls >= 3; };
  assert.equal(await waitForPort(8686, true, { probeImpl, sleepImpl: async () => {}, attempts: 5 }), true);
  assert.equal(calls, 3);
  assert.equal(await waitForPort(8686, true, { probeImpl: async () => false, sleepImpl: async () => {}, attempts: 4 }), false);
});

test('startGatewayDaemon：已在跑则幂等返回 alreadyRunning，不再 spawn', async () => {
  const stateDir = '/state';
  const fsImpl = memFs({ [gatewayPidPath(stateDir)]: pidRecord(999, 8686) });
  let spawned = 0;
  const result = await startGatewayDaemon({
    rootDir: '/install', stateDir, fsImpl,
    killImpl: () => {}, probeImpl: async () => true,
    spawnImpl: () => { spawned += 1; return { pid: 1, unref() {} }; },
  });
  assert.equal(result.ok, true);
  assert.equal(result.alreadyRunning, true);
  assert.equal(result.pid, 999);
  assert.equal(spawned, 0);
});

test('startGatewayDaemon：成功写 pidfile，调用 aios-native gateway 且 CWD 被挪出安装树（不留升级锁）', async () => {
  const stateDir = '/state';
  const configPath = '/cfg/model-registry.json';
  const fsImpl = memFs({ [configPath]: '{"models":{},"providers":{}}\n' });
  let captured;
  const result = await startGatewayDaemon({
    rootDir: process.cwd(), stateDir, configPath, fsImpl,
    resolveRuntimeImpl: fakeRuntime,
    killImpl: () => {}, probeImpl: async () => true, sleepImpl: async () => {},
    spawnImpl: (cmd, args, opts) => { captured = { cmd, args, opts }; return { pid: 4242, unref() {} }; },
  });
  assert.equal(result.ok, true);
  assert.equal(result.pid, 4242);
  assert.equal(captured.cmd, '/native/aios-native');
  assert.equal(captured.opts.detached, true);
  assert.equal(captured.opts.stdio, 'ignore');
  // 测试 cwd 在安装树内 → 必须被改选到主目录，绝不把 CWD 钉在树里。
  assert.equal(captured.opts.cwd, os.homedir());
  assert.deepEqual(captured.args, [
    'gateway', '--host', GATEWAY_HOST, '--port', String(GATEWAY_DEFAULT_PORT),
    '--config', configPath, '--state-dir', stateDir,
  ]);
  const written = JSON.parse(fsImpl.readFileSync(gatewayPidPath(stateDir)));
  assert.equal(written.pid, 4242);
  assert.equal(written.port, GATEWAY_DEFAULT_PORT);
});

test('startGatewayDaemon：原生网关缺失时 fail-closed 返回 native-runtime-unavailable', async () => {
  const fsImpl = memFs();
  const result = await startGatewayDaemon({
    rootDir: '/empty-install', stateDir: '/state', fsImpl,
    resolveRuntimeImpl: () => { throw new Error('Native Gateway runtime unavailable; build or update the native runtime.'); },
  });
  assert.equal(result.ok, false);
  assert.equal(result.error, 'native-runtime-unavailable');
  assert.match(result.detail, /Native Gateway runtime unavailable/u);
});

test('startGatewayDaemon：端口起不来 → 失败、收掉子进程、删 pidfile（不留孤儿）', async () => {
  const stateDir = '/state';
  const fsImpl = memFs();
  const signals = [];
  const result = await startGatewayDaemon({
    rootDir: '/install', stateDir, fsImpl,
    resolveRuntimeImpl: fakeRuntime,
    killImpl: (pid, sig) => { signals.push([pid, sig]); },
    probeImpl: async () => false, sleepImpl: async () => {},
    spawnImpl: () => ({ pid: 5555, unref() {} }),
  });
  assert.equal(result.ok, false);
  assert.equal(result.error, 'gateway-failed-to-start');
  assert.deepEqual(signals, [[5555, 'SIGTERM']]);
  assert.equal(fsImpl.existsSync(gatewayPidPath(stateDir)), false);
});

test('startGatewayDaemon：spawn 抛错 → spawn-failed，不写 pidfile', async () => {
  const fsImpl = memFs();
  const result = await startGatewayDaemon({
    rootDir: '/install', stateDir: '/state', fsImpl,
    resolveRuntimeImpl: fakeRuntime,
    spawnImpl: () => { throw new Error('boom'); },
  });
  assert.equal(result.ok, false);
  assert.equal(result.error, 'spawn-failed');
  assert.equal(fsImpl.existsSync(gatewayPidPath('/state')), false);
});

test('stopGatewayDaemon：无 pidfile 时区分 not-running 与 not-managed（外部前台）', async () => {
  const fsImpl = memFs();
  const down = await stopGatewayDaemon({ stateDir: '/state', fsImpl, probeImpl: async () => false });
  assert.equal(down.reason, 'not-running');
  const external = await stopGatewayDaemon({ stateDir: '/state', fsImpl, probeImpl: async () => true });
  assert.equal(external.reason, 'not-managed');
  assert.equal(external.stopped, false);
});

test('stopGatewayDaemon：pid 已死 → stale-pid，清理 pidfile', async () => {
  const stateDir = '/state';
  const fsImpl = memFs({ [gatewayPidPath(stateDir)]: pidRecord(777) });
  const result = await stopGatewayDaemon({ stateDir, fsImpl, killImpl: () => { throw Object.assign(new Error('x'), { code: 'ESRCH' }); }, probeImpl: async () => false });
  assert.equal(result.reason, 'stale-pid');
  assert.equal(fsImpl.existsSync(gatewayPidPath(stateDir)), false);
});

test('stopGatewayDaemon：SIGTERM 优雅停，等端口关闭后删 pidfile', async () => {
  const stateDir = '/state';
  const fsImpl = memFs({ [gatewayPidPath(stateDir)]: pidRecord(888) });
  const signals = [];
  let open = true;
  const result = await stopGatewayDaemon({
    stateDir, fsImpl,
    killImpl: (pid, sig) => { if (sig === 0) return; signals.push(sig); if (sig === 'SIGTERM') open = false; },
    probeImpl: async () => open, sleepImpl: async () => {},
  });
  assert.equal(result.stopped, true);
  assert.equal(result.reason, 'stopped');
  assert.deepEqual(signals, ['SIGTERM']);
  assert.equal(fsImpl.existsSync(gatewayPidPath(stateDir)), false);
});

test('stopGatewayDaemon：SIGTERM 不停则 SIGKILL 兜底', async () => {
  const stateDir = '/state';
  const fsImpl = memFs({ [gatewayPidPath(stateDir)]: pidRecord(999) });
  const signals = [];
  let open = true;
  const result = await stopGatewayDaemon({
    stateDir, fsImpl,
    killImpl: (pid, sig) => { if (sig === 0) return; signals.push(sig); if (sig === 'SIGKILL') open = false; },
    probeImpl: async () => open, sleepImpl: async () => {},
  });
  assert.deepEqual(signals, ['SIGTERM', 'SIGKILL']);
  assert.equal(result.stopped, true);
});

test('gatewayStatus：running/managed/stale 三态如实，不拿残留 pidfile 冒充运行', async () => {
  const stateDir = '/state';
  const seeded = memFs({ [gatewayPidPath(stateDir)]: pidRecord(1234, 8686) });
  const live = await gatewayStatus({ stateDir, fsImpl: seeded, killImpl: () => {}, probeImpl: async () => true });
  assert.equal(live.running, true);
  assert.equal(live.managed, true);
  assert.equal(live.stale, false);
  const dead = await gatewayStatus({ stateDir, fsImpl: seeded, killImpl: () => { throw Object.assign(new Error('x'), { code: 'ESRCH' }); }, probeImpl: async () => false });
  assert.equal(dead.running, false);
  assert.equal(dead.managed, false);
  assert.equal(dead.stale, true);
  const empty = await gatewayStatus({ stateDir: '/none', fsImpl: memFs(), probeImpl: async () => false });
  assert.equal(empty.running, false);
  assert.equal(empty.pid, null);
});

test('describeConnect reads current artifacts independently of the recovery journal', () => {
  const stateDir = '/state';
  const gatewayUrl = 'http://127.0.0.1:8686';
  const stateFile = path.join(stateDir, 'connect-state.json');
  const claudeArtifact = claudeSettings(gatewayUrl);
  const piArtifact = piModels(gatewayUrl, 'aios/model/Mixed%2FID%252F');
  const claudeFile = path.join(stateDir, claudeArtifact.relPath);
  const piFile = path.join(stateDir, piArtifact.relPath);
  const digest = (text) => createHash('sha256').update(text).digest('hex');
  const describe = () => describeConnect(stateDir, fsImpl, { clients: ['claude', 'codex', 'pi'] });
  const stateText = JSON.stringify({
    mode: 'isolated', targetRefVersion: 1, gatewayUrl, clients: ['claude', 'pi'],
    targets: { claude: 'auto', pi: 'model:Mixed%2FID%252F' },
    artifactHashes: { claude: digest(claudeArtifact.content), pi: digest(piArtifact.content) },
  });
  const fsImpl = memFs({ [stateFile]: stateText });
  const journalOnly = describe();
  assert.equal(journalOnly.connected, false, 'a journal does not establish a current connection');
  for (const client of journalOnly.clients) {
    assert.equal(client.connected, false);
    assert.equal(client.readback.status, 'missing');
    assert.equal(client.recovery.status, client.client === 'codex' ? 'none' : 'available');
  }
  fsImpl.writeFileSync(claudeFile, '{}');
  fsImpl.writeFileSync(piFile, '{}');
  assert.equal(describe().connected, false, 'artifact existence alone is not a connection');
  fsImpl.writeFileSync(claudeFile, claudeArtifact.content);
  fsImpl.writeFileSync(piFile, piArtifact.content);
  const before = new Map(fsImpl.files);
  const info = describe();
  assert.equal(info.connected, true);
  assert.deepEqual(fsImpl.files, before, 'readback does not modify artifacts or recovery metadata');
  const claude = info.clients.find((c) => c.client === 'claude');
  const codex = info.clients.find((c) => c.client === 'codex');
  const pi = info.clients.find((c) => c.client === 'pi');
  assert.equal(claude.connected, true);
  assert.equal(claude.artifactExists, true);
  assert.equal(claude.target, 'auto');
  assert.equal(claude.ownership.status, 'owned');
  assert.equal(claude.readback.status, 'connected');
  assert.match(claude.launch, /^claude --settings /u);
  assert.equal(codex.connected, false);
  assert.equal(codex.artifactExists, false);
  assert.match(codex.launch, /CODEX_HOME=/u);
  assert.equal(pi.connected, true);
  assert.equal(pi.target, 'model:Mixed%2FID%252F');
  assert.equal(pi.defaultTarget, pi.target);
  assert.equal(pi.ownership.status, 'owned');
  assert.match(pi.launch, /--provider aios-gateway --model 'aios\/model\/Mixed%2FID%252F'$/u);
  fsImpl.unlinkSync(stateFile);
  const unowned = describe();
  assert.equal(unowned.connected, true, 'parsed current artifacts remain connected without a journal');
  for (const client of unowned.clients.filter((c) => c.client !== 'codex')) {
    assert.equal(client.ownership.status, 'unowned');
    assert.equal(client.recovery.status, 'none');
  }
  fsImpl.writeFileSync(stateFile, stateText);
  const changed = JSON.parse(claudeArtifact.content);
  changed.env.ANTHROPIC_MODEL = 'aios/group/team%2Fone';
  changed.env.ANTHROPIC_AUTH_TOKEN = 'fixture-readback-secret';
  fsImpl.writeFileSync(claudeFile, JSON.stringify(changed));
  const current = describe();
  const drift = current.clients.find((c) => c.client === 'claude');
  assert.equal(drift.connected, true);
  assert.equal(drift.target, 'group:team%2Fone');
  assert.equal(drift.defaultTarget, 'auto');
  assert.equal(drift.readback.status, 'drift');
  assert.equal(drift.ownership.status, 'drift');
  assert.equal(current.clients.find((c) => c.client === 'pi').connected, true);
  assert.doesNotMatch(JSON.stringify(current), /fixture-readback-secret|ANTHROPIC_AUTH_TOKEN|apiKey/u);
  fsImpl.unlinkSync(claudeFile);
  fsImpl.unlinkSync(piFile);
  assert.equal(describe().connected, false);
  assert.equal(fsImpl.readFileSync(stateFile), stateText, 'stale journal stays untouched when artifacts disappear');
});

test('resolveAiosScript 指向真实存在的 scripts/aios.mjs', () => {
  const script = resolveAiosScript();
  assert.equal(path.basename(script), 'aios.mjs');
  assert.equal(path.basename(path.dirname(script)), 'scripts');
  assert.ok(fs.existsSync(script));
});

// 真实端到端生命周期：通过 daemon.mjs 启动纯 Go aios-native gateway，打本地 mock upstream 验证 /health、/v1/models、SSE 流式推理、优雅停机无孤儿。
test('真实生命周期：aios-native gateway start→health/models/SSE→stop→端口关闭，无孤儿', { timeout: 60_000 }, async (t) => {
  const repoRoot = path.resolve(resolveAiosScript(), '..', '..');
  if (!resolveNativeRuntime(repoRoot, { service: 'gateway' })) {
    t.skip('aios-native gateway binary not built in dist/native');
    return;
  }
  const stateDir = fs.mkdtempSync(path.join(os.tmpdir(), 'aios-gw-life-'));
  const home = path.join(stateDir, 'home');
  const registryRoot = path.join(stateDir, 'runtime');
  fs.mkdirSync(home);
  fs.mkdirSync(path.join(registryRoot, 'memory', 'specs'), { recursive: true });

  const upstream = http.createServer((req, res) => {
    if (req.url === '/v1/chat/completions' && req.method === 'POST') {
      res.writeHead(200, { 'content-type': 'text/event-stream', 'cache-control': 'no-cache' });
      res.write('data: {"id":"chatcmpl-smoke","object":"chat.completion.chunk","model":"mock-chat","choices":[{"index":0,"delta":{"role":"assistant","content":"hello "},"finish_reason":null}]}\n\n');
      res.write('data: {"id":"chatcmpl-smoke","object":"chat.completion.chunk","model":"mock-chat","choices":[{"index":0,"delta":{"content":"native-gateway"},"finish_reason":"stop"}]}\n\n');
      res.end('data: [DONE]\n\n');
      return;
    }
    res.writeHead(404).end();
  });
  await new Promise((resolve) => upstream.listen(0, '127.0.0.1', resolve));
  const upstreamPort = upstream.address().port;

  const registryPath = path.join(registryRoot, 'memory', 'specs', 'model-registry.json');
  fs.writeFileSync(registryPath, `${JSON.stringify({
    schemaVersion: 2,
    activeModel: 'smoke-chat',
    providers: {
      mock: { baseUrl: `http://127.0.0.1:${upstreamPort}`, authMode: 'none', endpointStyle: 'standard', protocols: ['openai-chat'] },
    },
    models: {
      'smoke-chat': { provider: 'mock', upstreamModel: 'mock-chat', protocols: ['openai-chat'], label: 'Smoke Chat' },
    },
  }, null, 2)}\n`);

  const env = { ...process.env, HOME: home, AIOS_HOME: path.join(home, '.aios'), AIOS_GATEWAY_STATE_DIR: stateDir };
  const port = await new Promise((resolve, reject) => {
    const server = net.createServer();
    server.on('error', reject);
    server.listen(0, '127.0.0.1', () => { const { port: free } = server.address(); server.close(() => resolve(free)); });
  });
  t.after(async () => {
    await stopGatewayDaemon({ stateDir }).catch(() => {});
    await new Promise((resolve) => upstream.close(() => resolve()));
    fs.rmSync(stateDir, { recursive: true, force: true });
  });

  assert.notEqual(port, 3126, 'never use the protected live service port');
  const spec = buildGatewayLaunchSpec({ rootDir: repoRoot, registryRoot, port, stateDir });
  assert.ok(spec.args.includes('--config') && spec.args.includes(registryPath));

  const started = await startGatewayDaemon({ rootDir: repoRoot, registryRoot, env, port, stateDir });
  assert.equal(started.ok, true, `start failed: ${started.error || ''} ${started.detail || ''}`);
  const running = await gatewayStatus({ stateDir, home, port });
  assert.equal(running.running, true);
  assert.equal(running.managed, true);
  assert.equal(running.pid, started.pid);

  const healthRes = await fetch(`http://127.0.0.1:${port}/health`);
  assert.equal(healthRes.status, 200);
  const health = await healthRes.json();
  assert.equal(health.ok, true);
  assert.equal(health.ready, true);
  assert.equal(health.readyModels, 1);

  const modelsRes = await fetch(`http://127.0.0.1:${port}/v1/models`);
  assert.equal(modelsRes.status, 200);
  const modelsBody = await modelsRes.json();
  assert.equal(modelsBody.object, 'list');
  assert.ok(modelsBody.data.some((m) => m.id === 'smoke-chat'));

  const sseRes = await fetch(`http://127.0.0.1:${port}/v1/chat/completions`, {
    method: 'POST',
    headers: { 'content-type': 'application/json' },
    body: JSON.stringify({ model: 'smoke-chat', stream: true, messages: [{ role: 'user', content: 'ping' }] }),
  });
  assert.equal(sseRes.status, 200);
  assert.match(sseRes.headers.get('content-type') || '', /text\/event-stream/u);
  const sseText = await sseRes.text();
  assert.ok(sseText.includes('hello '));
  assert.ok(sseText.includes('native-gateway'));
  assert.ok(sseText.includes('data: [DONE]'));

  const stopped = await stopGatewayDaemon({ stateDir });
  assert.equal(stopped.stopped, true);
  const after = await gatewayStatus({ stateDir, home, port });
  assert.equal(after.running, false);
  assert.equal(await probePort(port), false, '端口必须真的关闭，不留孤儿');
});
