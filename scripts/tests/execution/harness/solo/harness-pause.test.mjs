import assert from 'node:assert/strict';
import { execFileSync } from 'node:child_process';
import fs from 'node:fs';
import { mkdtemp, mkdir, rm } from 'node:fs/promises';
import os from 'node:os';
import path from 'node:path';
import test from 'node:test';

import {
  initSoloRunJournal,
  readSoloControl,
  readSoloRunStatus,
  requestSoloHarnessPause,
  requestSoloHarnessStop,
  writeSoloRunSummary,
} from '../../../../lib/execution/harness/solo/solo-journal.mjs';
import { runSoloHarnessLoop } from '../../../../lib/execution/harness/solo/solo-runtime.mjs';
import { finalizeSoloWorktree, prepareSoloWorktree } from '../../../../lib/execution/harness/solo/solo-worktree.mjs';
import { reconcileUnclosedSessions } from '../../../../lib/execution/lifecycle/run/session-hooks/reconcile.mjs';
import { runHarnessCommand } from '../../../../lib/execution/lifecycle/run/harness/execution/commands.mjs';
import { parseArgs } from '../../../../lib/tooling/cli/parse-args.mjs';

test('runSoloHarnessLoop suspends cleanly on pause without invoking onSessionEnd', async () => {
  const rootDir = await mkdtemp(path.join(os.tmpdir(), 'aios-harness-pause-loop-'));
  try {
    const sessionId = 'pause-loop-1';
    await initSoloRunJournal({ rootDir, sessionId, objective: 'Verify pause suspend' });
    await requestSoloHarnessPause({ rootDir, sessionId, reason: 'manual-login' });

    let sessionEndCalled = false;
    let turnCount = 0;
    const result = await runSoloHarnessLoop({
      rootDir,
      sessionId,
      objective: 'Verify pause suspend',
      maxIterations: 3,
      executeTurn: async () => {
        turnCount += 1;
        return { outcome: 'success', shouldStop: true };
      },
      lifecycleHooks: {
        onSessionEnd: async () => {
          sessionEndCalled = true;
        },
      },
    });

    assert.equal(turnCount, 0);
    assert.equal(result.pausedByControl, true);
    assert.equal(result.stoppedByControl, false);
    assert.equal(result.summary.status, 'paused');
    assert.equal(result.summary.lastOutcome, 'paused');
    assert.equal(result.summary.lastFailureClass, 'pause-requested');
    assert.equal(result.summary.pauseRequested, false);
    assert.equal(sessionEndCalled, false);
  } finally {
    await rm(rootDir, { recursive: true, force: true });
  }
});

test('stopRequested takes precedence over pauseRequested and invokes onSessionEnd', async () => {
  const rootDir = await mkdtemp(path.join(os.tmpdir(), 'aios-harness-stop-over-pause-'));
  try {
    const sessionId = 'stop-over-pause-1';
    await initSoloRunJournal({ rootDir, sessionId, objective: 'Verify stop overrides pause' });
    await requestSoloHarnessPause({ rootDir, sessionId, reason: 'manual-login' });
    await requestSoloHarnessStop({ rootDir, sessionId, reason: 'abort-now' });

    const control = await readSoloControl({ rootDir, sessionId });
    assert.equal(control.stopRequested, true);
    assert.equal(control.pauseRequested, false);

    let sessionEndReason = '';
    const result = await runSoloHarnessLoop({
      rootDir,
      sessionId,
      objective: 'Verify stop overrides pause',
      maxIterations: 3,
      executeTurn: async () => ({ outcome: 'success', shouldStop: true }),
      lifecycleHooks: {
        onSessionEnd: async (payload) => {
          sessionEndReason = payload.reason;
        },
      },
    });

    assert.equal(result.stoppedByControl, true);
    assert.equal(result.pausedByControl, false);
    assert.equal(result.summary.status, 'stopped');
    assert.equal(sessionEndReason, 'control-stop-request');
  } finally {
    await rm(rootDir, { recursive: true, force: true });
  }
});

