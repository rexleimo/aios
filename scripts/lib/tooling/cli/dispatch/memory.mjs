// scripts/lib/tooling/cli/dispatch/memory.mjs — 记忆与留痕族命令的路由（memo / memory / tokens / import）。
//
// 从 `dispatch/dispatch.mjs` 原样搬出，行为一字未改：那 507 行早已超过它自己的 shrink-only
// 基线 506（`config/standards.json:462`），而 `aios mcp` 必须再往里加一条分支。加线前先按
// 基线要求减线，是这条门唯一的正向走法——把违规定格扩大、或反过来把基线调高，都不算修。
//
// 这族命令的共同点是真的：它们都只读/写 AIOS 自己的记忆与观测状态，且都不需要 projectRoot。
import { spawn } from 'node:child_process';
import path from 'node:path';
import { fileURLToPath } from 'node:url';

import { resolveMemoCliRuntime } from '../../../foundation/platform/native-runtime.mjs';

const DEFAULT_AIOS_ROOT_DIR = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '../../../../..');
export const DEPRECATED_MEMO_NODE_FALLBACK_WARNING = '[aios][deprecated] Native memo binary unavailable; falling back to deprecated Node memo CLI (build with: node packages/aios-native/build.mjs)\n';

function spawnNativeMemo(runtime, args, { installation, workspaceRoot, stdout, stderr, env }) {
  return new Promise((resolve, reject) => {
    const childEnv = { ...env, AIOS_ROOT_DIR: installation };
    if (workspaceRoot) childEnv.AIOS_PROJECT_ROOT = workspaceRoot;
    const child = spawn(runtime.command, [...runtime.args, ...args], {
      cwd: workspaceRoot || process.cwd(),
      env: childEnv,
      stdio: ['ignore', 'pipe', 'pipe'],
      windowsHide: true,
    });
    const forwardSigint = () => { if (!child.killed) child.kill('SIGINT'); };
    const forwardSigterm = () => { if (!child.killed) child.kill('SIGTERM'); };
    process.once('SIGINT', forwardSigint);
    process.once('SIGTERM', forwardSigterm);
    const cleanup = () => {
      process.off('SIGINT', forwardSigint);
      process.off('SIGTERM', forwardSigterm);
    };
    child.stdout.on('data', (chunk) => { stdout.write(chunk); });
    child.stderr.on('data', (chunk) => { stderr.write(chunk); });
    child.once('error', (error) => {
      cleanup();
      reject(error);
    });
    child.once('close', (code, signal) => {
      cleanup();
      resolve({ exitCode: typeof code === 'number' ? code : (signal ? 1 : 0) });
    });
  });
}

/** 将 `aios memo --help` 优先路由到原生 Go 运行时；二进制缺失时返回 false 交由静态帮助兜底。 */
export async function runNativeMemoHelp(argv = [], {
  rootDir = DEFAULT_AIOS_ROOT_DIR,
  stdout = process.stdout,
  stderr = process.stderr,
  env = process.env,
} = {}) {
  const installation = rootDir || DEFAULT_AIOS_ROOT_DIR;
  const runtime = resolveMemoCliRuntime(installation);
  if (!runtime) return false;
  const helpArgs = [...(Array.isArray(argv) ? argv : []), '--help'];
  const { exitCode } = await spawnNativeMemo(runtime, helpArgs, {
    installation,
    workspaceRoot: '',
    stdout,
    stderr,
    env,
  });
  if (exitCode !== 0) process.exitCode = exitCode;
  return true;
}

