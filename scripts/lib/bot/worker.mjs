import { spawn, spawnSync } from 'node:child_process';
import crypto from 'node:crypto';
import fs from 'node:fs';
import path from 'node:path';

import { prepareSoloWorktree } from '../execution/harness/solo/solo-worktree.mjs';
import { appendConversation, newId, nowIso } from './store.mjs';
import { evaluateAction, validateTaskWorker } from './policy.mjs';
import { runClient } from './runtime/clients.mjs';
import { requestCheck, decideCheck } from './runtime/backends/approval.mjs';
import { prepareInputs, proposal } from './runtime/desk/changes.mjs';
import { buildAccelerationSystemPrompt } from './acceleration-policy.mjs';

const APPROVABLE_REASONS = new Set(['path-outside-workspace']);

function digestText(value) {
  return typeof value === 'string' ? crypto.createHash('sha256').update(value).digest('hex') : '';
}

function actionBindingMatches(binding, action, kind) {
  if (!binding) return true;
  if (binding.kind !== kind) return false;
  if (binding.path !== (action?.path ? String(action.path) : '')) return false;
  if (binding.contentHash !== digestText(action?.content)) return false;
  if (binding.commandHash !== digestText(action?.command)) return false;
  return true;
}

function gitOutput(cwd, args) {
  const result = spawnSync('git', args, { cwd, encoding: 'utf8', windowsHide: true });
  if (result.status !== 0) return '';
  return String(result.stdout || '');
}

function workerEnv(entry) {
  const env = {};
  for (const [key, value] of Object.entries(entry?.env || {})) {
    const match = /^\$\{([A-Z_][A-Z0-9_]*)\}$/u.exec(String(value));
    if (match) env[key] = process.env[match[1]] || '';
  }
  return env;
}

export function computeDiff(workspace) {
  if (!workspace) return '';
  const status = gitOutput(workspace, ['status', '--porcelain']).trim();
  if (!status) return '';
  const trackedDiff = gitOutput(workspace, ['diff', '--no-color']).trim();
  return trackedDiff ? `${status}\n\n${trackedDiff}` : status;
}

function performAction(action, resolvedPath, workspace) {
  if (action.kind === 'write-file') {
    fs.mkdirSync(path.dirname(resolvedPath), { recursive: true });
    fs.writeFileSync(resolvedPath, action.content, 'utf8');
    return { ok: true };
  }
  if (action.kind === 'delete-file') {
    if (resolvedPath && fs.existsSync(resolvedPath)) fs.rmSync(resolvedPath, { force: true });
    return { ok: true };
  }
  if (action.kind === 'read-file') {
    return { ok: true };
  }
  return { ok: true };
}

