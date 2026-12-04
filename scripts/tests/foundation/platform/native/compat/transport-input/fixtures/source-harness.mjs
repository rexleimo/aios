import assert from 'node:assert/strict';
import crypto from 'node:crypto';
import fs from 'node:fs/promises';
import os from 'node:os';
import path from 'node:path';
import { spawn, spawnSync } from 'node:child_process';
import { fileURLToPath } from 'node:url';

const fixtureDirectory = path.dirname(fileURLToPath(import.meta.url));
const ownedSources = ['main.go', 'console_posix.go', 'console_windows.go'].map(name => `cmd/aios-native/${name}`);
const digest = raw => crypto.createHash('sha256').update(raw).digest('hex');

async function readTree(directory, prefix = '') {
  const files = [];
  for (const entry of await fs.readdir(directory, { withFileTypes: true })) {
    const relative = path.posix.join(prefix, entry.name);
    if (entry.isDirectory()) files.push(...await readTree(path.join(directory, entry.name), relative));
    else if (entry.isFile()) files.push({ path: relative, bytes: await fs.readFile(path.join(directory, entry.name)) });
  }
  return files;
}

const terminalPath = 'cmd/aios-native/cli/terminal';

async function snapshotTerminalHelper(moduleRoot) {
  const directory = path.join(moduleRoot, terminalPath);
  let stat;
  try { stat = await fs.lstat(directory); }
  catch (error) { if (error.code === 'ENOENT') return { path: terminalPath, present: false, entries: [] }; throw error; }
  assert.ok(stat.isDirectory() && !stat.isSymbolicLink(), 'terminal helper must be a real directory');
  const entries = [];
  async function walk(parent, prefix = '') {
    const children = await fs.readdir(parent, { withFileTypes: true });
    for (const entry of children.sort((a, b) => a.name < b.name ? -1 : a.name > b.name ? 1 : 0)) {
      const relative = path.posix.join(prefix, entry.name), file = path.join(parent, entry.name);
      assert.ok(!entry.isSymbolicLink(), 'terminal helper symlink: ' + relative);
      if (entry.isDirectory()) { entries.push({ path: relative, type: 'directory' }); await walk(file, relative); }
      else { assert.ok(entry.isFile(), 'unsupported terminal helper entry: ' + relative); entries.push({ path: relative, type: 'file', sha256: digest(await fs.readFile(file)) }); }
    }
  }
  await walk(directory);
  return { path: terminalPath, present: true, entries };
}

export async function snapshotNativeModule(root, target) {
  const source = path.join(root, 'packages/aios-native');
  const terminalOwned = await snapshotTerminalHelper(source);
  const inputs = await readTree(source);
  for (const input of inputs) {
    const file = path.join(target, input.path);
    await fs.mkdir(path.dirname(file), { recursive: true });
    await fs.writeFile(file, input.bytes);
    assert.equal(digest(await fs.readFile(file)), digest(input.bytes), input.path);
  }
  if (terminalOwned.present) {
    await fs.mkdir(path.join(target, terminalPath), { recursive: true });
    for (const entry of terminalOwned.entries.filter(entry => entry.type === 'directory')) await fs.mkdir(path.join(target, terminalPath, entry.path), { recursive: true });
  }
  assert.deepEqual(await snapshotTerminalHelper(target), terminalOwned, 'copied terminal helper inventory drift');
  assert.deepEqual(await snapshotTerminalHelper(source), terminalOwned, 'source terminal helper inventory drift during snapshot');
  const bindings = inputs.map(input => ({ path: input.path, sha256: digest(input.bytes) }));
  const owned = bindings.filter(input => ownedSources.includes(input.path) || ['go.mod', 'go.sum'].includes(input.path));
  assert.equal(owned.length, 5);
  for (const input of owned) assert.equal(digest(await fs.readFile(path.join(source, input.path))), input.sha256, `source drift: ${input.path}`);
  return { files: bindings, owned, terminalOwned, manifestSha256: digest(JSON.stringify(bindings)) };
}

function run(command, args, options) {
  return new Promise((resolve, reject) => {
    const began = Date.now();
    const child = spawn(command, args, { ...options, detached: process.platform !== 'win32', windowsHide: true, stdio: ['ignore', 'pipe', 'pipe'] });
    let stdout = '', stderr = '';
    let timedOut = false;
    const timer = setTimeout(() => {
      timedOut = true;
      if (process.platform === 'win32') spawnSync('taskkill', ['/PID', String(child.pid), '/T', '/F'], { windowsHide: true, timeout: 5000 });
      else { try { process.kill(-child.pid, 'SIGKILL'); } catch (error) { if (error.code !== 'ESRCH') stderr += error.message; } }
    }, args[0] === 'version' ? 10_000 : 120_000);
    child.stdout.on('data', raw => { stdout += raw; });
    child.stderr.on('data', raw => { stderr += raw; });
    child.once('error', error => { clearTimeout(timer); reject(error); });
    child.once('close', (exitCode, signal) => { clearTimeout(timer); resolve({ command: [command, ...args], exitCode, signal, timedOut, stdout, stderr, durationMs: Date.now() - began }); });
  });
}