/** 执行 `aios memo` 命令：默认走原生 Go 二进制，仅在二进制真实缺失时告警并回退到已弃用 Node 实现。 */
export async function runMemoCli(options = {}, {
  rootDir = DEFAULT_AIOS_ROOT_DIR,
  workspaceRoot = '',
  stdout = process.stdout,
  stderr = process.stderr,
  env = process.env,
  io = null,
} = {}) {
  const installation = rootDir || DEFAULT_AIOS_ROOT_DIR;
  const argv = Array.isArray(options?.argv) ? options.argv : [];
  const resolvedWorkspace = workspaceRoot || (options?.workspaceRoot ? path.resolve(options.workspaceRoot) : '');
  const runtime = resolveMemoCliRuntime(installation);
  if (runtime) {
    const args = resolvedWorkspace ? ['--workspace', resolvedWorkspace, ...argv] : argv;
    const { exitCode } = await spawnNativeMemo(runtime, args, {
      installation,
      workspaceRoot: resolvedWorkspace,
      stdout,
      stderr,
      env,
    });
    return { exitCode, runtime: 'native' };
  }

  stderr.write(DEPRECATED_MEMO_NODE_FALLBACK_WARNING);
  const { runMemo } = await import('../../../memory/memo/cli/core/run.mjs');
  const fallbackIo = io || (stdout === process.stdout ? undefined : {
    log(text) {
      stdout.write(`${String(text)}\n`);
    },
  });
  await runMemo(options, {
    rootDir: resolvedWorkspace,
    ...(fallbackIo ? { io: fallbackIo } : {}),
  });
  return { exitCode: 0, runtime: 'node-fallback' };
}

/** 命中即返回 true；未命中返回 false，由调用方继续走它自己的路由链。 */
export async function runMemoryFamilyCommand(parsed, {
  rootDir = DEFAULT_AIOS_ROOT_DIR,
  workspaceRoot,
  stdout = process.stdout,
  stderr = process.stderr,
} = {}) {
  if (parsed.command === 'memo') {
    const result = await runMemoCli(parsed.options, {
      rootDir,
      workspaceRoot,
      stdout,
      stderr,
    });
    if (result.exitCode !== 0) {
      process.exitCode = result.exitCode;
    }
    return true;
  }

  // 本机工作区清单：它和 memo/memory 同族是因为它只读 AIOS 自己的观测状态（注册表 + 记忆仓存在性），
  // 不碰工程配置、也不需要 projectRoot。Console 的项目切换拿的就是这个单一所有者。
  if (parsed.command === 'workspaces') {
    const { runWorkspacesCommand } = await import('../../../foundation/workspaces/cli.mjs');
    await runWorkspacesCommand(parsed, { rootDir: workspaceRoot, stdout });
    return true;
  }

  if (parsed.command === 'memory') {
    const [sub, ...flags] = parsed.options.args || [];
    if (sub !== 'report') {
      throw new Error('Usage: aios memory report [--json]');
    }
    const { buildMemoryReport, renderMemoryReport } = await import('../../../memory/memo/care/report.mjs');
    const report = await buildMemoryReport(workspaceRoot, { env: process.env });
    const json = flags.includes('--json');
    stdout.write(json ? `${JSON.stringify(report, null, 2)}\n` : `${renderMemoryReport(report)}\n`);
    return true;
  }

  if (parsed.command === 'tokens') {
    const [sub, ...flags] = parsed.options.args || [];
    if (sub !== 'report') {
      throw new Error('Usage: aios tokens report [--session <id>] [--json]');
    }
    const { buildTokensReport, renderTokensReport } = await import('../../../foundation/interception/observability/metrics/report.mjs');
    const json = flags.includes('--json');
    const sessionFlag = flags.indexOf('--session');
    const sessionId = sessionFlag >= 0 ? String(flags[sessionFlag + 1] || 'default') : 'default';
    const report = await buildTokensReport({ workspaceRoot, sessionId });
    stdout.write(json ? `${JSON.stringify(report, null, 2)}\n` : `${renderTokensReport(report)}\n`);
    return true;
  }

  if (parsed.command === 'import') {
    const { runImportCommand } = await import('../../../memory/memo/flow/import-cli.mjs');
    await runImportCommand({ args: parsed.options.args || [], rootDir: workspaceRoot, stdout });
    return true;
  }

  return false;
}
