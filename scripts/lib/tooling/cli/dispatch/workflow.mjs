import path from 'node:path';
import { fileURLToPath } from 'node:url';
import { spawnSync } from 'node:child_process';
import { readFileSync } from 'node:fs';
import { resolveContextDbRuntime, resolveNativeRuntime } from '../../../foundation/platform/native-runtime.mjs';
import { resolveStableAiosRoot } from '../../../foundation/platform/aios-runtime-root.mjs';

function moduleRoot() {
  return path.resolve(path.dirname(fileURLToPath(import.meta.url)), '../../../../..');
}

function resolveInstallation(rootDir = '') {
  const environmentRoots = ['AIOS_ROOT_DIR', 'AIOS_ROOT', 'ROOTPATH', 'AIOS_INSTALL_DIR']
    .map((key) => process.env[key])
    .filter(Boolean);
  const candidates = [rootDir, ...environmentRoots, moduleRoot()];
  const envRoot = resolveStableAiosRoot({ rootDir: '' }).root;
  if (envRoot) candidates.push(envRoot);
  for (const candidate of candidates) {
    if (!candidate) continue;
    const resolved = path.resolve(candidate);
    if (resolveNativeRuntime(resolved, { service: 'shell', command: 'cli' })) return resolved;
  }
  const fallback = moduleRoot();
  return resolveStableAiosRoot({ rootDir: fallback }).root || fallback;
}

export function callNativeWorkflow(operation, input = {}, { rootDir = process.cwd() } = {}) {
  const installation = resolveInstallation(rootDir);
  const binary = resolveNativeRuntime(installation, { service: 'shell', command: 'cli' });
  if (!binary) throw new Error('Native planning runtime unavailable; build or update the native runtime.');
  const child = spawnSync(binary, ['cli', 'workflow-sdk'], {
    cwd: process.cwd(), input: JSON.stringify({ operation, input }), encoding: 'utf8', windowsHide: true,
    maxBuffer: 16 * 1024 * 1024, env: { ...process.env, AIOS_PROJECT_ROOT: path.resolve(rootDir), AIOS_ROOT_DIR: installation },
  });
  if (child.error) throw child.error;
  if (child.status !== 0) throw new Error('Native Workflow SDK transport failed.');
  const response = JSON.parse(child.stdout);
  if (!response.ok) {
    const constructors = { TypeError, RangeError, SyntaxError, Error };
    const Constructor = Object.hasOwn(constructors, response.error.name) ? constructors[response.error.name] : Error;
    const error = new Constructor(response.error.message);
    if (typeof response.error.name === 'string') error.name = response.error.name;
    if (Object.hasOwn(response.error, 'code')) error.code = response.error.code;
    if (response.error.transactionId) error.transactionId = response.error.transactionId;
    throw error;
  }
  return response.result;
}

// Transport only: all planning aliases, policy and state belong to the Go host.
export function callNativePlanningTool(name, args) {
  const root = resolveInstallation();
  const binary = resolveNativeRuntime(root, { service: 'shell', command: 'cli' });
  if (!binary) throw new Error('Native planning runtime unavailable; build or update the native runtime.');
  const child = spawnSync(binary, ['cli', 'workflow-mcp'], {
    cwd: args.workspace || process.cwd(), input: JSON.stringify({ name, arguments: args }),
    encoding: 'utf8', windowsHide: true, maxBuffer: 16 * 1024 * 1024,
    env: { ...process.env, AIOS_ROOT_DIR: root },
  });
  if (child.error) throw child.error;
  if (child.status !== 0) throw new Error('Native planning transport failed.');
  return JSON.parse(child.stdout);
}

export function runNativePlanCommand(options, { rootDir, stdout, stderr, stdinText }) {
  const installation = resolveInstallation(rootDir);
  const binary = resolveNativeRuntime(installation, { service: 'shell', command: 'cli' });
  if (!binary) throw new Error('Native planning runtime unavailable; build or update the native runtime.');
  const hookStdin = options.subcommand === 'hook-user-prompt'
    ? (stdinText ?? readFileSync(0, 'utf8'))
    : '';
  const child = spawnSync(binary, ['cli', 'workflow-plan'], {
    cwd: rootDir, input: JSON.stringify({ options, stdinText: hookStdin }), encoding: 'utf8', windowsHide: true,
    maxBuffer: 16 * 1024 * 1024, env: { ...process.env, AIOS_PROJECT_ROOT: rootDir, AIOS_ROOT_DIR: installation },
  });
  if (child.error) throw child.error;
  stdout.write(child.stdout); stderr.write(child.stderr);
  return { exitCode: child.status ?? 1 };
}

export function runNativeContextDbCommand(args = [], { rootDir, projectRoot, stdout = process.stdout, stderr = process.stderr } = {}) {
  const installation = resolveInstallation(rootDir);
  let runtime;
  try {
    runtime = resolveContextDbRuntime(installation);
  } catch (error) {
    const message = error instanceof Error ? error.message : String(error);
    stderr.write(`[aios-contextdb] ${message}\n`);
    return { exitCode: 1 };
  }
  const child = spawnSync(runtime.command, [...runtime.args, ...args], {
    cwd: projectRoot || process.cwd(),
    encoding: 'utf8',
    windowsHide: true,
    maxBuffer: 16 * 1024 * 1024,
    env: { ...process.env, AIOS_ROOT_DIR: installation },
  });
  if (child.error) throw child.error;
  if (child.stdout) stdout.write(child.stdout);
  if (child.stderr) stderr.write(child.stderr);
  return { exitCode: child.status ?? 1 };
}
