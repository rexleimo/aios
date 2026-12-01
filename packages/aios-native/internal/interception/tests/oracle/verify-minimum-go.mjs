// Compatibility check only; production interception is entirely native Go.
import { spawnSync } from 'node:child_process';
import { cp, mkdtemp, rm, readFile } from 'node:fs/promises';
import os from 'node:os';
import path from 'node:path';
import { fileURLToPath } from 'node:url';
import { loadProjectConfig, runStandards } from '../../../../../../rex-harness/src/index.mjs';
import { parseVerdictText, validateVerdictCompleteness } from '../../../../../../scripts/lib/tooling/skills/verdict-schema.mjs';

const repo = fileURLToPath(new URL('../../../../../../', import.meta.url));
const moduleRoot = path.join(repo, 'packages/aios-native');
const minimum = /^go (\d+\.\d+\.\d+)$/mu.exec(await readFile(path.join(moduleRoot, 'go.mod'), 'utf8'))?.[1];
if (!minimum) throw new Error('Native go.mod must declare its minimum Go version');
const env = { ...process.env, GOTOOLCHAIN: `go${minimum}` };
if (process.argv.includes('--verdict-only')) {
  const text = await readFile(path.join(repo, '.aios/planning/go-native/interception-core-evidence.md'), 'utf8');
  const verdict = validateVerdictCompleteness(parseVerdictText(text));
  console.log(JSON.stringify({ verdict }));
  process.exit(verdict.approved ? 0 : 1);
}

for (const args of [['version'], ['test', '-json', '-count=1', './internal/interception/...']]) {
  const result = spawnSync('go', args, { cwd: moduleRoot, env, encoding: 'utf8', windowsHide: true, timeout: 120000, maxBuffer: 64 * 1024 * 1024 });
  if (result.error) throw result.error;
  if (result.status !== 0) {
    process.stdout.write(result.stdout ?? ''); process.stderr.write(result.stderr ?? '');
    process.exit(result.status ?? 1);
  }
  if (args[0] === 'version') { process.stdout.write(result.stdout); continue; }
  const events = result.stdout.trim().split(/\r?\n/).map(line => JSON.parse(line));
  const tests = events.filter(e => e.Action === 'pass' && e.Test);
  const cases = events.filter(e => e.Output?.includes('public oracle')).map(e => Number(e.Output.match(/: (\d+) cases/)?.[1] ?? 0));
  console.log(JSON.stringify({ goTests: tests.length, topLevelTests: tests.filter(e => !e.Test.includes('/')).length,
    publicOracleCases: cases.reduce((a, b) => a + b, 0), node: spawnSync('node', ['--version'], { encoding: 'utf8' }).stdout.trim(),
    packages: events.filter(e => !e.Test && ['pass', 'skip'].includes(e.Action)).map(e => ({ package: e.Package, action: e.Action, elapsed: e.Elapsed })) }));
}

// The product checks tracked files. Build a disposable tracked snapshot, then
// invoke its public engine with the repository's real config and Go extensions.
// This adapter supplies files; every budget judgment remains in rex-harness.
const temporaryRoot = process.platform === 'win32' ? path.join(os.tmpdir(), 'opencode') : os.tmpdir();
const snapshot = await mkdtemp(path.join(temporaryRoot, 'aios-interception-standards-'));
try {
  await cp(fileURLToPath(new URL('../../', import.meta.url)), snapshot, { recursive: true });
  for (const args of [['init', '--quiet'], ['add', '--all']]) {
    const result = spawnSync('git', args, { cwd: snapshot, encoding: 'utf8', windowsHide: true, timeout: 20000 });
    if (result.status !== 0) throw new Error(result.stderr || `git ${args[0]} failed`);
  }
  for (const rule of ['directoryEntries', 'fileLines']) {
    const result = await runStandards({ rootDir: snapshot, rule, config: loadProjectConfig({ rootDir: repo }), extensions: ['.go', '.mjs'], json: true });
    if (result.exitCode !== 0) process.exitCode = result.exitCode;
  }
} finally {
  await rm(snapshot, { recursive: true, force: true });
}
