// 中文注释：网关的「后台托管」生命周期——把原本只能前台跑（Ctrl+C 停）的网关，扩展成可由界面一键启停的常驻服务。
// 单一事实源：启停探测都在这里，CLI 子命令（gateway-start/stop/status）与 GUI API 都调它，不各写一份进程管理。
//
// 三条纪律（与仓库进程管理一致）：
//   1. 长驻子进程的 CWD 绝不钉在安装树里（resolveCwdOutsideRootDir 是唯一 owner），否则每次启动都在给下一次升级上锁。
//   2. 只绑 127.0.0.1（信任边界由 serve.mjs 持有）；本层不持密钥、不发上游请求。
//   3. 状态是客观事实：pid 活着 + 端口应答才算「运行中」；pidfile 残留但进程已死 = stale，如实报告并清理，不冒充运行。
//
// 所有副作用（spawn/kill/fs/端口探测）都可注入，便于零进程单元测试；真实集成测试用默认 impl。
import { spawn as nodeSpawn } from 'node:child_process';
import fs from 'node:fs';
import net from 'node:net';
import os from 'node:os';
import path from 'node:path';
import { fileURLToPath } from 'node:url';

import { resolveCwdOutsideRootDir } from '../../../foundation/platform/aios-runtime-root.mjs';
import { resolveGatewayRuntime } from '../../../foundation/platform/native-runtime.mjs';
import { readConnectStatus } from '../connect/readback.mjs';
import { registryFilePath } from '../entry/registry.mjs';

export const GATEWAY_DEFAULT_PORT = 8686;
export const GATEWAY_HOST = '127.0.0.1';
const PID_FILE = 'gateway.pid.json';
const BUILTIN_REGISTRY_REL = path.join('scripts', 'lib', 'tooling', 'specs', 'registry', 'model-registry.json');

/** 安装树里的 scripts/aios.mjs；用于定位安装根与兼容测试。 */
export function resolveAiosScript(fromUrl = import.meta.url) {
  return path.resolve(path.dirname(fileURLToPath(fromUrl)), '../../../../aios.mjs');
}

export function resolveInstallRoot(rootDir, fromUrl = import.meta.url) {
  return rootDir ? path.resolve(rootDir) : path.resolve(resolveAiosScript(fromUrl), '..', '..');
}

/** 解析传给 aios-native gateway --config 的注册表路径（显式 > 磁盘 registry > 内置 seed）。 */
export function resolveGatewayConfigPath({ configPath = '', rootDir, registryRoot, fsImpl = fs } = {}) {
  if (configPath) return String(configPath);
  const installRoot = resolveInstallRoot(rootDir);
  const disk = registryFilePath({ rootDir: registryRoot || installRoot });
  if (fsImpl.existsSync?.(disk)) return disk;
  const builtin = path.join(installRoot, BUILTIN_REGISTRY_REL);
  if (fsImpl.existsSync?.(builtin)) return builtin;
  return '';
}

/** 构造纯 Go `aios-native gateway` 的启动规格，确保 CWD 位于安装树外（避免锁住 aios update）。 */
export function buildGatewayLaunchSpec({
  rootDir,
  registryRoot,
  configPath = '',
  host = GATEWAY_HOST,
  port = GATEWAY_DEFAULT_PORT,
  stateDir = defaultStateDir(),
  fsImpl = fs,
  resolveRuntimeImpl = resolveGatewayRuntime,
} = {}) {
  const installRoot = resolveInstallRoot(rootDir);
  const chosenPort = Number(port) || GATEWAY_DEFAULT_PORT;
  const chosenHost = String(host || GATEWAY_HOST).trim() || GATEWAY_HOST;
  const runtime = resolveRuntimeImpl(installRoot);
  const resolvedConfig = resolveGatewayConfigPath({ configPath, rootDir: installRoot, registryRoot, fsImpl });
  const args = [
    ...runtime.args,
    '--host', chosenHost,
    '--port', String(chosenPort),
    ...(resolvedConfig ? ['--config', resolvedConfig] : []),
    ...(stateDir ? ['--state-dir', stateDir] : []),
  ];
  const { cwd } = resolveCwdOutsideRootDir({ cwd: process.cwd(), rootDir: installRoot });
  return { command: runtime.command, args, cwd, host: chosenHost, port: chosenPort, configPath: resolvedConfig, stateDir };
}

