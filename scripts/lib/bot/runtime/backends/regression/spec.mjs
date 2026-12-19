import { createHash } from 'node:crypto';
import fs from 'node:fs';
import { safeFile } from '../../clients.mjs';

const preset = ['npm', 'run', 'test:regression'];
export const isRegression = cmd => Array.isArray(cmd) && cmd.length === preset.length &&
  preset.every((word, index) => cmd[index] === word);

export function regressionSpec(projectDir) {
  const cwd = fs.realpathSync(projectDir);
  const digest = createHash('sha256').update(cwd);
  function read(name) {
    const data = fs.readFileSync(safeFile(cwd, name));
    digest.update(JSON.stringify([name, data.length])).update(data);
    return data;
  }
  const pkg = JSON.parse(read('package.json'));
  const suite = JSON.parse(read('scripts/test-suites.json')).regression;
  if (pkg.name !== 'aios-scripts' || pkg.scripts?.['test:regression'] !== 'node scripts/run-test-suite.mjs regression'
    || !Array.isArray(suite?.files) || !suite.files.length || new Set(suite.files).size !== suite.files.length
    || !Number.isSafeInteger(suite.concurrency) || suite.concurrency < 1) throw new Error('unsupported-suite');
  if (!suite.files.every(f => typeof f === 'string' && /^scripts\/tests\/[\w/.-]+\.test\.mjs$/.test(f))) {
    throw new Error('invalid-suite');
  }
  for (const name of ['scripts/run-test-suite.mjs','scripts/lib/tooling/test-suite-runner.mjs',
    'scripts/lib/bot/runtime/backends/regression/reporter.mjs', ...suite.files]) {
    read(name);
  }
  return { cwd, files: suite.files, concurrency: Math.min(2, suite.concurrency), digest: digest.digest('hex') };
}

export function describeRegression(projectDir, task) {
  if (!projectDir || !task.threadId || task.workerId !== 'codex' || task.proposals?.length || task.actions?.length) {
    throw new Error('standalone-task-required');
  }
  const { cwd, files, digest, concurrency } = regressionSpec(projectDir);
  return { cwd, regression: { digest, concurrency, total: files.length, completed: 0, active: [],
    passed: 0, failed: 0, skipped: 0, cancelled: 0, todo: 0, logs: [], failures: [] } };
}
