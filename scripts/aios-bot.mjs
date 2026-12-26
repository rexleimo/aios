#!/usr/bin/env node
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { spawn } from 'node:child_process';
import { fileURLToPath, pathToFileURL } from 'node:url';
import { discoverClients, publicWorkers } from './lib/bot/runtime/clients.mjs';
import { autostart } from './lib/bot/runtime/autostart.mjs';
import { pluginCommand } from './lib/bot/runtime/plugins.mjs';
import { defaultLocalAgentConfigPath, listLocalAgents, removeLocalAgent, runLocalAgentPreflight, saveLocalAgent } from './lib/bot/local-agent-config.mjs';

import { createBotService } from './lib/bot/service.mjs';

const PID_FILE = 'bot.pid.json';

function parseArgs(argv) {
  const args = [...argv];
  let command = 'start';
  if (args[0] && !args[0].startsWith('--')) command = args.shift();
  const flags = {};
  for (let i = 0; i < args.length; i += 1) {
    const token = args[i];
    if (!token.startsWith('--')) continue;
    const eq = token.indexOf('=');
    if (eq > 0) {
      flags[token.slice(2, eq)] = token.slice(eq + 1);
      continue;
    }
    const key = token.slice(2);
    if (key === 'no-open' || key === 'json' || key === 'help') {
      flags[key] = true;
      continue;
    }
    const next = args[i + 1];
    if (next !== undefined && !next.startsWith('--')) {
      flags[key] = next;
      i += 1;
    } else {
      flags[key] = true;
    }
  }
  return { command, flags };
}

function defaultStateDir() {
  return path.join(os.homedir(), '.aios', 'bot');
}

function pidFileFor(stateDir) {
  return path.join(path.resolve(stateDir || defaultStateDir()), PID_FILE);
}

function readPidFile(file) {
  try {
    return JSON.parse(fs.readFileSync(file, 'utf8'));
  } catch {
    return null;
  }
}

function isProcessAlive(pid) {
  if (!Number.isInteger(pid) || pid <= 0) return false;
  try {
    process.kill(pid, 0);
    return true;
  } catch {
    return false;
  }
}

function formatUrlHost(host) {
  return host.includes(':') && !host.startsWith('[') ? `[${host}]` : host;
}

async function healthCheck(host, port, timeoutMs = 800) {
  const controller = new AbortController();
  const timer = setTimeout(() => controller.abort(), timeoutMs);
  try {
    const response = await fetch(`http://${formatUrlHost(host)}:${port}/health`, { signal: controller.signal });
    return response.ok;
  } catch {
    return false;
  } finally {
    clearTimeout(timer);
  }
}

function writePidFile(file, data) {
  fs.mkdirSync(path.dirname(file), { recursive: true });
  const temp = `${file}.${process.pid}.tmp`;
  fs.writeFileSync(temp, `${JSON.stringify(data, null, 2)}\n`, 'utf8');
  fs.renameSync(temp, file);
}

function openBrowser(url) {
  try {
    let command;
    let args;
    if (process.platform === 'win32') {
      command = 'cmd.exe';
      args = ['/c', 'start', '', url];
    } else if (process.platform === 'darwin') {
      command = 'open';
      args = [url];
    } else {
      command = 'xdg-open';
      args = [url];
    }
    const child = spawn(command, args, { detached: true, stdio: 'ignore', windowsHide: true });
    child.on('error', () => {});
    child.unref();
  } catch {
    // best-effort browser open
  }
}

function parsePort(value, fallback) {
  if (value === undefined || value === true || value === '') return fallback;
  const port = Number(value);
  if (!Number.isInteger(port) || port < 0 || port > 65535) return fallback;
  return port;
}

async function requestGracefulShutdown(host, port, stateDir) {
  try {
    const token = fs.readFileSync(path.join(stateDir, 'auth-token'), 'utf8').trim();
    if (!token) return false;
    const response = await fetch(`http://${formatUrlHost(host)}:${port}/api/shutdown`, {
      method: 'POST',
      headers: { authorization: `Bearer ${token}` },
    });
    return response.ok;
  } catch {
    return false;
  }
}