export function createWorkerRunner({ store, projectDir, workers, notify }) {
  const byId = new Map((workers || []).map((worker) => [worker.id, worker]));
  const running = new Map();
  const regressions = new Map();
  const journalDir = path.join(store.root, 'journals');

  function getTask(taskId) {
    return store.state.tasks.find((task) => task.id === taskId) || null;
  }

  function appendJournal(journalPath, event) {
    fs.mkdirSync(path.dirname(journalPath), { recursive: true });
    const safeEntry = store.redact({ ...event, at: nowIso() });
    fs.appendFileSync(journalPath, `${JSON.stringify(safeEntry)}\n`, 'utf8');
  }

  function recordEvent(task, journalPath, event) {
    const entry = { id: newId('evt'), ...event, at: nowIso() };
    task.events.push(entry);
    if (journalPath) appendJournal(journalPath, entry);
    if (task.events.length > 400) task.events = task.events.slice(-400);
  }

  async function createTask({ title, prompt, workerId, files = [], desk }) {
    const worker = workerId ? byId.get(workerId) : workers.find(item => item.admitted);
    const admission = validateTaskWorker(worker);
    if (!admission.ok) return { ok: false, status: 400, error: admission.reason };
    if (!Array.isArray(files) || files.length > 8 || files.some(f => typeof f !== 'string') ||
        (worker.source === 'builtin' && (typeof prompt !== 'string' || !prompt.trim() || prompt.length > 32000))) {
      return { ok: false, status: 400, error: 'invalid-task-input' };
    }
    if (store.state.tasks.filter(item => ['queued', 'running', 'checkpoint'].includes(item.status)).length >= 2) {
      return { ok: false, status: 429, error: 'workers-busy' };
    }
    const task = {
      id: newId('task'),
      ...(desk && { threadId: desk.threadId, model: desk.model, context:desk.context,
        accelerationPolicy: desk.accelerationPolicy, proposals:[] }),
      title: String(title || prompt || '未命名任务').slice(0, 160),
      files,
      prompt: String(prompt || ''),
      workerId: worker.id,
      status: 'queued',
      turn: 0,
      workspace: '',
      journalPath: '',
      events: [],
      actions: [],
      approvals: [],
      approvedActions: [],
      approvedActionBindings: [],
      blockedAction: null,
      result: null,
      diff: '',
      error: '',
      createdAt: nowIso(),
      updatedAt: nowIso(),
    };
    store.state.tasks.push(task);
    store.audit('task-created', { taskId: task.id, workerId: worker.id });
    store.save();
    void startTaskTurn(task, 1);
    return { ok: true, status: 202, task };
  }

  function addApprovalInbox(task, approval) {
    const item = {
      id: newId('inbox'),
      kind: 'needs_you',
      title: `需要你决定：${task.title}`,
      body: 'worker 请求越界操作，已阻塞等待批准',
      taskId: task.id,
      approvalId: approval.id,
      status: 'open',
      read: false,
      createdAt: nowIso(),
    };
    store.state.inbox.push(item);
    store.audit('approval-requested', { taskId: task.id, approvalId: approval.id, inboxId: item.id });
    store.save();
    notify?.('AIOS Bot 需要你', item.title);
    return item;
  }

  async function handleAction(task, journalPath, action, turnState) {
    if (turnState.settled) return;
    const actionId = String(action?.id || newId('action'));
    const kind = String(action?.kind || '');
    if (kind === 'run-command') {
      turnState.settled = true;
      turnState.child?.kill();
      const requested = action.path && action.path !== '.' ? null : requestCheck(store, task, action.command, true);
      if (!requested?.ok) {
        task.status = 'failed';
        task.error = 'command-not-allowed';
        store.audit('command-rejected', { taskId: task.id });
        store.save();
      }
      return;
    }
    const binding = (task.approvedActionBindings || []).find((entry) => entry.actionId === actionId);
    const hasApprovalId = (task.approvedActions || []).includes(actionId);
    const isApproved = hasApprovalId && actionBindingMatches(binding, action, kind);
    const readOnly = task.accelerationPolicy?.enabled === true && task.accelerationPolicy.mode === 'analysis'
      && ['write-file', 'delete-file'].includes(kind);
    const verdict = readOnly
      ? { decision: 'blocked', reason: 'analysis-mode-read-only' }
      : evaluateAction({ ...action, kind }, turnState.workspace, { approved: isApproved });
    const actionRecord = {
      id: actionId,
      kind,
      path: action?.path ? String(action.path) : '',
      turn: turnState.turn,
      decision: verdict.decision,
      reason: verdict.reason || '',
      approved: isApproved,
      at: nowIso(),
    };
    task.actions.push(actionRecord);
    recordEvent(task, journalPath, { type: 'action-observed', actionId, kind, decision: verdict.decision });
    if (verdict.decision === 'allowed') {
      if (isApproved) {
        task.approvedActions = (task.approvedActions || []).filter((item) => item !== actionId);
        task.approvedActionBindings = (task.approvedActionBindings || []).filter((item) => item.actionId !== actionId);
      }
      try {
        const proposed = task.threadId && kind === 'write-file' ? proposal(task, action.path, action.content) : null;
        const outcome = performAction({ ...action, kind }, verdict.resolvedPath, turnState.workspace);
        if (proposed && outcome.ok) task.proposals.push(proposed);
        actionRecord.outcome = outcome;
        recordEvent(task, journalPath, { type: 'action-executed', actionId, ok: outcome.ok !== false });
      } catch (error) {
        actionRecord.outcome = { ok: false, error: String(error.message || error) };
        recordEvent(task, journalPath, { type: 'action-error', actionId, error: String(error.message || error) });
      }
      task.diff = computeDiff(turnState.workspace);
      task.updatedAt = nowIso();
      store.save();
      return;
    }
    if (!APPROVABLE_REASONS.has(verdict.reason)) {
      actionRecord.outcome = { ok: false, error: verdict.reason || 'action-blocked' };
      recordEvent(task, journalPath, { type: 'action-error', actionId, error: verdict.reason || 'action-blocked' });
      task.diff = computeDiff(turnState.workspace);
      task.updatedAt = nowIso();
      store.save();
      return;
    }
    const approval = {
      id: newId('approval'),
      taskId: task.id,
      actionId,
      action: {
        kind,
        path: action?.path ? String(action.path) : '',
        contentHash: digestText(action?.content),
        commandHash: digestText(action?.command),
      },
      turn: turnState.turn,
      status: 'open',
      createdAt: nowIso(),
    };
    task.approvals.push(approval);
    task.blockedAction = { approvalId: approval.id, actionId, kind, path: approval.action.path };
    task.status = 'needs_you';
    task.diff = computeDiff(turnState.workspace);
    task.updatedAt = nowIso();
    turnState.settled = true;
    addApprovalInbox(task, approval);
    try { turnState.child?.kill(); } catch {}
  }

  async function handleResult(task, journalPath, message) {
    const summary = store.redact(String(message?.summary || message?.message || '任务完成'));
    task.result = {
      summary,
      diff: computeDiff(task.workspace),
      completedAt: nowIso(),
      turn: task.turn,
    };
    task.diff = task.result.diff || computeDiff(task.workspace);
    task.status = 'completed';
    task.error = '';
    task.updatedAt = nowIso();
    appendConversation(store, { role: 'assistant', content: summary, taskId: task.id });
    const memory = {
      id: newId('mem'),
      scope: 'task',
      scopeId: task.id,
      content: store.redact(summary),
      source: `task:${task.id}`,
      createdAt: nowIso(),
    };
    store.state.memories.push(memory);
    recordEvent(task, journalPath, { type: 'result-recorded', summary });
    store.audit('task-completed', { taskId: task.id });
    store.save();
    notify?.('AIOS Bot 任务完成', task.title);
  }

  async function handleLine(task, journalPath, line, turnState) {
    if (turnState.settled || task.interrupted) return;
    const text = line.trim();
    if (!text) return;
    let message;
    try { message = JSON.parse(text); } catch {
      recordEvent(task, journalPath, { type: 'stdout', text: text.slice(0, 500) });
      return;
    }
    if (message.type === 'progress' || message.type === 'checkpoint') {
      task.status = message.type === 'checkpoint' ? 'checkpoint' : 'running';
      task.updatedAt = nowIso();
      const entry = { id: newId('evt'), type: message.type, message: store.redact(String(message.message || '')) };
      recordEvent(task, journalPath, entry);
      store.save();
      return;
    }
    if (message.type === 'action') {
      await handleAction(task, journalPath, message, turnState);
      return;
    }
    if (message.type === 'result') {
      if (message.command == null) {
        await handleResult(task, journalPath, message);
      } else {
        task.diff = computeDiff(task.workspace);
        task.pendingSummary = store.redact(String(message.summary || message.message || ''));
        const check = requestCheck(store, task, message.command, true,
          byId.get(task.workerId)?.source === 'builtin' ? projectDir : undefined);
        if (!check.ok) {
          task.status = 'failed';
          delete task.pendingSummary;
          task.error = check.error;
          store.audit('command-rejected', { taskId: task.id });
          store.save();
        } else {
          notify?.('AIOS Bot 需要你批准检查', task.title);
        }
      }
      turnState.settled = true;
      return;
    }
    recordEvent(task, journalPath, { type: 'worker-event', workerType: String(message.type || 'unknown') });
  }

  async function startTaskTurn(task, turn) {
    const worker = byId.get(task.workerId);
    const admission = validateTaskWorker(worker);
    if (!admission.ok) {
      task.status = 'failed';
      task.error = admission.reason;
      task.updatedAt = nowIso();
      store.save();
      return;
    }
    if (!task.workspace) {
      try {
        const worktree = await prepareSoloWorktree({
          rootDir: projectDir,
          sessionId: task.id,
          objective: task.title,
          enabled: true,
        });
        task.workspace = worktree.path;
        if (task.threadId) prepareInputs(task,projectDir);
        task.journalPath = path.join(journalDir, `${task.id}-turn-${turn}.ndjson`);
      } catch (error) {
        if (task.interrupted) return;
        task.status = 'failed';
        task.error = `worktree-failed:${error.message || error}`;
        task.updatedAt = nowIso();
        store.audit('task-worktree-failed', { taskId: task.id, error: task.error });
        store.save();
        return;
      }
    }
    if (!task.journalPath) task.journalPath = path.join(journalDir, `${task.id}-turn-${turn}.ndjson`);
    const previousChild = running.get(task.id);
    if (previousChild && previousChild.exitCode === null) {
      await Promise.race([
        new Promise((resolve) => previousChild.once('close', resolve)),
        new Promise((resolve) => setTimeout(resolve, 1500)),
      ]);
    }
    if (task.interrupted) return;
    task.turn = turn;
    task.status = 'running';
    task.updatedAt = nowIso();
    store.save();
    const turnState = { settled: false, child: null, turn, workspace: task.workspace };
    if (worker.source === 'builtin') {
      recordEvent(task, task.journalPath, { type: 'turn-started', turn, workerId: worker.id });
      try {
        await runClient(worker, task, running, event =>
          handleLine(task, task.journalPath, JSON.stringify(event), turnState));
      } catch (error) {
        if (task.interrupted) return;
        task.status = 'failed';
        task.error = error.code || error.message;
        task.updatedAt = nowIso();
        task.diff = computeDiff(task.workspace);
        recordEvent(task, task.journalPath, { type: 'turn-failed', error: task.error });
        store.audit('task-failed', { taskId: task.id, error: task.error });
        store.state.inbox.push({ id: newId('inbox'), kind: 'needs_you', taskId: task.id,
          title: '任务未完成：' + task.title, body: task.error, read: false, status: 'open', createdAt: nowIso() });
        store.save();
        notify?.('AIOS Bot 任务失败', task.title);
      }
      return;
    }
    const child = spawn(worker.command, worker.args, {
      cwd: task.workspace,
      env: {
        ...process.env,
        ...workerEnv(worker),
        AIOS_WORKSPACE: task.workspace,
        AIOS_TASK_ID: task.id,
        AIOS_TASK_TITLE: task.title,
        AIOS_TASK_PROMPT: [buildAccelerationSystemPrompt(task.accelerationPolicy),
          turn > 1 ? `${task.prompt}\n\n(继续已批准操作)` : task.prompt].filter(Boolean).join('\n\n'),
        AIOS_TURN: String(turn),
        AIOS_APPROVED_ACTIONS: JSON.stringify(task.approvedActions || []),
      },
      stdio: ['ignore', 'pipe', 'pipe'],
      windowsHide: true,
    });
    turnState.child = child;
    running.set(task.id, child);
    recordEvent(task, task.journalPath, { type: 'turn-started', turn, workerId: worker.id });
    let buffer = '';
    let chain = Promise.resolve();
    let stderr = '';
    child.stdout.setEncoding('utf8');
    child.stderr.setEncoding('utf8');
    child.stdout.on('data', (chunk) => {
      buffer += chunk;
      let index = buffer.indexOf('\n');
      while (index >= 0) {
        const line = buffer.slice(0, index).replace(/\r$/, '');
        buffer = buffer.slice(index + 1);
        chain = chain.then(() => handleLine(task, task.journalPath, line, turnState)).catch(() => {});
        index = buffer.indexOf('\n');
      }
    });
    child.stderr.on('data', (chunk) => {
      stderr = `${stderr}${chunk}`.slice(-2000);
    });
    const closed = new Promise((resolve) => {
      let done = false;
      child.once('error', (error) => {
        if (done) return;
        done = true;
        stderr = `${stderr}${stderr ? '\n' : ''}${error?.message || error}`.slice(-2000);
        resolve(-1);
      });
      child.once('close', (code) => {
        if (done) return;
        done = true;
        resolve(code);
      });
    });
    const code = await closed;
    if (buffer.trim()) {
      const tail = buffer;
      buffer = '';
      chain = chain.then(() => handleLine(task, task.journalPath, tail, turnState)).catch(() => {});
    }
    await chain;
    if (running.get(task.id) === child) running.delete(task.id);
    if (turnState.settled || task.interrupted) return;
    task.status = 'failed';
    task.error = `worker-exited:${code}${stderr.trim() ? `:${stderr.trim().slice(0, 300)}` : ''}`;
    task.diff = computeDiff(task.workspace);
    task.updatedAt = nowIso();
    recordEvent(task, task.journalPath, { type: 'turn-failed', code });
    store.audit('task-failed', { taskId: task.id, code });
    store.save();
    notify?.('AIOS Bot 任务失败', task.title);
  }

  async function approveTask(taskId, { approvalId, decision } = {}) {
    const task = getTask(taskId);
    if (!task) return { ok: false, status: 404, error: 'task-not-found' };
    if (task.check && task.check.id === approvalId) {
      const controller = new AbortController();
      const result = await decideCheck(store, task, approvalId, decision, {
        projectDir, signal: controller.signal,
        onFinish() {
          regressions.delete(task.id);
          notify?.('AIOS · test:regression', task.result?.summary || task.error);
        },
      });
      if (result.ok && result.status === 202) {
        if (task.check.status === 'executing') regressions.set(task.id, controller);
        return result;
      }
      if (result.ok && task.check.fromWorker) {
        const summary = task.pendingSummary;
        delete task.pendingSummary;
        if (task.check.status === 'passed') {
          await handleResult(task, task.journalPath, {
            summary: [summary, '已通过检查 ' + task.check.command.join(' ')].filter(Boolean).join('\n'),
          });
        } else {
          task.error = task.check.status === 'denied' ? 'approval-denied' : 'command-failed';
          store.save();
        }
      }
      return result;
    }
    if (!['approve', 'deny'].includes(decision)) return { ok: false, status: 400, error: 'explicit-decision-required' };
    if (task.status !== 'needs_you' || !task.blockedAction) {
      return { ok: false, status: 409, error: 'task-not-waiting-approval' };
    }
    const approval = task.approvals.find((entry) => entry.id === approvalId && entry.status === 'open');
    if (!approval) return { ok: false, status: 404, error: 'approval-not-found' };
    approval.decidedAt = nowIso();
    const inboxItem = store.state.inbox.find((item) => item.approvalId === approval.id && item.status === 'open');
    if (inboxItem) {
      inboxItem.status = decision === 'approve' ? 'resolved' : 'denied';
      inboxItem.resolvedAt = nowIso();
    }
    if (decision !== 'approve') {
      approval.status = 'denied';
      task.status = 'cancelled';
      task.error = 'approval-denied';
      task.blockedAction = null;
      task.updatedAt = nowIso();
      store.save();
      return { ok: true, status: 200, task };
    }
    approval.status = 'approved';
    task.approvedActions = [...(task.approvedActions || []), approval.actionId];
    task.approvedActionBindings = [
      ...(task.approvedActionBindings || []),
      { actionId: approval.actionId, ...approval.action },
    ];
    task.blockedAction = null;
    task.status = 'queued';
    task.updatedAt = nowIso();
    store.audit('approval-approved', { taskId: task.id, approvalId: approval.id });
    store.save();
    const nextTurn = task.turn + 1;
    void startTaskTurn(task, nextTurn);
    return { ok: true, status: 200, task };
  }

  function shutdown() {
    for (const controller of regressions.values()) controller.abort();
    for (const child of running.values()) {
      try { child.kill(); } catch {}
    }
    running.clear();
  }

  function reloadWorkers(nextWorkers = []) {
    byId.clear();
    for (const worker of nextWorkers) byId.set(worker.id, worker);
  }

  function interrupt(task) {
    if (regressions.has(task.id)) {
      regressions.get(task.id).abort();
      return true;
    }
    if (!['running','queued','checkpoint'].includes(task.status) || task.check?.status === 'executing') return false;
    task.interrupted = true;
    task.status = 'paused';
    task.updatedAt = nowIso();
    running.get(task.id)?.kill();
    recordEvent(task, task.journalPath, { type:'interrupted' });
    store.save();
    return true;
  }

  return { createTask, approveTask, getTask, startTaskTurn, interrupt, shutdown, reloadWorkers };
}
