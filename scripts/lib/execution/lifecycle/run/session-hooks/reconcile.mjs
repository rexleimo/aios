/**
 * Reconcile sessions that stopped without reaching the normal session-end hook.
 *
 * The run summary persists `updatedAt` but carries no owner field, so staleness alone
 * cannot prove a session is dead. Reconciliation is therefore conservative and combines
 * two signals: the session-owner liveness record (when present) and a stale-threshold
 * backstop for a running/backoff session. The last checkpoint remains immutable;
 * reconciliation adds an auditable interruption record and a reviewable memory candidate.
 */

import { promises as fs } from 'node:fs';
import path from 'node:path';
import { resolveContextDbRoot } from '../../../../environment/aios/state-root.mjs';
import { atomicWriteText } from '../../../../memory/memo/storage/base/fs-io.mjs';
import { getSoloHarnessPaths } from '../../../harness/solo/solo-journal/plumbing/paths.mjs';
import { checkRunSummaryConsistency } from '../../../harness/solo/solo-journal/content/consistency.mjs';
import { readSoloRunSummary } from '../../../harness/solo/solo-journal/content/summary.mjs';
import { readSessionOwner, verifyOwnerLease } from '../../../harness/solo/solo-journal/content/owner.mjs';
import { autoMemoSessionClose, readSessionCloseCandidate } from './close.mjs';

const INTERRUPTION_FILE = 'session-interruption.json';
const ACTIVE_STATUSES = new Set(['running', 'backoff']);
const TERMINAL_STATUSES = new Set(['done', 'stopped', 'failed', 'blocked', 'human-gate', 'interrupted']);
const SUSPENDED_STATUSES = new Set(['paused']);
export const DEFAULT_STALE_AFTER_MS = 10 * 60 * 1000;

function sessionsRoot(rootDir, env = process.env) {
  return path.join(resolveContextDbRoot(rootDir, { preferLegacyExisting: true, env }), 'sessions');
}

function interruptionPath(rootDir, sessionId, env = process.env) {
  return path.join(getSoloHarnessPaths({ rootDir, sessionId }).dir, INTERRUPTION_FILE);
}

async function readJson(filePath) {
  try {
    return JSON.parse(await fs.readFile(filePath, 'utf8'));
  } catch (error) {
    if (error?.code === 'ENOENT') return null;
    throw error;
  }
}

async function latestStartedWithoutCompletion(rootDir, sessionId) {
  const hookPath = getSoloHarnessPaths({ rootDir, sessionId }).hookEventsPath;
  try {
    const lines = (await fs.readFile(hookPath, 'utf8')).split(/\r?\n/u).filter(Boolean);
    const states = new Map();
    for (const line of lines) {
      const event = JSON.parse(line);
      if (event?.kind !== 'iteration-lifecycle') continue;
      states.set(Number(event.iteration), event.status);
    }
    const incomplete = [...states.entries()]
      .filter(([, status]) => status === 'started')
      .map(([iteration]) => iteration)
      .sort((a, b) => b - a)[0];
    return Number.isFinite(incomplete) ? incomplete : null;
  } catch {
    return null;
  }
}

async function listSessionIds(rootDir, env = process.env) {
  try {
    const entries = await fs.readdir(sessionsRoot(rootDir, env), { withFileTypes: true });
    return entries.filter((entry) => entry.isDirectory()).map((entry) => entry.name).sort();
  } catch (error) {
    if (error?.code === 'ENOENT') return [];
    throw error;
  }
}

function isStale(summary, nowMs, staleAfterMs) {
  const updatedMs = Date.parse(summary?.updatedAt || '');
  return Number.isFinite(updatedMs) && nowMs - updatedMs >= staleAfterMs;
}

/* 中文注释：这些判定下旧租约仍然可信，对账不得插手。'recycled' 故意不在列——
   那正是 B2 要拦的：pid 号被新进程拿走了，kill(pid,0) 会说“活”，但活着的不是这个会话。 */
const LEASE_HONORED_VERDICTS = new Set(['self', 'ours', 'unprovable']);

/**
 * Reconcile stale non-terminal solo sessions.
 *
 * @returns {{ inspected: number, reconciled: Array, skipped: Array }}
 */