export function defaultStateDir(env = process.env) {
  return String(env.AIOS_GATEWAY_STATE_DIR || path.join(os.homedir(), '.aios', 'gateway'));
}

export function gatewayPidPath(stateDir) {
  return path.join(stateDir, PID_FILE);
}

export function gatewayUrl(port) {
  return `http://${GATEWAY_HOST}:${port}`;
}

function readJsonFile(file, fsImpl) {
  try {
    return JSON.parse(fsImpl.readFileSync(file, 'utf8'));
  } catch {
    return null;
  }
}

export function readGatewayPid(stateDir, fsImpl = fs) {
  const record = readJsonFile(gatewayPidPath(stateDir), fsImpl);
  return record && Number.isFinite(record.pid) && record.pid > 0 ? record : null;
}

/** pid 是否活着：signal 0 只探测不发信号。ESRCH=死了；EPERM=活着但属别人（仍算活着）。 */
export function isPidAlive(pid, killImpl = process.kill.bind(process)) {
  if (!Number.isFinite(pid) || pid <= 0) return false;
  try {
    killImpl(pid, 0);
    return true;
  } catch (error) {
    return error?.code === 'EPERM';
  }
}

/** 端口是否应答：TCP 连一下即断，不发任何 HTTP 请求（零扣费、零副作用）。 */
export function probePort(port, { host = GATEWAY_HOST, timeoutMs = 400, connectImpl = net.createConnection } = {}) {
  return new Promise((resolve) => {
    let settled = false;
    const done = (value) => {
      if (settled) return;
      settled = true;
      resolve(value);
    };
    let socket;
    try {
      socket = connectImpl({ host, port, timeout: timeoutMs }, () => {
        socket.destroy();
        done(true);
      });
    } catch {
      done(false);
      return;
    }
    socket.once('error', () => {
      socket.destroy();
      done(false);
    });
    socket.once('timeout', () => {
      socket.destroy();
      done(false);
    });
  });
}

const sleep = (ms) => new Promise((resolve) => setTimeout(resolve, ms));

/** 轮询端口直到达到期望状态（开/关）；超时返回 false，不无限等。 */
export async function waitForPort(port, expectedOpen, { attempts = 40, delayMs = 250, probeImpl = probePort, sleepImpl = sleep } = {}) {
  for (let index = 0; index < attempts; index += 1) {
    if ((await probeImpl(port)) === expectedOpen) return true;
    if (index < attempts - 1) await sleepImpl(delayMs);
  }
  return false;
}

/** Parsed, redacted client facts stay separate from ownership and recovery. */
export function describeConnect(stateDir, fsImpl = fs, options = {}) {
  return readConnectStatus({ stateDir, fsImpl, ...options });
}

/**
 * 启动后台网关。幂等：已在跑就直接返回 alreadyRunning，不再 spawn 第二个。
 * 成功 = 端口真的应答（不是「spawn 没报错」）；起不来就清理 pidfile 并尝试收掉子进程，不留孤儿。
 */
