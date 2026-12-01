import assert from 'node:assert/strict';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { spawnSync } from 'node:child_process';
import test from 'node:test';
import { parse } from 'yaml';

const workflow = parse(fs.readFileSync('.github/workflows/windows-shell-smoke.yml', 'utf8'));
const job = workflow.jobs['windows-publication'];
const step = job.steps.find(step => step.name === 'Publish new immutable Windows prerelease');
const command = (args, cwd) => spawnSync('git', args, { cwd, encoding: 'utf8', windowsHide: true, timeout: 10000 });

test('Windows publication retains full release owners and success-only job dependencies', () => {
  const quality = workflow.jobs['windows-release-quality'];
  const scripts = quality.steps.map(step => step.run || '').join('\n');
  for (const owner of ['build.mjs --check', 'scripts/run-test-suite.mjs native-runtime', 'scripts/release-preflight.sh', 'npm run test:rl', 'npm run test:unit']) assert.ok(scripts.includes(owner), owner);
  assert.ok(quality.steps.every(step => !step['continue-on-error']));
  assert.ok(job.steps.every(step => !step['continue-on-error']));
  assert.equal(job.if, "startsWith(github.ref, 'refs/tags/windows-v')");
  assert.equal(step.env.GH_TOKEN, '${{ secrets.GITHUB_TOKEN }}');
});

function scenario(t, mode) {
  const cwd = fs.mkdtempSync(path.join(os.tmpdir(), 'aios-windows-publish-'));
  t.after(() => fs.rmSync(cwd, { recursive: true, force: true }));
  for (const args of [['init', '-q'], ['-c', 'user.name=Fixture', '-c', 'user.email=fixture@example.invalid', 'commit', '--allow-empty', '-qm', 'fixture'], ['tag', 'windows-v1.2.3'], ['remote', 'add', 'origin', '.']]) assert.equal(command(args, cwd).status, 0);
  const sha = command(['rev-parse', 'HEAD'], cwd).stdout.trim();
  const env = { ...process.env, GITHUB_REF_NAME: 'windows-v1.2.3', GITHUB_SHA: mode === 'moved-tag' ? '0'.repeat(40) : sha, WINDOWS_VERSION: '1.2.3', GH_REPO: 'fixture/public', GH_TOKEN: '', FIXTURE_GH_MODE: mode, FIXTURE_GH_CALLS: path.join(cwd, 'gh-calls.jsonl') };
  // Simulated GitHub protocol responses; real local Git fetch/tag verification.
  // No external request or publication is performed by this test.
  const fixture = `
function gh {
  $call = @($args)
  ConvertTo-Json -Compress -InputObject $call | Add-Content $env:FIXTURE_GH_CALLS
  if ($call[0] -eq 'api') {
    if ($env:FIXTURE_GH_MODE -eq 'existing') { $global:LASTEXITCODE=0; return 'HTTP/2.0 200 OK' }
    $global:LASTEXITCODE=1
    if ($env:FIXTURE_GH_MODE -eq 'api-error') { return 'HTTP/2.0 503 Service Unavailable' }
    return 'HTTP/2.0 404 Not Found'
  }
  $global:LASTEXITCODE=0
}
`;
  const encoded = Buffer.from(fixture + '\n' + step.run, 'utf16le').toString('base64');
  const result = spawnSync(process.platform === 'win32' ? 'powershell.exe' : 'pwsh', ['-NoProfile', '-EncodedCommand', encoded], { cwd, env, encoding: 'utf8', windowsHide: true, timeout: 20000 });
  const calls = fs.readFileSync(env.FIXTURE_GH_CALLS, 'utf8').trim().split(/\r?\n/).map(line => JSON.parse(line.replace(/^\uFEFF/, '')));
  return { result, calls };
}

test('new Windows publication creates prerelease once, verifies tag and never changes latest', t => {
  const { result, calls } = scenario(t, 'absent');
  assert.equal(result.status, 0, result.stderr);
  const create = calls.find(call => call[0] === 'release');
  assert.deepEqual(create.slice(0, 3), ['release', 'create', 'windows-v1.2.3']);
  for (const option of ['--verify-tag', '--prerelease', '--latest=false']) assert.ok(create.includes(option));
  assert.ok(create.includes('dist/release/aios.zip'));
  assert.ok(create.includes('dist/release/SHA256SUMS'));
  assert.equal(calls.length, 2);
});

for (const [mode, error] of [['existing', /release already exists/], ['api-error', /Cannot prove release absence/], ['moved-tag', /Remote tag moved/]]) {
  test('publication refuses ' + mode + ' without creating or changing release', t => {
    const { result, calls } = scenario(t, mode);
    assert.notEqual(result.status, 0);
    assert.match(result.stderr, error);
    assert.equal(calls.length, 1);
    assert.equal(calls[0][0], 'api');
  });
}