async function runStart(flags) {
  const stateDir = path.resolve(String(flags['state-dir'] || defaultStateDir()));
  const pidFile = pidFileFor(stateDir);
  const existing = readPidFile(pidFile);
  if (flags.host !== undefined && flags.host !== '127.0.0.1') {
    throw new Error('AIOS Bot only supports 127.0.0.1');
  }
  if (existing && isProcessAlive(existing.pid) && await healthCheck(existing.host, existing.port)) {
    if (existing.host === '127.0.0.1' && Number.isInteger(existing.port) && !flags['no-open'] && !flags.json) {
      const token = fs.readFileSync(path.join(stateDir, 'auth-token'), 'utf8').trim();
      openBrowser(`http://127.0.0.1:${existing.port}/?token=${encodeURIComponent(token)}`);
      process.stdout.write(`AIOS Bot already running on 127.0.0.1:${existing.port}\n`);
      return;
    }
    throw new Error(`aios-bot already running (pid ${existing.pid} on ${existing.host}:${existing.port})`);
  }
  const projectDir = path.resolve(String(flags.project || process.cwd()));
  const host = String(flags.host || '127.0.0.1');
  const port = parsePort(flags.port, 17890);
  const workerConfigPath = flags['worker-config'] ? path.resolve(String(flags['worker-config'])) : defaultLocalAgentConfigPath({ ...process.env, AIOS_BOT_STATE_DIR: stateDir });
  const service = createBotService({ stateDir, projectDir, workerConfigPath, host, port });
  const info = await service.start();
  writePidFile(pidFile, {
    pid: process.pid,
    host: info.host,
    port: info.port,
    stateDir: info.stateDir,
    projectDir: info.projectDir,
    startedAt: new Date().toISOString(),
  });
  if (!flags['no-open']) openBrowser(info.url);
  if (flags.json) {
    process.stdout.write(`${JSON.stringify(info)}\n`);
  } else {
    process.stdout.write(`AIOS Bot listening on ${info.host}:${info.port}\n`);
  }
  let stopping = false;
  const shutdown = async () => {
    if (stopping) return;
    stopping = true;
    try { await service.stop(); } catch {}
    const current = readPidFile(pidFile);
    if (!current || current.pid === process.pid) {
      try { fs.rmSync(pidFile, { force: true }); } catch {}
    }
    process.exit(0);
  };
  process.on('SIGINT', () => { void shutdown(); });
  process.on('SIGTERM', () => { void shutdown(); });
  process.on('SIGHUP', () => { void shutdown(); });
}

async function runStatus(flags) {
  const stateDir = path.resolve(String(flags['state-dir'] || defaultStateDir()));
  const record = readPidFile(pidFileFor(stateDir));
  if (!record) {
    const out = { running: false, stateDir };
    process.stdout.write(`${JSON.stringify(out)}\n`);
    return;
  }
  const alive = isProcessAlive(record.pid);
  const healthy = alive ? await healthCheck(record.host, record.port) : false;
  const out = {
    running: Boolean(alive && healthy),
    pid: record.pid,
    host: record.host,
    port: record.port,
    stateDir,
  };
  process.stdout.write(`${JSON.stringify(out)}\n`);
}

async function waitForDead(pid, timeoutMs = 3000) {
  const started = Date.now();
  while (Date.now() - started < timeoutMs) {
    if (!isProcessAlive(pid)) return true;
    await new Promise((resolve) => setTimeout(resolve, 40));
  }
  return !isProcessAlive(pid);
}

async function runStop(flags) {
  const stateDir = path.resolve(String(flags['state-dir'] || defaultStateDir()));
  const file = pidFileFor(stateDir);
  const record = readPidFile(file);
  if (!record || !Number.isInteger(record.pid)) {
    process.stdout.write(`${JSON.stringify({ stopped: true, wasRunning: false })}\n`);
    return;
  }
  const alive = isProcessAlive(record.pid);
  const healthy = alive ? await healthCheck(record.host, record.port) : false;
  let wasRunning = Boolean(alive && healthy);
  if (wasRunning) {
    const graceful = await requestGracefulShutdown(record.host, record.port, stateDir);
    let dead = graceful ? await waitForDead(record.pid, 2000) : false;
    if (!dead) {
      try { process.kill(record.pid, 'SIGTERM'); } catch { wasRunning = false; }
      dead = await waitForDead(record.pid, 3000);
      if (!dead) {
        try { process.kill(record.pid, 'SIGKILL'); } catch {}
        await waitForDead(record.pid, 1000);
      }
    }
  }
  try { fs.rmSync(file, { force: true }); } catch {}
  process.stdout.write(`${JSON.stringify({ stopped: true, wasRunning, pid: record.pid })}\n`);
}