export async function runSourceTests(root) {
  const temporaryRoot = process.platform === 'win32' ? path.join(os.tmpdir(), 'opencode') : os.tmpdir();
  await fs.mkdir(temporaryRoot, { recursive: true });
  const sandbox = await fs.mkdtemp(path.join(temporaryRoot, 'aios-transport-input-'));
  const owner = crypto.randomBytes(12).toString('hex');
  await fs.writeFile(path.join(sandbox, '.owner.json'), JSON.stringify({ owner, sandbox }));
  const report = { scope: 'Byte-identical actual ROOT command package/module in owned Temp; no implementation substitution', platform: process.platform, node: process.versions, records: [] };
  const artifactDirectory = process.env.AIOS_TRANSPORT_INPUT_EVIDENCE_DIR;
  const runId = new Date().toISOString().replace(/[-:.]/g, '') + '-' + owner.slice(0, 8);
  try {
    const moduleRoot = path.join(sandbox, 'native');
    report.source = await snapshotNativeModule(root, moduleRoot);
    report.testFixtures = [];
    for (const file of (await fs.readdir(fixtureDirectory)).filter(name => name.endsWith('_test.go'))) {
      const bytes = await fs.readFile(path.join(fixtureDirectory, file));
      const target = path.join(moduleRoot, 'cmd/aios-native', `transport_input_${file}`);
      await fs.writeFile(target, bytes);
      report.testFixtures.push({ path: file, sha256: digest(bytes) });
    }
    const temporary = path.join(sandbox, 'tmp');
    await fs.mkdir(temporary);
    const env = { ...process.env, GOTOOLCHAIN: 'local', GOENV: 'off', GOWORK: 'off', GOFLAGS: '', GOEXPERIMENT: '', CGO_ENABLED: '0', GOMAXPROCS: '4', GOCACHE: process.env.GOCACHE || path.join(sandbox, 'go-build'), GOPROXY: 'off', GOSUMDB: 'off', TMPDIR: temporary, TEMP: temporary, TMP: temporary };
    const go = process.env.AIOS_TRANSPORT_INPUT_GO || 'go';
    for (const args of [['version'], ['vet', './cmd/aios-native'], ['test', '-mod=readonly', '-json', '-count=1', '-timeout=30s', '-run=^Test(Lazy|Owned|Pipe|Regular|CloseBefore|Standalone|Windows)', './cmd/aios-native']]) {
      const record = await run(go, args, { cwd: moduleRoot, env });
      report.records.push(record);
      assert.equal(record.timedOut, false, `${record.command.join(' ')} timed out after ${record.durationMs} ms\n${record.stderr}`);
      assert.equal(record.exitCode, 0, `${record.command.join(' ')}\n${record.stdout}\n${record.stderr}`);
    }
    assert.match(report.records[0].stdout, /^go version go1\.(2[5-9]|[3-9]\d)\.\d+ /u);
    const events = report.records.at(-1).stdout.split(/\r?\n/u).filter(Boolean).map(line => JSON.parse(line));
    const names = events.filter(event => event.Action === 'run' && event.Test).map(event => event.Test);
    report.outcomes = names.filter(name => !names.some(other => other.startsWith(name + '/'))).map(name => ({ name, action: events.filter(event => event.Test === name && ['pass', 'fail', 'skip'].includes(event.Action)).at(-1)?.Action || 'missing' }));
    const core = report.outcomes.filter(item => /^Test(Lazy|Owned|Pipe|Regular|CloseBefore)/u.test(item.name));
    report.counts = { leaves: report.outcomes.length, passed: report.outcomes.filter(item => item.action === 'pass').length, failed: report.outcomes.filter(item => item.action === 'fail').length, skipped: report.outcomes.filter(item => item.action === 'skip').length, missing: report.outcomes.filter(item => item.action === 'missing').length, constructorLeaves: core.length };
    assert.equal(report.counts.failed + report.counts.skipped + report.counts.missing, 0);
    if (process.platform === 'linux') assert.equal(core.length, 22);
    for (const input of report.source.owned) assert.equal(digest(await fs.readFile(path.join(root, 'packages/aios-native', input.path))), input.sha256, `source drift after tests: ${input.path}`);
    assert.deepEqual(await snapshotTerminalHelper(path.join(root, 'packages/aios-native')), report.source.terminalOwned, 'terminal helper inventory drift after tests');
    report.status = 'PASS';
  } catch (error) {
    report.status = 'FAIL';
    report.error = error.message;
    throw error;
  } finally {
    const actual = JSON.parse(await fs.readFile(path.join(sandbox, '.owner.json'), 'utf8'));
    assert.equal(actual.owner, owner);
    assert.equal(actual.sandbox, sandbox);
    await fs.rm(sandbox, { recursive: true });
    report.cleanup = { status: 'PASS', ownedSandboxRemoved: sandbox };
    if (artifactDirectory) {
      await fs.mkdir(artifactDirectory, { recursive: true });
      const file = path.join(artifactDirectory, `transport-input-${process.platform}-${runId}.json`);
      await fs.writeFile(file, JSON.stringify(report, null, 2) + '\n');
      report.resultRef = file;
    }
  }
  return report;
}
