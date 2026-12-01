/* 中文注释：MCP proxy 配置构建只关心“如何包一层代理”，不读取能力矩阵。 */
import path from 'node:path';
import { resolveNativeRuntime } from '../../../../platform/native-runtime.mjs';

/* 中文注释：检测 server block 是否已经指向 AIOS proxy，供迁移和 doctor 共用。 */
export function isAiosMcpProxyEntry(entry, rootDir = '') {
  if (!entry || typeof entry !== 'object') return false;
  const args = Array.isArray(entry.args) ? entry.args.map(String) : [];
  const joined = args.join('\n');
  if (joined.includes('aios-mcp-proxy.mjs')) return true;
  const command = String(entry.command || '');
  const name = command.replaceAll('\\', '/').split('/').at(-1).toLowerCase();
  if ((name === 'aios-native' || name === 'aios-native.exe') && args[0] === 'proxy') return true;
  return command.includes('aios-mcp-proxy.mjs') || (rootDir && joined.includes(path.join(rootDir, 'scripts', 'aios-mcp-proxy.mjs')));
}

/* 中文注释：把原 upstream 包一层 stdio proxy；alias 不变，客户端无感接入 interception 数据面。 */
export function buildAiosMcpProxyServer({ rootDir, upstream, host = 'generic-mcp', workspaceRoot = rootDir, startupTimeoutSec } = {}) {
  if (!rootDir) throw new Error('rootDir is required for AIOS MCP proxy config');
  if (!upstream || typeof upstream !== 'object') throw new Error('upstream MCP server entry is required');
  const upstreamCommand = String(upstream.command || '').trim();
  if (!upstreamCommand) throw new Error('upstream MCP server command is required');
  const upstreamArgs = Array.isArray(upstream.args) ? upstream.args.map(String) : [];
  const upstreamEnv = upstream && typeof upstream.env === 'object' && !Array.isArray(upstream.env) ? upstream.env : {};
  const native = resolveNativeRuntime(rootDir, { service: 'proxy' });

  const server = {
    type: 'stdio',
    command: native || process.execPath,
    args: [
      native ? 'proxy' : path.join(rootDir, 'scripts', 'aios-mcp-proxy.mjs'),
      '--workspace',
      workspaceRoot || rootDir,
      '--host',
      host,
      '--',
      upstreamCommand,
      ...upstreamArgs,
    ],
    env: {
      ...upstreamEnv,
      AIOS_INTERCEPTION_METRICS: '1',
      AIOS_MCP_PROXY: '1',
      AIOS_MCP_UPSTREAM_HOST: host,
    },
  };
  if (Number.isFinite(Number(startupTimeoutSec)) && Number(startupTimeoutSec) > 0) {
    server.startupTimeoutSec = Number(startupTimeoutSec);
  }
  return server;
}

/* 中文注释：aios-shell 仍走 interception proxy（输出压缩/观测在代理层做）。
   卡死问题由 stdio-proxy 的并发主循环 + cancelled 通知转发修复，而不是去掉代理。 */
export function buildAiosShellMcpServer({ rootDir, workspaceRoot = rootDir } = {}) {
  if (!rootDir) throw new Error('rootDir is required for AIOS shell MCP server config');
  const native = resolveNativeRuntime(rootDir);
  return buildAiosMcpProxyServer({
    rootDir,
    workspaceRoot,
    host: 'aios-shell',
    startupTimeoutSec: 30,
    upstream: {
      type: 'stdio',
      command: native || process.execPath,
      args: native ? ['shell'] : [path.join(rootDir, 'scripts', 'shell-mcp-server.mjs')],
    },
  });
}

export function unwrapAiosMcpProxyEntry(entry) {
  if (!entry || typeof entry !== 'object' || !Array.isArray(entry.args)) return null;
  const args = entry.args.map(String);
  const sep = args.indexOf('--');
  if (sep < 0 || sep === args.length - 1) return null;
  return {
    type: 'stdio',
    command: args[sep + 1],
    args: args.slice(sep + 2),
    env: entry.env && typeof entry.env === 'object' ? { ...entry.env } : {},
  };
}