function usage() {
  process.stdout.write('aios bot desktop-start [--project DIR] [--state-dir DIR]  Start the desktop background service without opening a window\n');
  process.stdout.write('aios bot plugin pack --runtime node-v1|wasm-v1|litebox-v1 --id ID --file SOURCE --out BUNDLE [--inbox]\n');
  process.stdout.write('aios bot workers | autostart [status|enable|disable] [--dry-run] | plugin [runtimes|list|inspect|install|run|remove] [--file FILE] [--trust SHA256] [--id ID] [--input TEXT]\n');
  process.stdout.write('aios bot local-agents [list|preflight|save|remove] [--entry JSON] [--id ID] [--expected-revision SHA256] [--confirm] [--json]\n');
  process.stdout.write('Usage: aios bot [start|status|stop] [--state-dir DIR] [--project DIR] [--host 127.0.0.1] [--port PORT] [--worker-config FILE] [--no-open] [--json]\n');
}

export async function runBot(argv) {
  const { command, flags } = parseArgs(argv);
  if (flags.help || command === 'help') {
    usage();
    return;
  }
  if (command === 'start') return runStart(flags);
  if (command === 'status') return runStatus(flags);
  if (command === 'stop') return runStop(flags);
  const stateDir = path.resolve(String(flags['state-dir'] || defaultStateDir()));
  if (command === 'desktop-start') {
    const { startAtLogin } = await import('./lib/bot/runtime/desk/startup.mjs');
    const projectDir = path.resolve(String(flags.project || process.cwd()));
    const result = await startAtLogin({ projectDir, stateDir });
    process.stdout.write(JSON.stringify(result) + '\n');
    if (!result.ok) process.exitCode = 1;
    return;
  }
  const action = argv[1] && !argv[1].startsWith('--') ? argv[1] : undefined;
  if (command === 'workers') return console.log(JSON.stringify({ workers: publicWorkers(discoverClients()) }));
  if (command === 'local-agents') {
    const file = defaultLocalAgentConfigPath({ ...process.env, AIOS_BOT_STATE_DIR: stateDir });
    const entry = flags.entry ? JSON.parse(String(flags.entry)) : {};
    let result;
    if (!action || action === 'list') result = listLocalAgents(file);
    else if (action === 'preflight') result = { ...runLocalAgentPreflight(entry), revision: listLocalAgents(file).revision };
    else if (action === 'save') result = saveLocalAgent(entry, { file, expectedRevision: String(flags['expected-revision'] || ''), confirm: flags.confirm === true });
    else if (action === 'remove') result = removeLocalAgent(flags.id, { file, expectedRevision: String(flags['expected-revision'] || ''), confirm: flags.confirm === true });
    else throw new Error('unknown local-agent action');
    process.stdout.write(`${JSON.stringify(result)}\n`);
    if (!result.ok) process.exitCode = 1;
    return;
  }
  if (command === 'plugin') return console.log(JSON.stringify(await pluginCommand(action, flags, stateDir)));
  if (command === 'autostart') {
    const result = autostart(action || 'status', {
      entry: fileURLToPath(import.meta.url), stateDir, projectDir: path.resolve(String(flags.project || process.cwd())),
      dryRun: Boolean(flags['dry-run']),
    });
    return console.log(JSON.stringify(result));
  }
  process.stderr.write(`Unknown command: ${command}\n`);
  usage();
  process.exitCode = 1;
}

if (process.argv[1] && import.meta.url === pathToFileURL(process.argv[1]).href) runBot(process.argv.slice(2)).catch((error) => {
  process.stderr.write(`${error?.message || error}\n`);
  process.exitCode = 1;
});
