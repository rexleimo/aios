#!/usr/bin/env node
import { spawn } from 'node:child_process';
import { existsSync } from 'node:fs';
import { homedir } from 'node:os';
import { dirname, isAbsolute, join, resolve } from 'node:path';
import { fileURLToPath, pathToFileURL } from 'node:url';
import { startServer } from './server.js';

const USAGE = `Usage: debug-hub [options]

Start the debug-hub HTTP API, Web UI, and stdio MCP server.

Options:
  --port <port>       HTTP API/Web UI port (default: 39200)
  --data-dir <path>   Data storage directory (default: ~/.debug-hub)
  -h, --help          Show this help message
`;

function normalizeArgs(argv: string[], invocationCwd: string): { args: string[]; help: boolean; port: number; dataDir: string } {
  const defaultDataDir = join(homedir(), '.debug-hub');
  let help = false;
  let port = 39200;
  let dataDir = defaultDataDir;
  let hasDataDir = false;
  const forwarded: string[] = [];

  for (let i = 0; i < argv.length; i++) {
    const arg = argv[i];
    if (arg === '--help' || arg === '-h') {
      help = true;
      forwarded.push(arg);
      continue;
    }
    if (arg === '--port' && i + 1 < argv.length) {
      port = Number(argv[i + 1]);
      forwarded.push(arg, argv[++i]);
      continue;
    }
    if (arg.startsWith('--port=')) {
      port = Number(arg.slice('--port='.length));
      forwarded.push(arg);
      continue;
    }
    if (arg === '--data-dir' && i + 1 < argv.length) {
      const raw = argv[++i];
      dataDir = isAbsolute(raw) ? raw : resolve(invocationCwd, raw);
      hasDataDir = true;
      forwarded.push('--data-dir', dataDir);
      continue;
    }
    if (arg.startsWith('--data-dir=')) {
      const raw = arg.slice('--data-dir='.length);
      dataDir = isAbsolute(raw) ? raw : resolve(invocationCwd, raw);
      hasDataDir = true;
      forwarded.push(`--data-dir=${dataDir}`);
      continue;
    }
    forwarded.push(arg);
  }
  if (!help && !hasDataDir) {
    forwarded.push('--data-dir', dataDir);
  }
  return { args: forwarded, help, port, dataDir };
}

async function resolveNativeLauncher(): Promise<{ binary: string; safeCwd: string } | null> {
  const repoRoot = resolve(dirname(fileURLToPath(import.meta.url)), '..', '..', '..');
  const resolverPath = join(repoRoot, 'scripts', 'lib', 'foundation', 'platform', 'native-runtime.mjs');
  if (!existsSync(resolverPath)) return null;

  try {
    const { resolveNativeRuntime } = await import(pathToFileURL(resolverPath).href);
    const binary = resolveNativeRuntime(repoRoot, { service: 'debug-hub', command: 'debug-hub' });
    if (!binary) return null;

    let safeCwd = homedir();
    const rootHelperPath = join(repoRoot, 'scripts', 'lib', 'foundation', 'platform', 'aios-runtime-root.mjs');
    if (existsSync(rootHelperPath)) {
      const { resolveCwdOutsideRootDir } = await import(pathToFileURL(rootHelperPath).href);
      safeCwd = resolveCwdOutsideRootDir({ cwd: process.cwd(), rootDir: repoRoot }).cwd;
    }
    return { binary, safeCwd };
  } catch {
    return null;
  }
}

async function main(): Promise<void> {
  const invocationCwd = process.cwd();
  const parsed = normalizeArgs(process.argv.slice(2), invocationCwd);

  const native = await resolveNativeLauncher();
  if (native) {
    process.chdir(native.safeCwd);
    const child = spawn(native.binary, ['debug-hub', ...parsed.args], {
      cwd: native.safeCwd,
      stdio: 'inherit',
      windowsHide: true,
    });
    const forward = (signal: NodeJS.Signals) => {
      if (!child.killed) child.kill(signal);
    };
    process.once('SIGINT', () => forward('SIGINT'));
    process.once('SIGTERM', () => forward('SIGTERM'));
    child.once('error', (error) => {
      console.error(error.message);
      process.exitCode = 1;
    });
    child.once('exit', (code, signal) => {
      if (signal) process.kill(process.pid, signal);
      else process.exitCode = code ?? 1;
    });
    return;
  }

  if (parsed.help) {
    process.stdout.write(USAGE);
    return;
  }
  const { http, mcp } = await startServer({ port: parsed.port, dataDir: parsed.dataDir });
  const shutdown = async () => {
    await mcp.close();
    await http.close();
    process.exit(0);
  };
  process.once('SIGINT', () => void shutdown());
  process.once('SIGTERM', () => void shutdown());
}

void main().catch((error) => {
  console.error(error instanceof Error ? error.message : String(error));
  process.exitCode = 1;
});
