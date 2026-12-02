#!/usr/bin/env node

import { spawn } from 'node:child_process';
import path from 'node:path';
import { fileURLToPath } from 'node:url';

import { resolveCwdOutsideRootDir } from './lib/foundation/platform/aios-runtime-root.mjs';
import { resolveNativeRuntime } from './lib/foundation/platform/native-runtime.mjs';

const scriptDir = path.dirname(fileURLToPath(import.meta.url));
const rootDir = path.resolve(scriptDir, '..');

function fail(message) {
  console.error(`[aios-browser] ${message}`);
  process.exit(1);
}

function runChild(command, args, { cwd, env }) {
  const child = spawn(command, args, {
    windowsHide: true,
    cwd,
    env,
    stdio: 'inherit',
  });
  const signals = process.platform === 'win32' ? ['SIGINT', 'SIGTERM'] : ['SIGINT', 'SIGTERM', 'SIGHUP'];
  const handlers = signals.map((signal) => {
    const handler = () => {
      if (!child.killed) {
        try { child.kill(signal); } catch {}
      }
    };
    process.on(signal, handler);
    return [signal, handler];
  });
  const cleanup = () => {
    for (const [signal, handler] of handlers) {
      process.off(signal, handler);
    }
  };
  child.on('error', (error) => {
    cleanup();
    fail(error?.message || String(error));
  });
  child.on('exit', (code, signal) => {
    cleanup();
    if (signal) {
      process.exitCode = 1;
      try { process.kill(process.pid, signal); } catch { process.exit(1); }
      return;
    }
    process.exit(code ?? 1);
  });
}

// 中文注释：子进程的 CWD 不能落在安装树里。Windows 上「目录改名」只被一种持有者拦住：
// 某个进程的 CWD 在该目录子树内（实测：Chrome 的 profile 句柄、SQLite 的文件句柄都不拦；
// 只有 CWD 拦）。判定收到 resolveCwdOutsideRootDir 一个 owner：继承调用方（客户端）的 CWD
// = 项目根，只有当它本就在安装树里才退回用户主目录。本进程自己也是长驻持有者，必须先把自己择出去。
const { cwd: safeCwd, relocated } = resolveCwdOutsideRootDir({ cwd: process.cwd(), rootDir });
if (relocated) {
  process.chdir(safeCwd);
}

const nativeBinary = resolveNativeRuntime(rootDir, { service: 'browser' });
if (!nativeBinary) {
  fail(
    'native browser MCP binary is unavailable (legacy TypeScript Playwright MCP has been removed). Build the native runtime first: node packages/aios-native/build.mjs',
  );
}

runChild(nativeBinary, ['browser'], {
  cwd: safeCwd,
  env: { ...process.env },
});
