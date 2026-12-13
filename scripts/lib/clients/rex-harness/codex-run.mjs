import { detectWorkspaceRoot } from '../../memory/contextdb/shell-bridge/context/workspace.mjs';
import { codexArguments, codexExecRequest } from './codex-args.mjs';
export { codexExecRoot } from './codex-args.mjs';
import fs from 'node:fs';
import { createHash } from 'node:crypto';
import path from 'node:path';
import { hasMarker } from '../../environment/aios-init/agent-config.mjs';
import { observeDelivery } from '../../../../rex-harness/src/index.mjs';

// 托管进程再次启动 Codex 时跳过 AIOS 自己的同名入口，保留用户其他 PATH 项。
export function codexRuntimeEnv(env = process.env) {
  const next = { ...env };
  delete next.AIOS_CODEX_EXAMPLES_FILE;
  for (const key of Object.keys(next).filter(name => name.toLowerCase() === 'path')) {
    next[key] = next[key].split(path.delimiter).filter(dir => {
      if (!dir) return true;
      if (env.AIOS_NATIVE_SHIM_DIR && path.resolve(dir) === path.resolve(env.AIOS_NATIVE_SHIM_DIR)) return false;
      if (path.basename(path.dirname(dir)) !== '.aios' || path.basename(dir) !== 'bin') return true;
      const file = path.join(dir, process.platform === 'win32' ? 'codex.cmd' : 'codex');
      try { return !fs.readFileSync(file, 'utf8').includes('contextdb-shell-bridge.mjs'); }
      catch { return true; }
    }).join(path.delimiter);
  }
  return next;
}

export function codexProjectRoot(cwd) {
  // 仅在最近的仓库边界生效，嵌套独立项目不继承外层的授权。
  const root = fs.existsSync(path.join(cwd, '.git')) ? cwd : detectWorkspaceRoot(cwd);
  return fs.existsSync(path.join(root, '.git')) && hasMarker(root, 'AGENTS.md') ? fs.realpathSync.native(root) : null;
}

// 只有 AIOS Git 根才跟踪普通 Codex 开发。Provider 子阶段的证据由原 Command 摄取。
export function beginCodexDelivery(cwd = process.cwd(), args = [], request = codexExecRequest(args)) {
  const root = codexProjectRoot(cwd);
  if (!root) return null;
  let observer;
  const file = process.env.AIOS_CODEX_EXAMPLES_FILE;
  try {
    // 入口只读宿主在启动前提供的数据，按原始请求摘要隔离不同工作项。
    let examples;
    if (file !== undefined) {
      const stat = path.isAbsolute(file) && fs.lstatSync(file);
      if (!stat || !stat.isFile() || stat.size > 1024 * 1024 || !request?.trim()) throw new Error('Invalid example source');
      const data = JSON.parse(fs.readFileSync(file, 'utf8'));
      if (!data.examples || data.requestDigest !== createHash('sha256').update(request.trim()).digest('hex')) {
        throw new Error('Invalid example binding');
      }
      examples = data.examples;
    }
    observer = observeDelivery(root, request, { examples });
  } catch {
    if (file !== undefined) return { blocked: true, reason: 'Cannot freeze independent examples for this delivery.' };
    return { blocked: true, reason: 'Git baseline unavailable. Check repository ownership, access and conflicts with aios doctor --client codex.' };
  }
  const { runId } = observer;
  const config = ['-c', 'mcp_servers.aios-workflow.env.AIOS_CODEX_DELIVERY_RUN="' + runId + '"'];
  function finish(exitCode) {
    if (exitCode !== 0) return { status: 'failed', exitCode };
    try {
      return { ...observer.verify(), exitCode: 0 };
    } catch {
      return { status: 'blocked', exitCode: 1, reason: 'Missing or invalid Rex acceptance for current Git edits. Check aios-workflow and tool approval with aios doctor --client codex.' };
    }
  }
  const warning = codexArguments(args).values['approve-for-me'] === true ? '' :
    'Non-interactive tool approval is not confirmed. Ensure your Codex approval policy permits aios_delivery.';
  return { runId, config, warning, finish, close: observer.close };
}

export function reportDelivery(guard, code, io = console) {
  if (!guard) return { exitCode: code };
  const outcome = guard.blocked ? { status: 'blocked', exitCode: 1, reason: guard.reason } : guard.finish(code);
  try { guard.close?.(); } catch { io.error?.('[aios] Could not remove the transient delivery baseline.'); }
  if (outcome.status === 'completed') io.error?.('[aios] Rex delivery completed ' + outcome.workflowId + ' ' + outcome.inputRef);
  if (outcome.reason) io.error?.('[aios] delivery blocked: ' + outcome.reason);
  return outcome;
}