test('reconcileUnclosedSessions skips a paused session even when stale', async () => {
  const rootDir = await mkdtemp(path.join(os.tmpdir(), 'aios-harness-reconcile-paused-'));
  try {
    const sessionId = 'paused-session-1';
    const journal = await initSoloRunJournal({ rootDir, sessionId, objective: 'Paused waiting for user' });
    await writeSoloRunSummary({
      rootDir,
      ...journal.summary,
      status: 'paused',
      updatedAt: '2024-01-01T00:00:00.000Z',
    });

    const reconciled = await reconcileUnclosedSessions({
      rootDir,
      staleAfterMs: 1,
      now: new Date('2026-12-14T00:00:00.000Z'),
    });

    assert.equal(reconciled.reconciled.length, 0);
    assert.deepEqual(reconciled.skipped, [{ sessionId, reason: 'paused' }]);
  } finally {
    await rm(rootDir, { recursive: true, force: true });
  }
});

test('finalizeSoloWorktree preserves worktree when finalStatus is paused', async () => {
  const repoDir = await mkdtemp(path.join(os.tmpdir(), 'aios-harness-wt-pause-'));
  let worktree = null;
  try {
    await mkdir(repoDir, { recursive: true });
    execFileSync('git', ['init'], { cwd: repoDir, stdio: 'ignore' });
    execFileSync('git', ['config', 'user.email', 'test@example.invalid'], { cwd: repoDir });
    execFileSync('git', ['config', 'user.name', 'Test'], { cwd: repoDir });
    execFileSync('git', ['commit', '--allow-empty', '-m', 'init'], { cwd: repoDir, stdio: 'ignore' });

    worktree = await prepareSoloWorktree({
      rootDir: repoDir,
      sessionId: 'wt-pause-1',
      objective: 'Test worktree pause preserve',
      enabled: true,
    });
    const finalized = await finalizeSoloWorktree({
      rootDir: repoDir,
      worktree,
      finalStatus: 'paused',
    });

    assert.equal(finalized.preserved, true);
    assert.equal(fs.existsSync(finalized.path), true);
  } finally {
    if (worktree?.path) {
      try {
        execFileSync('git', ['worktree', 'remove', '--force', worktree.path], { cwd: repoDir, stdio: 'ignore' });
      } catch {
        // ignore best-effort cleanup
      }
    }
    if (worktree?.workspacePath) {
      await rm(worktree.workspacePath, { recursive: true, force: true });
    }
    await rm(repoDir, { recursive: true, force: true });
  }
});

test('CLI parseArgs and runHarnessCommand support pause followed by resume', async () => {
  const parsed = parseArgs(['harness', 'pause', '--session', 's1', '--reason', 'manual-login', '--json']);
  assert.equal(parsed.command, 'harness');
  assert.equal(parsed.options.subcommand, 'pause');
  assert.equal(parsed.options.sessionId, 's1');
  assert.equal(parsed.options.reason, 'manual-login');
  assert.equal(parsed.options.json, true);

  const rootDir = await mkdtemp(path.join(os.tmpdir(), 'aios-harness-cli-pause-resume-'));
  const silentIo = { log() {} };
  try {
    const sessionId = 'cli-pause-1';
    await initSoloRunJournal({ rootDir, sessionId, objective: 'CLI pause then resume' });

    const paused = await runHarnessCommand(
      { subcommand: 'pause', sessionId, reason: 'captcha-check', json: true },
      { rootDir, io: silentIo },
    );
    assert.equal(paused.exitCode, 0);
    assert.equal(paused.status.pauseRequested, true);
    assert.equal(paused.status.stopRequested, false);

    const statusBeforeResume = await readSoloRunStatus({ rootDir, sessionId });
    assert.equal(statusBeforeResume.pauseRequested, true);

    const resumed = await runHarnessCommand(
      { subcommand: 'resume', sessionId, maxIterations: 2, lifecycleHooks: false, json: true },
      {
        rootDir,
        io: silentIo,
        executeTurn: async () => ({
          outcome: 'success',
          summary: 'Completed after user handoff.',
          shouldStop: true,
          selfReport: { progressMade: true, summary: 'Completed after user handoff.' },
        }),
      },
    );
    assert.equal(resumed.exitCode, 0);
    assert.equal(resumed.status.status, 'done');
    assert.equal(resumed.status.pauseRequested, false);
    assert.equal(resumed.status.stopRequested, false);
  } finally {
    await rm(rootDir, { recursive: true, force: true });
  }
});
