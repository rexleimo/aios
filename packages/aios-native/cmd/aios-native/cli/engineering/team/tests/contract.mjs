import assert from 'node:assert/strict';

export const TASK = 'team-native-public-fixture';
export const options = Object.freeze({ taskTitle: TASK, dryRun: true, json: true });
export const nativeArgs = Object.freeze(['cli', 'work', '--task', TASK, '--dry-run', '--json']);
export const missingDiagnostic = 'Native CLI command not implemented: work';

export function projection(report) {
  assert(report && typeof report === 'object' && !Array.isArray(report), 'public JSON report required');
  assert.equal(Object.hasOwn(report, 'schemaVersion'), false, 'legacy public report has no SDK envelope field');
  assert.equal(report.taskTitle, TASK);
  assert.equal(report.blueprint, 'feature');
  assert.equal(report.dispatchPlan?.mode, 'local');
  assert.equal(report.dispatchRun?.mode, 'dry-run');
  assert(Array.isArray(report.dispatchPlan?.jobs) && report.dispatchPlan.jobs.length > 0);
  assert(Array.isArray(report.dispatchRun?.jobRuns));
  assert(report.dispatchPlan.jobs.every((j) => report.dispatchRun.jobRuns.some((r) => r.jobId === j.jobId)), 'all dry-run jobs observable');
  return {
    schemaVersionPresent: Object.hasOwn(report, 'schemaVersion'), taskTitle: report.taskTitle, blueprint: report.blueprint,
    mode: report.dispatchRun.mode, runtime: report.dispatchRun.runtime?.id || null,
    jobs: report.dispatchPlan.jobs.map((j) => ({ jobId: j.jobId, jobType: j.jobType, dependsOn: j.dependsOn })),
    results: report.dispatchRun.jobRuns.map((j) => ({ jobId: j.jobId, status: j.status, outputType: j.output?.outputType })),
    ok: report.dispatchRun.ok,
  };
}

export function classify(run, expectedProjection, guardOK) {
  if (!guardOK || run.error || run.timedOut || run.signal || run.assistedCleanup
    || !run.exited || !run.closed || !run.stdoutEOF || !run.stderrEOF || run.cleanupUncertain) {
    return { code: 2, reason: 'infrastructure-or-unproved-owned-join' };
  }
  if (run.exitCode === 1 && run.stdout === '' && run.stderr.trim() === missingDiagnostic) {
    return { code: 1, reason: 'public-work-command-not-implemented' };
  }
  if (run.exitCode !== 0) return { code: 2, reason: 'nonattributable-native-failure' };
  try {
    const report = JSON.parse(run.stdout);
    const actual = projection(report);
    assert.deepEqual(actual, expectedProjection);
    assert.equal(run.stderr, '');
    return { code: 0, reason: 'fixed-public-work-dry-run-contract-observed', actual };
  } catch (error) {
    return { code: 1, reason: 'public-work-positive-contract-mismatch', diagnostic: error.message };
  }
}
