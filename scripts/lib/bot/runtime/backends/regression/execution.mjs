import { nowIso } from '../../../store.mjs';
import { desktopGuard, waitForAdmission, runSuite } from './process.mjs';
import { isRegression, regressionSpec } from './spec.mjs';
import { trackProgress } from './progress.mjs';

export async function executeRegression(store, task, context) {
  const { check } = task;
  const run = check.regression;
  const timeout = AbortSignal.timeout(60 * 60 * 1000);
  const signal = context.signal ? AbortSignal.any([context.signal, timeout]) : timeout;
  let code = null;
  let ok = false;
  let error = '';
  let lastWrite = 0;
  function update(force = false) {
    task.updatedAt = nowIso();
    if (force || Date.now() - lastWrite >= 750) {
      lastWrite = Date.now();
      store.save();
    }
  }
  function log(message) {
    run.logs.push(nowIso().slice(11,19) + ' ' + message);
    if (run.logs.length > 1000) run.logs.shift();
    update();
  }
  delete task.pendingSummary;
  run.phase = 'waiting';
  try {
    const guard = context.guard === undefined ? desktopGuard() : context.guard;
    await waitForAdmission(guard, signal, () => {
      if (!run.logs.length) log('DevResourceGuard · waiting');
    });
    const spec = regressionSpec(context.projectDir);
    if (!isRegression(check.command) || spec.cwd !== check.cwd || spec.digest !== run.digest ||
      !task.threadId || task.workerId !== 'codex' || task.proposals?.length || task.actions?.length) {
      throw new Error('regression-input-changed');
    }
    const progress = trackProgress(run, spec.files, log);
    run.phase = 'running';
    run.startedAt = nowIso();
    log('node scripts/run-test-suite.mjs regression --desktop · files=' + run.total + ' · concurrency=' + run.concurrency);
    update(true);
    const result = await runSuite(spec.cwd, guard, signal, progress.consume);
    code = result.code;
    if (result.cleanup) log('temp_sandbox=' + result.cleanup);
    ok = code === 0 && !result.invalid && progress.verified() && !signal.aborted;
    if (!ok) error = code === 75 ? 'regression-guard' : code === 0 || result.invalid ? 'regression-incomplete' : 'regression-failed';
  } catch (err) {
    error = err.message === 'regression-input-changed' ? err.message : 'regression-unavailable';
  }
  const stopped = context.signal?.aborted;
  if (signal.aborted) error = stopped ? 'regression-stopped' : 'regression-timeout';
  run.active = [];
  run.phase = 'finished';
  check.status = stopped ? 'interrupted' : ok ? 'passed' : 'failed';
  task.status = stopped ? 'paused' : ok ? 'completed' : 'failed';
  task.error = error;
  task.updatedAt = check.finishedAt = nowIso();
  const summary = 'test:regression · ' + check.status + ' · ' + run.completed + '/' + run.total +
    ' files · ' + run.passed + ' passed · ' + run.failed + ' failed · ' + run.skipped + ' skipped · exit ' + (code ?? '—');
  run.logs.push(check.finishedAt.slice(11,19) + ' ' + summary);
  task.result = { summary, completedAt: check.finishedAt, turn: task.turn };
  check.outcome = { ok, status: code, stdout: summary, stderr: error };
  store.audit('command-finished', { taskId: task.id, checkId: check.id, status: check.status, code });
  store.save();
}