export async function startGatewayDaemon({
  rootDir,
  registryRoot,
  configPath = '',
  host = GATEWAY_HOST,
  port = GATEWAY_DEFAULT_PORT,
  stateDir = defaultStateDir(),
  env = process.env,
  resolveRuntimeImpl = resolveGatewayRuntime,
  spawnImpl = nodeSpawn,
  killImpl = process.kill.bind(process),
  probeImpl = probePort,
  sleepImpl = sleep,
  fsImpl = fs,
  io = console,
} = {}) {
  const chosenPort = Number(port) || GATEWAY_DEFAULT_PORT;
  fsImpl.mkdirSync(stateDir, { recursive: true });

  const existing = readGatewayPid(stateDir, fsImpl);
  if (existing && isPidAlive(existing.pid, killImpl) && (await probeImpl(existing.port || chosenPort))) {
    return { ok: true, alreadyRunning: true, pid: existing.pid, port: existing.port || chosenPort, url: gatewayUrl(existing.port || chosenPort) };
  }

  let spec;
  try {
    spec = buildGatewayLaunchSpec({ rootDir, registryRoot, configPath, host, port: chosenPort, stateDir, fsImpl, resolveRuntimeImpl });
  } catch (error) {
    return { ok: false, error: 'native-runtime-unavailable', detail: error instanceof Error ? error.message : String(error), port: chosenPort };
  }
  let child;
  try {
    child = spawnImpl(spec.command, spec.args, { detached: true, stdio: 'ignore', cwd: spec.cwd, env, windowsHide: true });
    child.unref?.();
  } catch (error) {
    return { ok: false, error: 'spawn-failed', detail: error instanceof Error ? error.message : String(error), port: chosenPort };
  }
  if (!child?.pid) {
    return { ok: false, error: 'spawn-failed', detail: 'no child pid', port: chosenPort };
  }

  const url = gatewayUrl(chosenPort);
  fsImpl.writeFileSync(gatewayPidPath(stateDir), `${JSON.stringify({ pid: child.pid, port: chosenPort, url, startedAt: new Date().toISOString() }, null, 2)}\n`);

  const opened = await waitForPort(chosenPort, true, { probeImpl, sleepImpl });
  if (!opened) {
    try { killImpl(child.pid, 'SIGTERM'); } catch { /* 已退出 */ }
    try { fsImpl.unlinkSync(gatewayPidPath(stateDir)); } catch { /* 无文件 */ }
    io.error?.(`Gateway failed to open port ${chosenPort} within the startup window.`);
    return { ok: false, error: 'gateway-failed-to-start', pid: child.pid, port: chosenPort, url };
  }
  return { ok: true, alreadyRunning: false, pid: child.pid, port: chosenPort, url };
}

/**
 * 停止后台网关：只对有 pidfile 的托管进程发信号（SIGTERM 优雅停，必要时 SIGKILL 兜底），等端口真的关闭。
 * 没有 pidfile（外部前台启动）不擅自杀进程，如实报告 not-managed。
 */
export async function stopGatewayDaemon({
  stateDir = defaultStateDir(),
  killImpl = process.kill.bind(process),
  probeImpl = probePort,
  sleepImpl = sleep,
  fsImpl = fs,
} = {}) {
  const record = readGatewayPid(stateDir, fsImpl);
  if (!record) {
    const portOpen = await probeImpl(GATEWAY_DEFAULT_PORT);
    return { ok: true, stopped: false, reason: portOpen ? 'not-managed' : 'not-running', port: GATEWAY_DEFAULT_PORT };
  }
  const port = record.port || GATEWAY_DEFAULT_PORT;
  if (!isPidAlive(record.pid, killImpl)) {
    try { fsImpl.unlinkSync(gatewayPidPath(stateDir)); } catch { /* 无文件 */ }
    return { ok: true, stopped: false, reason: 'stale-pid', pid: record.pid, port };
  }
  try { killImpl(record.pid, 'SIGTERM'); } catch { /* 已退出 */ }
  let closed = await waitForPort(port, false, { probeImpl, sleepImpl });
  if (!closed && isPidAlive(record.pid, killImpl)) {
    try { killImpl(record.pid, 'SIGKILL'); } catch { /* 已退出 */ }
    closed = await waitForPort(port, false, { probeImpl, sleepImpl, attempts: 20 });
  }
  try { fsImpl.unlinkSync(gatewayPidPath(stateDir)); } catch { /* 无文件 */ }
  return { ok: true, stopped: closed, pid: record.pid, port, reason: closed ? 'stopped' : 'stop-timeout' };
}

