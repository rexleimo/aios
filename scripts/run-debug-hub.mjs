#!/usr/bin/env node
import { spawn } from 'node:child_process';
import { homedir } from 'node:os';
import { dirname, isAbsolute, join, resolve } from 'node:path';
import { fileURLToPath } from 'node:url';
import { resolveCwdOutsideRootDir } from './lib/foundation/platform/aios-runtime-root.mjs';
import { resolveNativeRuntime } from './lib/foundation/platform/native-runtime.mjs';

const root = resolve(dirname(fileURLToPath(import.meta.url)), '..');
const binary = resolveNativeRuntime(root, { service: 'debug-hub', command: 'debug-hub' });

if (!binary) {
  console.error('Native Debug runtime unavailable; build or update the native runtime.');
  process.exitCode = 1;
} else {
  const invocationCwd = process.cwd();
  const rawArgs = process.argv.slice(2);
  const forwarded = [];
  let hasDataDir = false;
  let isHelp = false;

  for (let i = 0; i < rawArgs.length; i++) {
    const arg = rawArgs[i];
    if (arg === '--help' || arg === '-h') {
      isHelp = true;
      forwarded.push(arg);
      continue;
    }
    if (arg === '--data-dir' && i + 1 < rawArgs.length) {
      const val = rawArgs[++i];
      hasDataDir = true;
      forwarded.push('--data-dir', isAbsolute(val) ? val : resolve(invocationCwd, val));
      continue;
    }
    if (arg.startsWith('--data-dir=')) {
      const val = arg.slice('--data-dir='.length);
      hasDataDir = true;
      forwarded.push(`--data-dir=${isAbsolute(val) ? val : resolve(invocationCwd, val)}`);
      continue;
    }
    forwarded.push(arg);
  }
  if (!isHelp && !hasDataDir) {
    forwarded.push('--data-dir', join(homedir(), '.debug-hub'));
  }

  const { cwd: safeCwd } = resolveCwdOutsideRootDir({ cwd: invocationCwd, rootDir: root });
  process.chdir(safeCwd);

  const child = spawn(binary, ['debug-hub', ...forwarded], {
    cwd: safeCwd,
    stdio: 'inherit',
    windowsHide: true,
  });
  const forwardSignal = (signal) => {
    if (!child.killed) child.kill(signal);
  };
  process.once('SIGINT', () => forwardSignal('SIGINT'));
  process.once('SIGTERM', () => forwardSignal('SIGTERM'));
  child.once('error', (error) => {
    console.error(error.message);
    process.exitCode = 1;
  });
  child.once('exit', (code, signal) => {
    if (signal) process.kill(process.pid, signal);
    else process.exitCode = code ?? 1;
  });
}
