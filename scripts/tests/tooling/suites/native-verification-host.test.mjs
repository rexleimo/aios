import assert from 'node:assert/strict';
import { test } from 'node:test';
import { spawn, spawnSync } from 'node:child_process';
import { mkdtempSync, readFileSync, existsSync, writeFileSync, rmSync, mkdirSync } from 'node:fs';
import { createHash } from 'node:crypto';
import path from 'node:path';
import os from 'node:os';
import { setTimeout as delay } from 'node:timers/promises';
import { fileURLToPath } from 'node:url';

const root = fileURLToPath(new URL('../../../../', import.meta.url));
const sha = (bytes) => createHash('sha256').update(bytes).digest('hex');

test('persistent verifier retains real child owners across authenticated requests', { timeout: 55000 }, async (t) => {
  const dir = mkdtempSync(path.join(os.tmpdir(), 'aios-verifier-contract-'));
  const binary = path.join(dir, process.platform === 'win32' ? 'verify-runner.exe' : 'verify-runner');
  let child;
  let closed;
  let endpoint;
  let token;
  let stderr = '';
  const launch = async (directory, ready) => {
    child = spawn(binary, ['--directory', directory, '--ready', ready], { cwd: directory, windowsHide: true, stdio: ['ignore', 'ignore', 'pipe'] });
    child.stderr.on('data', (b) => { stderr += b; });
    closed = new Promise((resolve) => child.once('close', (code, signal) => resolve({ code, signal })));
    const until = Date.now() + 5000;
    while (!existsSync(ready) && Date.now() < until && child.exitCode === null) await delay(10);
    assert.ok(existsSync(ready), `real host not ready: ${stderr}`);
    ({ endpoint, token } = JSON.parse(readFileSync(ready, 'utf8')));
  };
  const request = async (route, body, authorized = true) => {
    const response = await fetch(endpoint + route, {
      method: body === undefined ? 'GET' : 'POST',
      headers: { ...(authorized ? { Authorization: `Bearer ${token}` } : {}), 'Content-Type': 'application/json' },
      ...(body === undefined ? {} : { body: JSON.stringify(body) }),
      signal: AbortSignal.timeout(15000),
    });
    return { status: response.status, data: await response.json() };
  };
  const start = async (code, extra = {}) => {
    const r = await request('/start', { path: process.execPath, args: ['-e', code], cwd: dir, timeoutMs: 10000, ...extra });
    assert.equal(r.status, 202, JSON.stringify(r.data));
    return r.data.id;
  };
  const wait = async (id) => {
    const r = await request(`/wait?id=${id}`);
    assert.equal(r.status, 200, JSON.stringify(r.data));
    assert.equal(r.data.done, true, JSON.stringify(r.data));
    return r.data;
  };
  try {
    const build = spawnSync('go', ['build', '-o', binary, './cmd/verify-runner'], { cwd: `${root}/packages/aios-native`, encoding: 'utf8', windowsHide: true, timeout: 30000 });
    assert.equal(build.status, 0, `real verifier build failed: ${build.stderr || build.error}`);
    await launch(dir, path.join(dir, 'ready.json'));

    await t.test('unauthenticated request denied', async () => {
      assert.equal((await request('/start', {}, false)).status, 401);
    });
    if (process.platform === 'win32') {
      await t.test('Windows child shells retain executable extension resolution', async () => {
        const powershell = path.join(process.env.SystemRoot, 'System32/WindowsPowerShell/v1.0/powershell.exe');
        const id = await start('', { path: powershell, args: ['-NoProfile', '-Command', "$ErrorActionPreference='Stop';Get-Command node,git | Out-Null;[Console]::Write('resolved')"] });
        const r = await wait(id);
        assert.equal(r.termination.ChildExit, 0, readFileSync(r.stderr.path, 'utf8'));
        assert.equal(r.verification, 'passed');
        assert.equal(readFileSync(r.stdout.path, 'utf8'), 'resolved');
      });
    }
    await t.test('separate start/status/wait retain output and exact nonzero exit', async () => {
      const id = await start('process.stdout.write("owned-out");process.stderr.write("owned-err");process.exitCode=7');
      assert.equal((await request(`/status?id=${id}`)).data.id, id);
      const r = await wait(id);
      assert.equal(r.termination.ChildExit, 7);
      assert.equal(r.verification, 'failed');
      assert.equal(r.termination.State, 'exited-clean', JSON.stringify(r));
      assert.equal(r.termination.ReadersJoined, true);
      assert.equal(r.termination.InputJoined, true);
      assert.equal(r.termination.OwnedTreeGone, true);
      assert.equal(readFileSync(r.stdout.path, 'utf8'), 'owned-out');
      assert.equal(readFileSync(r.stderr.path, 'utf8'), 'owned-err');
      assert.equal(r.stdout.sha256, sha(readFileSync(r.stdout.path)));
      assert.equal(r.stderr.sha256, sha(readFileSync(r.stderr.path)));
      assert.deepEqual(JSON.parse(readFileSync(r.resultPath, 'utf8')), r);
    });
    await t.test('close-input joins a real streaming input source', async () => {
      const id = await start('process.stdin.resume();process.stdin.on("end",()=>process.stdout.write("eof"))', { openInput: true });
      assert.equal((await request(`/close-input?id=${id}`, {})).status, 200);
      const r = await wait(id);
      assert.equal(r.termination.ChildExit, 0);
      assert.equal(r.verification, 'passed');
      assert.equal(r.termination.InputJoined, true);
      assert.equal(readFileSync(r.stdout.path, 'utf8'), 'eof');
    });
    await t.test('cancellation joins the original owner', async () => {
      const id = await start('require("node:child_process").spawn(process.execPath,["-e","setInterval(()=>{},1000)"],{stdio:"ignore"});setInterval(()=>{},1000)');
      const cancel = await request(`/cancel?id=${id}`, {});
      assert.equal(cancel.status, 200);
      const r = await wait(id);
      assert.equal(r.termination.State, 'cancelled-clean', JSON.stringify(r));
      assert.equal(r.verification, 'cancelled');
      assert.equal(r.termination.OwnedTreeGone, true);
      assert.equal(r.termination.ReadersJoined, true);
      assert.equal(r.termination.InputJoined, true);
    });
    await t.test('source mismatch refused and later drift retained', async () => {
      const file = path.join(dir, 'source.txt');
      writeFileSync(file, 'before');
      const bad = await request('/start', { path: process.execPath, args: [], cwd: dir, timeoutMs: 10000, sources: [{ path: file, sha256: sha('wrong') }] });
      assert.equal(bad.status, 409);
      const id = await start('process.stdin.resume();process.stdin.on("end",()=>{})', { openInput: true, sources: [{ path: file, sha256: sha('before') }] });
      writeFileSync(file, 'after');
      await request(`/close-input?id=${id}`, {});
      const r = await wait(id);
      assert.equal(r.sourceDrift.length, 1);
      assert.equal(r.verification, 'source-drift');
    });
    await t.test('timeout remains distinct from a passing verification', async () => {
      const id = await start('setInterval(()=>{},1000)', { timeoutMs: 200 });
      const r = await wait(id);
      assert.equal(r.termination.State, 'timed-out-clean', JSON.stringify(r));
      assert.equal(r.termination.OwnedTreeGone, true);
      assert.equal(r.verification, 'timed-out');
    });
    const active = await start('setInterval(()=>{},1000)');
    await request('/shutdown', {});
    assert.deepEqual(await closed, { code: 0, signal: null }, stderr);
    const terminal = JSON.parse(readFileSync(path.join(dir, active, 'result.json'), 'utf8'));
    assert.equal(terminal.termination.State, 'cancelled-clean', JSON.stringify(terminal));
    assert.equal(terminal.termination.OwnedTreeGone, true);
    await t.test('shutdown propagates terminal evidence persistence failure after owner joins', async () => {
      const failureDir = path.join(dir, 'evidence-failure');
      mkdirSync(failureDir);
      await launch(failureDir, path.join(failureDir, 'ready.json'));
      const id = await start('process.stdin.resume()', { openInput: true });
      const conflict = path.join(failureDir, id, 'result.json');
      writeFileSync(conflict, 'preexisting-evidence', { flag: 'wx' });
      await request('/shutdown', {});
      assert.deepEqual(await closed, { code: 1, signal: null }, stderr);
      assert.match(stderr, /evidence persistence/);
      assert.ok(stderr.includes(id), 'structured failure must identify the affected run');
      assert.equal(readFileSync(conflict, 'utf8'), 'preexisting-evidence');
      assert.ok(existsSync(path.join(failureDir, id, 'stdout')));
      assert.ok(existsSync(path.join(failureDir, id, 'stderr')));
    });
  } finally {
    if (child && child.exitCode === null) {
      child.kill();
      await closed;
    }
    rmSync(dir, { recursive: true, force: true });
  }
});
