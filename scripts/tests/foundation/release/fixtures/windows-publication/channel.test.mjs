import assert from 'node:assert/strict';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { spawnSync } from 'node:child_process';
import test from 'node:test';
import { parse } from 'yaml';

const workflow = parse(fs.readFileSync('.github/workflows/windows-shell-smoke.yml', 'utf8'));
const job = workflow.jobs['windows-publication'];
const run = (command, args, cwd, env = {}) => spawnSync(command, args, {
  cwd, env: { ...process.env, ...env }, encoding: 'utf8', windowsHide: true, timeout: 15000,
});

test('Windows channel uses existing workflow without changing main smoke or stable triggers', () => {
  assert.deepEqual(workflow.on.push.branches, ['main']);
  assert.deepEqual(workflow.on.push.tags, ['windows-v*']);
  assert.ok(job, 'Windows publication job missing');
  assert.deepEqual(job.needs, ['windows-release-quality', 'windows-shell-smoke']);
  assert.equal(job.permissions.contents, 'write');
  assert.equal(job['runs-on'], 'windows-2022');
  assert.match(job.if, /startsWith\(github.ref, 'refs\/tags\/windows-v'\)/);
  const stable = parse(fs.readFileSync('.github/workflows/release.yml', 'utf8'));
  const desktop = parse(fs.readFileSync('.github/workflows/desktop-release.yml', 'utf8'));
  assert.deepEqual(stable.on.push.tags, ['v*']);
  assert.deepEqual(desktop.on.push.tags, ['desktop-v*']);
  assert.equal(fs.readdirSync('.github/workflows').length, 8);
});

function scenario(t, { tag = 'windows-v8.2.1', version = '8.2.1', changelog = true } = {}) {
  const cwd = fs.mkdtempSync(path.join(os.tmpdir(), 'aios-windows-channel-'));
  t.after(() => fs.rmSync(cwd, { recursive: true, force: true }));
  for (const args of [['init', '-q'], ['config', 'user.name', 'Release fixture'], ['config', 'user.email', 'fixture@example.invalid']]) {
    assert.equal(run('git', args, cwd).status, 0);
  }
  fs.writeFileSync(path.join(cwd, 'VERSION'), version + '\n');
  fs.writeFileSync(path.join(cwd, 'CHANGELOG.md'), changelog ? `## [${version}] - 2026-11-30\n` : '# Unreleased\n');
  assert.equal(run('git', ['add', '.'], cwd).status, 0);
  assert.equal(run('git', ['commit', '-qm', 'fixture'], cwd).status, 0);
  assert.equal(run('git', ['tag', tag], cwd).status, 0);
  const sha = run('git', ['rev-parse', 'HEAD'], cwd).stdout.trim();
  return { cwd, env: { GITHUB_REF_NAME: tag, GITHUB_SHA: sha, GITHUB_ENV: path.join(cwd, 'github-env') } };
}

function bind({ cwd, env }) {
  const step = job?.steps.find(step => step.name === 'Bind Windows release source');
  assert.ok(step, 'Windows release source gate missing');
  const script = Buffer.from("$ErrorActionPreference='Stop'\n" + step.run, 'utf16le').toString('base64');
  return run(process.platform === 'win32' ? 'powershell.exe' : 'pwsh', ['-NoProfile', '-EncodedCommand', script], cwd, env);
}

test('Windows channel binds exact existing tag and VERSION', t => {
  const fixture = scenario(t);
  const result = bind(fixture);
  assert.equal(result.status, 0, result.stderr);
  assert.match(fs.readFileSync(fixture.env.GITHUB_ENV, 'utf8'), /WINDOWS_VERSION=8\.2\.1/);
});

for (const [label, options, mutate, error] of [
  ['stable tag', { tag: 'v8.2.1' }, null, /Windows tag must match/],
  ['wrong version', { version: '8.2.0' }, null, /VERSION mismatch/],
  ['missing changelog', { changelog: false }, null, /changelog missing/],
  ['wrong event SHA', {}, fixture => { fixture.env.GITHUB_SHA = '0'.repeat(40); }, /source commit mismatch/],
  ['missing remote-trigger tag', {}, fixture => { run('git', ['tag', '-d', fixture.env.GITHUB_REF_NAME], fixture.cwd); }, /tag.*commit|resolve/i],
]) {
  test('Windows channel refuses ' + label, t => {
    const fixture = scenario(t, options); mutate?.(fixture);
    const result = bind(fixture);
    assert.notEqual(result.status, 0);
    assert.match(result.stderr, error);
    assert.equal(fs.existsSync(fixture.env.GITHUB_ENV), false);
  });
}
