#!/usr/bin/env node
// Start the AIOS Desktop Console through its existing local web runtime.
import { spawn } from 'node:child_process';
import fs from 'node:fs';
import path from 'node:path';
import { fileURLToPath } from 'node:url';

import {
  UI_BIND_HOST,
  bootstrapUiUrl,
  resolveUiPort,
  tokenPath,
} from './aios-ui.mjs';
import { isDirectModuleInvocation } from './lib/foundation/platform/module-entry.mjs';

const ROOT = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '..');

function parseRoot(argv) {
  const index = argv.indexOf('--root');
  return index >= 0 && argv[index + 1] ? path.resolve(argv[index + 1]) : ROOT;
}

function openBrowser(url) {
  const webviewBin = process.env.AIOS_CONSOLE_WEBVIEW_BIN;
  if (webviewBin) {
    const child = spawn(webviewBin, [url], { stdio: 'inherit' });
    child.once('exit', () => process.kill(process.pid, 'SIGTERM'));
    return;
  }
  if (process.platform === 'win32') {
    const child = spawn('cmd.exe', ['/c', 'start', '', url], {
      detached: true,
      stdio: 'ignore',
      windowsHide: true,
    });
    child.unref();
    return;
  }
  const command = process.platform === 'darwin' ? 'open' : 'xdg-open';
  const child = spawn(command, [url], { detached: true, stdio: 'ignore' });
  child.unref();
}

async function waitForConsole({ port, tokenFile, timeoutMs = 180_000 }) {
  const deadline = Date.now() + timeoutMs;
  const url = 'http://' + UI_BIND_HOST + ':' + port + '/';
  while (Date.now() < deadline) {
    if (fs.existsSync(tokenFile)) {
      try {
        const response = await fetch(url, { redirect: 'manual' });
        if (response.status >= 200 && response.status < 500) return true;
      } catch {
        // The service is still starting.
      }
    }
    await new Promise((resolve) => setTimeout(resolve, 250));
  }
  return false;
}

async function main(argv = process.argv.slice(2)) {
  const rootDir = parseRoot(argv);
  const port = resolveUiPort(process.env.AIOS_UI_PORT);
  const tokenFile = tokenPath(port);
  const server = spawn(
    process.execPath,
    [path.join(rootDir, 'scripts', 'aios-ui.mjs'), 'auto', '--root', rootDir, '--port', String(port)],
    {
      cwd: rootDir,
      env: {
        ...process.env,
        AIOS_ROOT_DIR: rootDir,
        AIOS_PROJECT_ROOT: process.env.AIOS_PROJECT_ROOT || process.cwd(),
        AIOS_UI_PORT: String(port),
      },
      stdio: 'inherit',
      windowsHide: true,
    },
  );

  const stop = () => {
    if (!server.killed) server.kill(process.platform === 'win32' ? undefined : 'SIGTERM');
  };
  process.once('SIGINT', stop);
  process.once('SIGTERM', stop);
  server.once('exit', (code, signal) => {
    if (signal || code !== 0) process.exitCode = code || 1;
  });

  const ready = await waitForConsole({ port, tokenFile });
  if (!ready) {
    stop();
    throw new Error('AIOS Console did not become ready on ' + UI_BIND_HOST + ':' + port);
  }

  const url = bootstrapUiUrl(port, fs.readFileSync(tokenFile, 'utf8').trim());
  process.stdout.write('AIOS Desktop Console: ' + url + '\n');
  openBrowser(url);
  await new Promise((resolve) => server.once('exit', resolve));
}

if (isDirectModuleInvocation(import.meta.url)) {
  main().catch((error) => {
    process.stderr.write((error instanceof Error ? error.message : String(error)) + '\n');
    process.exitCode = 1;
  });
}

export { main };