export async function reconcileUnclosedSessions({
  rootDir,
  activeSessionId = '',
  staleAfterMs = DEFAULT_STALE_AFTER_MS,
  now = new Date(),
  env = process.env,
  logger = console,
  /* 中文注释：探针依赖可注入，只为让“PID 复用”这个反例能被客观测到。
     默认值走真实 OS 探测；不注入时行为等于生产路径。 */
  ownerLeaseProbe = null,
} = {}) {
  if (!rootDir) return { inspected: 0, reconciled: [], skipped: [] };
  const result = { inspected: 0, reconciled: [], skipped: [] };
  const nowMs = now.getTime();

  for (const sessionId of await listSessionIds(rootDir, env)) {
    result.inspected += 1;
    if (sessionId === activeSessionId) {
      result.skipped.push({ sessionId, reason: 'active-session' });
      continue;
    }

    const summary = await readSoloRunSummary({ rootDir, sessionId });
    if (!summary) {
      result.skipped.push({ sessionId, reason: 'missing-summary' });
      continue;
    }
    const status = String(summary.status || '').trim().toLowerCase();
    if (TERMINAL_STATUSES.has(status)) {
      result.skipped.push({ sessionId, reason: `terminal:${status}` });
      continue;
    }
    if (SUSPENDED_STATUSES.has(status)) {
      result.skipped.push({ sessionId, reason: 'paused' });
      continue;
    }
    const owner = await readSessionOwner(rootDir, sessionId);
    /* 中文注释：不再用“pid 有人用”当“会话还活着”的证据。租约判定分成四种事实：
       self/ours/unprovable 尊重租约；recycled 是 PID 被复用，不能继续替它保平安。 */
    const lease = owner ? verifyOwnerLease(owner, ownerLeaseProbe || undefined) : null;
    if (owner && lease && LEASE_HONORED_VERDICTS.has(lease.verdict)) {
      result.skipped.push({
        sessionId,
        reason: lease.verdict === 'unprovable' ? 'owner-alive-identity-unprovable' : 'owner-alive',
        ownerPid: lease.pid,
        ownerVerdict: lease.verdict,
        ownerIdentityDetail: lease.detail,
      });
      continue;
    }
    if (!ACTIVE_STATUSES.has(status) || !isStale(summary, nowMs, staleAfterMs)) {
      result.skipped.push({ sessionId, reason: 'not-stale' });
      continue;
    }

    const existing = await readJson(interruptionPath(rootDir, sessionId, env));
    if (existing) {
      result.skipped.push({ sessionId, reason: 'already-reconciled' });
      continue;
    }

    const incompleteIteration = await latestStartedWithoutCompletion(rootDir, sessionId);
    // 完成数与漂移判定同源：完成数取账本（iteration 记录），不取 summary 投影。投影在崩溃窗口内
    // 可能滞后，若拿它当证据，恢复记录本身会报出账本不支持的轮数。
    const consistency = await checkRunSummaryConsistency({ rootDir, sessionId, summary });
    const lastCompletedIteration = consistency.ledger.lastIteration;
    const ownerDead = Boolean(owner && lease && lease.verdict === 'dead');
    const ownerRecycled = Boolean(owner && lease && lease.verdict === 'recycled');
    const interruptionReason = ownerRecycled
      ? 'lease-owner-pid-recycled'
      : ownerDead
        ? 'process-crashed-during-iteration'
        : (incompleteIteration !== null ? 'stale-running-with-incomplete-iteration' : 'process-exited-before-session-finalizer');
    const interruption = {
      schemaVersion: 1,
      kind: 'session-interruption',
      sessionId,
      status: 'interrupted',
      previousStatus: status,
      reason: interruptionReason,
      detectedAt: now.toISOString(),
      lastCheckpointAt: summary.updatedAt || null,
      lastCompletedIteration,
      incompleteIteration,
      resumeAvailable: true,
      evidenceRefs: [
        `checkpoint:session/${sessionId}/iteration-${String(lastCompletedIteration).padStart(4, '0')}`,
        `journal:session/${sessionId}/run-summary.json`,
      ],
    };
    if (owner && lease) {
      // 身份判定是本次中断的可驳证依据：没有它，后人只能重跑一次相同探测。
      interruption.ownerIdentity = {
        verdict: lease.verdict,
        pid: lease.pid,
        detail: lease.detail,
      };
    }
    if (!consistency.consistent) {
      // 只记录，不修复：恢复记录必须能解释“为什么完成数与投影不一致”，
      // 而静默改写会把被观测的漂移事实消掉。修复属独立决定（work-6 S3）。
      interruption.summaryDrift = {
        fields: consistency.driftFields,
        projected: consistency.projected,
        ledger: consistency.ledger,
      };
    }
    await atomicWriteText(interruptionPath(rootDir, sessionId, env), `${JSON.stringify(interruption, null, 2)}\n`);

    // Candidate generation remains proposal-only. The immutable interruption
    // record is the evidence that explains why this candidate was produced.
    const candidate = await autoMemoSessionClose({ rootDir, sessionId, env });
    result.reconciled.push({ sessionId, interruption, candidateId: candidate?.candidateId || null });
    if (logger?.log) logger.log(`[session-reconcile] interrupted session recorded: ${sessionId}`);
  }

  return result;
}

export { INTERRUPTION_FILE, interruptionPath };
