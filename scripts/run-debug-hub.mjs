#!/usr/bin/env node
import { spawn } from 'node:child_process';
import { dirname, resolve } from 'node:path';
import { fileURLToPath } from 'node:url';
import { homedir } from 'node:os';
import { resolveNativeRuntime } from './lib/foundation/platform/native-runtime.mjs';
const root = resolve(dirname(fileURLToPath(import.meta.url)), '..');
const binary = resolveNativeRuntime(root, { service: 'debug-hub', command: 'debug-hub' });
if (!binary) { console.error('Native Debug runtime unavailable; build or update the native runtime.'); process.exitCode = 1; }
else {
  const invocationCwd = process.cwd();
  process.chdir(homedir());
  const child = spawn(binary, ['debug-hub', ...process.argv.slice(2)], { cwd: invocationCwd, stdio: 'inherit', windowsHide: true });
  if (process.platform !== 'win32') {
    process.once('SIGINT', () => child.kill('SIGINT'));
    process.once('SIGTERM', () => child.kill('SIGTERM'));
  }
  child.once('error', error => { console.error(error.message); process.exitCode = 1; });
  child.once('exit', (code, signal) => { if (signal) process.kill(process.pid, signal); else process.exitCode = code ?? 1; });
}
