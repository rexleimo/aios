/* 中文注释：MCP server block 构建只负责生成配置对象，不读写磁盘。 */
import { buildAiosShellMcpServer } from '../../../../foundation/interception/transport/mcp/proxy/proxy-config.mjs';
import { resolveAuthRuntime, resolveBrowserRuntime } from '../../../../foundation/platform/native-runtime.mjs';
import { AUTH_TOOLS_ALIAS, PRIMARY_BROWSER_ALIAS, SHELL_ALIAS } from '../constants.mjs';
import {
  resolveDefaultCdpUrl,
  resolveLocalBrowserMcpScript,
} from '../runtime/runtime-paths.mjs';
import { PROFILE_ROOT_ENV, resolveProfileRoot } from '../profile-root.mjs';

/* 中文注释：原生 aios-native browser 可用时直连 Go 服务；未构建二进制的旧安装回退到仓库内 Node 启动器。 */
export function buildLocalBrowserMcpServer(rootDir, existingAlias = {}, runtime = {}) {
  const existingEnv = existingAlias && typeof existingAlias.env === 'object' ? existingAlias.env : {};
  const nextEnv = { ...existingEnv };
  delete nextEnv.AIOS_BROWSER_USE_REPO;
  delete nextEnv.AIOS_INTERCEPTION_METRICS;
  delete nextEnv.AIOS_MCP_PROXY;
  delete nextEnv.AIOS_MCP_UPSTREAM_HOST;
  /* 中文注释：把 profile 根当绝对路径交给子进程——这是两侧（AIOS .mjs / Go browser & mcp-server .ts）
   * 唯一的契约变量。不递这个值的话，子进程只能自己探安装布局，两边很容易漂到不同目录，
   * 结果是登录态写进一个谁都不看的角落。已有值（用户自己设的）不覆盖：传 nextEnv 进解析。
   */
  nextEnv[PROFILE_ROOT_ENV] = resolveProfileRoot({ env: { ...process.env, ...nextEnv } });
  const resolved = resolveBrowserRuntime(rootDir, { nodeCommand: runtime.nodeCommand || 'node' });
  const args = resolved.args.length ? resolved.args : [resolveLocalBrowserMcpScript(rootDir)];
  // 中文注释：不钉 `cwd`。旧写法 `cwd: rootDir` 会把这个长期运行的 MCP 服务器的 CWD 钉到安装树里，
  // 而 Windows 上目录改名只被“某进程 CWD 在该子树内”拦住——等于每次注册都在给自己下一次
  // `aios update` 上锁（实测 EPERM/EBUSY）。不写这个键就是让客户端用自己的工作目录起服务，
  // 子进程再靠 scripts/run-local-browser-mcp.mjs 和 Go browser 的树外选路兜底。
  return {
    type: 'stdio',
    command: resolved.command,
    args,
    startupTimeoutSec: 60,
    env: nextEnv,
  };
}

/* 中文注释：优先原生 Go `aios-native browser`，未构建时回退到仓库内 Node/Playwright 启动器。 */
export function buildPreferredMcpServer(rootDir, existingAlias = {}, runtime = {}) {
  const cdpUrl = resolveDefaultCdpUrl(rootDir);
  const existingEnv = existingAlias && typeof existingAlias.env === 'object' ? existingAlias.env : {};
  const nextEnv = {
    ...existingEnv,
    BROWSER_USE_CDP_URL: existingEnv.BROWSER_USE_CDP_URL || cdpUrl,
  };
  delete nextEnv.AIOS_BROWSER_USE_REPO;
  delete nextEnv.AIOS_INTERCEPTION_METRICS;
  delete nextEnv.AIOS_MCP_PROXY;
  delete nextEnv.AIOS_MCP_UPSTREAM_HOST;
  return buildLocalBrowserMcpServer(rootDir, { ...existingAlias, env: nextEnv }, runtime);
}

export function buildBrowserMcpServer(rootDir, existingAlias = {}, runtime = {}) {
  return buildPreferredMcpServer(rootDir, existingAlias, runtime);
}

/* 中文注释：auth-tools 仍保持直连，因为它是小型辅助服务，不承载大页面输出。 */
export function buildAuthToolsMcpServer(rootDir, existingEntry = {}) {
  const runtime = resolveAuthRuntime(rootDir);
  const cdpUrl = resolveDefaultCdpUrl(rootDir);
  const existingEnv = existingEntry && typeof existingEntry.env === 'object' ? existingEntry.env : {};
  const nextEnv = {
    ...existingEnv,
    BROWSER_USE_CDP_URL: existingEnv.BROWSER_USE_CDP_URL || cdpUrl,
  };

  return {
    type: 'stdio',
    ...runtime,
    startupTimeoutSec: 30,
    env: nextEnv,
  };
}

export { AUTH_TOOLS_ALIAS, PRIMARY_BROWSER_ALIAS, SHELL_ALIAS };

export function buildShellMcpServer(rootDir) {
  return buildAiosShellMcpServer({ rootDir });
}
