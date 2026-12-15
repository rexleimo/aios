import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { spawnSync } from 'node:child_process';
import { fileURLToPath } from 'node:url';
import { tasks } from './cases.mjs';

const reporter = new URL('./test-events.mjs', import.meta.url);
const hidden = `
  import assert from 'node:assert/strict';
  const { targets, checks } = JSON.parse(process.argv[1]);
  const results = [];
  for (const [file, fn] of Object.entries(targets)) {
    const mod = await import('./' + file);
    for (const [input, expected] of checks) {
      const args = structuredClone(input);
      const call = () => mod[fn](...args);
      try {
        if (expected === 'RangeError') assert.throws(call, RangeError);
        else assert.deepStrictEqual(call(), expected);
        assert.deepStrictEqual(args, input);
        results.push(true);
      } catch { results.push(false); }
    }
  }
  process.stdout.write(JSON.stringify(results));
`;

export function sources(project) {
  const files = {};
  function collect(dir) {
    for (const item of fs.readdirSync(dir, { withFileTypes: true })) {
      const runtime = dir === project && item.name === '.rex-harness';
      if ((!runtime && item.name.startsWith('.')) || item.name === 'node_modules') continue;
      const file = path.join(dir, item.name);
      if (item.isDirectory()) collect(file);
      if (item.isFile() && ['.js', '.mjs', '.cjs'].includes(path.extname(file))) {
        files[path.relative(project, file)] = fs.readFileSync(file, 'utf8');
      }
    }
  }
  collect(project);
  return files;
}

// Use a new process for each implementation. The child sees only the copied JS files.
function execute(dir, args, extra = []) {
  const env = Object.fromEntries(['SystemRoot', 'WINDIR', 'PATH', 'Path', 'TEMP', 'TMP']
    .filter(k => process.env[k]).map(k => [k, process.env[k]]));
  const p = spawnSync(process.execPath, ['--permission', '--allow-fs-read=' + dir, ...extra, ...args],
    { cwd: dir, env, encoding: 'utf8', timeout: 8000, windowsHide: true });
  let data;
  try { data = JSON.parse(p.stdout); } catch { /* keep a missing report distinct from a test failure */ }
  return { status: p.status, data, error: p.error?.code ?? (data ? undefined : p.stderr?.slice(0, 240)) };
}

export function mutants(task) {
  return task.faults.map(([name, from, to]) => {
    if (task.reference.split(from).length !== 2) throw Error('Ambiguous fixture ' + name);
    return [name, task.reference.replace(from, to)];
  });
}

export function grade(name, project, { paths, tests = [] } = {}) {
  const task = tasks[name];
  const dir = fs.realpathSync.native(fs.mkdtempSync(path.join(os.tmpdir(), 'aios-probe-')));
  try {
    const files = sources(project);
    for (const [file, text] of Object.entries(files)) {
      if (paths && !paths.includes(file.split(path.sep).join('/'))) continue;
      const dest = path.join(dir, file);
      fs.mkdirSync(path.dirname(dest), { recursive: true });
      fs.writeFileSync(dest, text);
    }
    const entry = path.join(dir, task.entry);
    const write = text => fs.writeFileSync(entry, text);
    const check = (targets, checks) => {
      const run = execute(dir, ['--input-type=module', '-e', hidden, JSON.stringify({ targets, checks })]);
      const count = Object.keys(targets).length * checks.length;
      if (run.status === 0 && Array.isArray(run.data) && run.data.length === count) return run.data;
      return Array(count).fill(false);
    };
    const targets = tests.map(file => {
      if (!Object.hasOwn(files, path.normalize(file))) throw Error('Missing test source');
      return './' + file;
    });
    const test = () => execute(dir, ['--test', '--test-isolation=none', '--test-reporter=' + reporter.href,
      ...targets],
      ['--allow-fs-read=' + fileURLToPath(reporter)]);
    const checks = check({ [task.entry]: task.fn, ...task.adapters }, task.checks);
    const local = test();
    if (task.adapters) {
      write('export const shippingFee = () => 137;');
      checks.push(...check(task.adapters, [[[1, false], 137]]));
    }
    write(task.reference);
    const reference = test();
    const valid = run => run.status === 0 && run.data?.success && run.data.passed.length > 0;
    const eligible = Boolean(valid(local) && valid(reference));
    const caught = [], errors = [], witnesses = {};
    const passed = (run, t) => run.data.passed.some(v => v.file === t.file && v.line === t.line &&
      v.column === t.column && v.name === t.name);
    if (eligible) {
      for (const [id, faulty] of mutants(task)) {
        write(faulty);
        const run = test();
        const failed = run.data?.failed?.filter(t => passed(local, t) && passed(reference, t)) ?? [];
        if (run.status === 1 && run.data?.success === false && failed.length) {
          witnesses[id] = failed;
          caught.push(id);
        } else if (run.status !== 0 || !run.data?.success) errors.push(id);
      }
    }
    return { passed: checks.every(v => v === true), checks, eligible, caught, witnesses, errors,
      total: task.faults.length, local, reference };
  } finally {
    fs.rmSync(dir, { recursive: true, force: true });
  }
}