/** 网关状态：运行中（端口应答）+ 是否托管（pid 活着）+ 接入事实。pidfile 残留但不可达 = stale。 */
export async function gatewayStatus({
  stateDir = defaultStateDir(),
  home = os.homedir(),
  port = GATEWAY_DEFAULT_PORT,
  killImpl = process.kill.bind(process),
  probeImpl = probePort,
  fsImpl = fs,
  clients,
} = {}) {
  const record = readGatewayPid(stateDir, fsImpl);
  const chosenPort = record?.port || Number(port) || GATEWAY_DEFAULT_PORT;
  const portOpen = await probeImpl(chosenPort);
  const pidAlive = record ? isPidAlive(record.pid, killImpl) : false;
  const connect = describeConnect(stateDir, fsImpl, { home, ...(clients ? { clients } : {}) });
  return {
    running: portOpen,
    managed: pidAlive && portOpen,
    stale: Boolean(record) && !portOpen,
    pid: record?.pid ?? null,
    port: chosenPort,
    url: gatewayUrl(chosenPort),
    stateDir,
    connected: connect.connected,
    clients: connect.clients,
  };
}

/** 前台运行纯 Go `aios-native gateway`（CWD 位于安装树外，转发 SIGINT/SIGTERM 优雅停机）。 */
export async function runGatewayForeground({
  rootDir,
  registryRoot,
  configPath = '',
  host = GATEWAY_HOST,
  port = GATEWAY_DEFAULT_PORT,
  stateDir = defaultStateDir(),
  env = process.env,
  fsImpl = fs,
  resolveRuntimeImpl = resolveGatewayRuntime,
  spawnImpl = nodeSpawn,
  io = console,
} = {}) {
  let spec;
  try {
    spec = buildGatewayLaunchSpec({ rootDir, registryRoot, configPath, host, port, stateDir, fsImpl, resolveRuntimeImpl });
  } catch (error) {
    io.error?.(`Gateway failed to start: ${error instanceof Error ? error.message : error}`);
    return { exitCode: 1 };
  }
  const child = spawnImpl(spec.command, spec.args, { cwd: spec.cwd, env, stdio: ['ignore', 'pipe', 'inherit'], windowsHide: true });
  let announced = false;
  child.stdout?.setEncoding?.('utf8');
  child.stdout?.on?.('data', (chunk) => {
    for (const line of String(chunk).split(/\r?\n/u).filter(Boolean)) {
      try {
        const event = JSON.parse(line);
        if (event?.event === 'gateway-listening' && !announced) {
          announced = true;
          io.log?.(`AIOS gateway listening on http://${event.host || spec.host}:${event.port || spec.port}`);
          if (stateDir) io.log?.(`Routing decisions logged to ${path.join(stateDir, 'decisions.jsonl')}`);
          io.log?.('Press Ctrl+C to stop.');
        }
      } catch { io.log?.(line); }
    }
  });
  const onSigint = () => { try { child.kill('SIGINT'); } catch { /* exited */ } };
  const onSigterm = () => { try { child.kill('SIGTERM'); } catch { /* exited */ } };
  process.once('SIGINT', onSigint);
  process.once('SIGTERM', onSigterm);
  const exitCode = await new Promise((resolve) => {
    child.once('error', (error) => { io.error?.(`Gateway failed to start: ${error.message}`); resolve(1); });
    child.once('exit', (code) => resolve(code ?? 0));
  });
  process.off('SIGINT', onSigint);
  process.off('SIGTERM', onSigterm);
  if (exitCode === 0) io.log?.('Gateway stopped.');
  return { exitCode };
}
