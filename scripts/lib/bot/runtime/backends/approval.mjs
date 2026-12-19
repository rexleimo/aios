import { commandSpec, executeCheck } from './checks.mjs';
import { newId, nowIso } from '../../store.mjs';
import { describeRegression, isRegression } from './regression/spec.mjs';
import { executeRegression } from './regression/execution.mjs';

export function requestCheck(store, task, command, fromWorker = false, projectDir) {
  if (!task) return { ok: false, status: 404, error: 'task-not-found' };
  if (!task.workspace || task.check?.regression || (!fromWorker && task.status !== 'completed') ||
      ['pending', 'executing'].includes(task.check?.status)) {
    return { ok: false, status: 409, error: 'task-not-ready' };
  }
  const regression = fromWorker && isRegression(command);
  let details;
  try {
    details = regression ? describeRegression(projectDir, task) : { cwd: commandSpec(command, task.workspace).cwd };
  } catch {
    return { ok: false, status: 400, error: regression ? 'regression-unsupported' : 'command-not-allowed' };
  }
  const check = {
    id: newId('check'), status: 'pending', command: [...command], ...details,
    requestedAt: nowIso(), fromWorker,
  };
  task.check = check;
  task.status = 'needs_you';
  task.updatedAt = nowIso();
  store.state.inbox.push({ id: newId('inbox'), kind: 'needs_you', taskId: task.id,
    approvalId: check.id, title: regression ? '确认在本机执行项目完整回归' : '确认工作区检查', body: JSON.stringify(check.command),
    status: 'open', read: false, createdAt: nowIso() });
  store.audit('command-requested', { taskId: task.id, checkId: check.id, command });
  store.save();
  return { ok: true, status: 202, task };
}

export async function decideCheck(store, task, approvalId, decision, context = {}) {
  const check = task.check;
  if (task.status !== 'needs_you' || check.status !== 'pending' || check.id !== approvalId) {
    return { ok: false, status: 409, error: 'stale-command-approval' };
  }
  if (!['approve', 'deny'].includes(decision)) return { ok: false, status: 400, error: 'explicit-decision-required' };
  if (check.regression && decision === 'approve' && store.state.tasks.some(other =>
    other !== task && other.check?.regression && other.check.status === 'executing')) {
    return { ok: false, status: 409, error: 'regression-busy' };
  }
  const item = store.state.inbox.find(i => i.approvalId === check.id);
  if (item) Object.assign(item, { read: true, status: decision === 'approve' ? 'resolved' : 'denied' });
  const approved = decision === 'approve';
  check.status = approved ? 'executing' : 'denied';
  task.status = approved ? 'running' : check.fromWorker ? 'cancelled' : 'completed';
  task.updatedAt = check.decidedAt = nowIso();
  store.audit('command-' + decision, { taskId: task.id, checkId: check.id });
  // Consume this decision before any asynchronous work. Never replay a partial run after restart.
  store.save();
  if (approved && check.regression) {
    void executeRegression(store, task, context).catch(() => {
      task.status = 'failed';
      task.error = 'regression-unavailable';
      check.status = 'failed';
      task.updatedAt = check.finishedAt = nowIso();
      try { store.save(); } catch { /* still visible in memory after a storage error */ }
    }).finally(() => context.onFinish?.());
    return { ok: true, status: 202, task };
  }
  if (approved) {
    try {
      const spec = commandSpec(check.command, task.workspace);
      if (spec.cwd !== check.cwd) throw new Error('workspace changed');
      check.outcome = store.redact(await executeCheck(check.command, check.cwd));
    } catch {
      check.outcome = { ok: false, status: null, stdout: '', stderr: '工作区或命令校验失败' };
    }
    check.status = check.outcome.ok ? 'passed' : 'failed';
    task.status = check.fromWorker && !check.outcome.ok ? 'failed' : 'completed';
    task.updatedAt = check.finishedAt = nowIso();
    store.audit('command-finished', { taskId: task.id, checkId: check.id, status: check.status });
    store.save();
  }
  return { ok: true, status: 200, task };
}
