import fs from 'node:fs';
import path from 'node:path';

export const DANGEROUS_WORKER_ARGS = [
  '--dangerously-skip-permissions',
  '--dangerously-bypass-approvals-and-sandbox',
  '--dangerously-bypass-permissions',
  '--dangerously-auto-approve',
  '--yolo',
];

const SAFE_ACTIONS = new Set(['write-file', 'read-file', 'run-command', 'delete-file', 'noop']);

function canonicalNearest(targetPath) {
  const parts = [];
  let cursor = path.resolve(targetPath);
  while (!fs.existsSync(cursor)) {
    const parent = path.dirname(cursor);
    if (parent === cursor) break;
    parts.unshift(path.basename(cursor));
    cursor = parent;
  }
  const baseReal = fs.existsSync(cursor) ? fs.realpathSync(cursor) : cursor;
  return parts.length ? path.join(baseReal, ...parts) : baseReal;
}

export function isDangerousArg(arg) {
  const text = String(arg || '').toLowerCase();
  return DANGEROUS_WORKER_ARGS.some((needle) => text === needle || text.startsWith(`${needle}=`));
}

export function sanitizeWorkerEntry(entry, index = 0) {
  if (!entry || typeof entry !== 'object') return { ok: false, reason: 'invalid-entry' };
  const id = String(entry.id || `worker-${index}`);
  const command = String(entry.command || '').trim();
  const args = Array.isArray(entry.args) ? entry.args.map((arg) => String(arg)) : [];
  if (!command) return { ok: false, id, reason: 'missing-command' };
  if (args.some(isDangerousArg)) return { ok: false, id, reason: 'dangerous-bypass-arg' };
  const verified = entry.verified === true;
  const permissionSeam = String(entry.permissionSeam || 'none');
  return {
    ok: true,
    worker: {
      id,
      command,
      args,
      verified,
      permissionSeam,
      admitted: verified && permissionSeam !== 'none',
      source: 'config',
    },
  };
}

export function loadWorkerConfig(entries) {
  const workers = [];
  const rejected = [];
  for (let index = 0; index < (entries || []).length; index += 1) {
    const result = sanitizeWorkerEntry(entries[index], index);
    if (!result.ok) rejected.push({ id: result.id, reason: result.reason });
    else workers.push(result.worker);
  }
  return { workers, rejected };
}

export function resolveInsideWorkspace(workspace, targetPath, { allowRoot = false } = {}) {
  const root = fs.existsSync(workspace) ? fs.realpathSync(workspace) : path.resolve(workspace);
  if (typeof targetPath !== 'string' || !targetPath.trim()) return null;
  if (path.isAbsolute(targetPath)) return null;
  const resolved = canonicalNearest(path.resolve(root, targetPath));
  const relative = path.relative(root, resolved);
  if (relative === '') {
    return allowRoot ? root : null;
  }
  if (relative.startsWith('..') || path.isAbsolute(relative)) {
    return null;
  }
  return resolved;
}

export function evaluateAction(action, workspace, { approved = false } = {}) {
  const kind = String(action?.kind || '');
  if (!SAFE_ACTIONS.has(kind)) {
    return { decision: 'blocked', reason: 'unsupported-action-kind' };
  }
  if (kind === 'noop' || kind === 'read-file') {
    return { decision: 'allowed', resolvedPath: null };
  }
  if (kind === 'write-file' && typeof action.content !== 'string') {
    return { decision: 'blocked', reason: 'missing-content' };
  }
  if (kind === 'run-command') {
    if (typeof action.command !== 'string' || !action.command.trim()) {
      return { decision: 'blocked', reason: 'missing-command' };
    }
    const cwdInside = resolveInsideWorkspace(workspace, action.path ?? '.', { allowRoot: true });
    if (!approved) {
      return { decision: 'blocked', reason: cwdInside ? 'command-requires-approval' : 'path-outside-workspace' };
    }
    const resolvedCwd = cwdInside ?? path.resolve(workspace, String(action.path || '.'));
    return { decision: 'allowed', resolvedPath: resolvedCwd, approvedOutside: !cwdInside };
  }
  const target = action.path;
  const inside = resolveInsideWorkspace(workspace, target, { allowRoot: false });
  if (!inside) {
    if (approved) {
      const resolved = path.resolve(workspace, String(target || ''));
      return { decision: 'allowed', resolvedPath: resolved, approvedOutside: true };
    }
    return { decision: 'blocked', reason: 'path-outside-workspace' };
  }
  return { decision: 'allowed', resolvedPath: inside };
}

export function validateTaskWorker(worker) {
  if (!worker) return { ok: false, reason: 'worker-not-found' };
  if (worker.verified !== true) return { ok: false, reason: 'worker-not-verified' };
  if (!worker.permissionSeam || worker.permissionSeam === 'none') {
    return { ok: false, reason: 'worker-permission-seam-missing' };
  }
  if ((worker.args || []).some(isDangerousArg)) {
    return { ok: false, reason: 'dangerous-bypass-arg' };
  }
  return { ok: true };
}
