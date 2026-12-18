#!/usr/bin/env node
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { spawn } from 'node:child_process';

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
  if (existing && isProcessAlive(existing.pid) && await healthCheck(existing.host, existing.port)) {
    throw new Error(`aios-bot already running (pid ${existing.pid} on ${existing.host}:${existing.port})`);
  }
  const projectDir = path.resolve(String(flags.project || process.cwd()));
  const host = String(flags.host || '127.0.0.1');
  const port = parsePort(flags.port, 17890);
  const workerConfigPath = flags['worker-config'] ? path.resolve(String(flags['worker-config'])) : '';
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
    process.stdout.write(`AIOS Bot listening at ${info.url}\n`);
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
  process.stdout.write('Usage: aios-bot <start|status|stop> [--state-dir DIR] [--project DIR] [--host HOST] [--port PORT] [--worker-config FILE] [--no-open] [--json]\n');
}

async function main() {
  const { command, flags } = parseArgs(process.argv.slice(2));
  if (flags.help || command === 'help') {
    usage();
    return;
  }
  if (command === 'start') return runStart(flags);
  if (command === 'status') return runStatus(flags);
  if (command === 'stop') return runStop(flags);
  process.stderr.write(`Unknown command: ${command}\n`);
  usage();
  process.exitCode = 1;
}

main().catch((error) => {
  process.stderr.write(`${error?.message || error}\n`);
  process.exitCode = 1;
});
