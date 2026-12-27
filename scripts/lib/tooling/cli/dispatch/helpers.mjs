// scripts/lib/tooling/cli/dispatch/helpers.mjs — 分发器辅助函数
// 从 dispatch.mjs 拆分出：printHelp、applyResultExitCode、runDesktopApp

import { getCodemapHelpText, getCommandHelpText, getInternalHelpText, getMemoHelpText, getRootHelpText } from '../help/help.mjs';
import { runNativeMemoHelp } from './memory.mjs';

/** 帮助输出也走统一分发器，保证新增 interception 子命令后 CLI 和文档入口一致 */
async function printHelp(parsed, { rootDir, stdout = process.stdout, stderr = process.stderr } = {}) {
  if (!parsed || parsed.command === 'root') {
    stdout.write(getRootHelpText());
    return;
  }

  if (parsed.command === 'internal') {
    stdout.write(getInternalHelpText(parsed.options.target, parsed.options.action));
    return;
  }

  if (parsed.command === 'codemap') {
    stdout.write(getCodemapHelpText());
    return;
  }

  if (parsed.command === 'standards') {
    const { standardsHelp } = await import('../../../../../rex-harness/src/index.mjs');
    stdout.write(standardsHelp() + n);
    return;
  }

  if (parsed.command === 'memo') {
    if (await runNativeMemoHelp(parsed.options?.argv, { rootDir, stdout, stderr })) {
      return;
    }
    stdout.write(getMemoHelpText(parsed.options.argv));
    return;
  }

  stdout.write(getCommandHelpText(parsed.command));
}

/** 子命令返回 exitCode 时在这里统一映射到进程退出码，避免每个模块直接改 process */
export function applyResultExitCode(result) {
  if (typeof result?.exitCode === 'number') {
    process.exitCode = result.exitCode;
  }
}

/** TUI 是交互入口；非 TTY 下直接降级为 help，避免自动化环境挂起 */
/** GUI is the only interactive surface. aios tui remains a compatibility alias. */
async function runDesktopApp({ rootDir, projectRoot, stderr = process.stderr }) {
  stderr.write('[info] aios tui is retired; opening the AIOS GUI instead.\n');
  process.env.AIOS_ROOT_DIR = rootDir;
  process.env.AIOS_PROJECT_ROOT = projectRoot;
  const { runApp } = await import('../../../../aios-app.mjs');
  const app = await runApp({ rootDir });
  process.exitCode = app?.exitCode ?? 0;
}

export { printHelp, runDesktopApp };
