import assert from 'node:assert/strict';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { spawnSync } from 'node:child_process';
import test from 'node:test';
import { parse } from 'yaml';

const root = process.cwd();
const workflow = parse(fs.readFileSync('.github/workflows/windows-shell-smoke.yml', 'utf8'));
const publication = workflow.jobs['windows-publication'];
const step = name => publication.steps.find(row => row.name === name).run;
const run = (command, args, cwd, env = {}, timeout = 15000) => {
  const childEnv = { ...process.env, ...env };
  // The standalone workflow gate is not a nested node:test worker.
  delete childEnv.NODE_TEST_CONTEXT;
  return spawnSync(command, args, { cwd, env: childEnv, encoding: 'utf8', windowsHide: true, timeout });
};
const pwsh = (script, cwd, env) => run(process.platform === 'win32' ? 'powershell.exe' : 'pwsh', ['-NoProfile', '-EncodedCommand', Buffer.from(script, 'utf16le').toString('base64')], cwd, env);
function temp(t) {
  const directory = fs.mkdtempSync(path.join(os.tmpdir(), 'aios-winpub-repair-'));
  t.after(() => fs.rmSync(directory, { recursive: true, force: true }));
  return directory;
}

// Exact independent-review scenario: real local Git, actual workflow scripts,
// simulated GH protocol. The fault occurs inside create, after workflow fetch.
function publicationFixture(t, mode = 'happy', mutateSource = () => {}) {
  const directory = temp(t);
  const git = args => {
    const result = run('git', args, directory); assert.equal(result.status, 0, result.stderr);
    return result.stdout.trim();
  };
  git(['init', '-q']); git(['config', 'user.name', 'Independent review fixture']); git(['config', 'user.email', 'review@example.invalid']);
  fs.writeFileSync(path.join(directory, 'VERSION'), '1.2.3\n');
  fs.writeFileSync(path.join(directory, 'CHANGELOG.md'), '## [1.2.3] - 2026-11-30\n');
  git(['add', '.']); git(['commit', '-qm', 'Source A']); const sourceA = git(['rev-parse', 'HEAD']);
  git(mode === 'annotated' ? ['tag', '-a', 'windows-v1.2.3', '-m', 'Fixture release'] : ['tag', 'windows-v1.2.3']);
  git(['remote', 'add', 'origin', '.']);
  git(['commit', '--allow-empty', '-qm', 'Source B']); const sourceB = git(['rev-parse', 'HEAD']);
  git(['switch', '--detach', sourceA]);
  const release = path.join(directory, 'dist/release'); fs.mkdirSync(release, { recursive: true });
  const names = ['aios.tar.gz', 'aios.zip', 'aios-install.sh', 'aios-install.ps1', 'SOURCE.json', 'SHA256SUMS'];
  const source = { commit: sourceA, tag: 'windows-v1.2.3', requiredTargets: ['win32-x64'] }; mutateSource(source);
  for (const name of names) fs.writeFileSync(path.join(release, name), name === 'SOURCE.json' ? JSON.stringify(source) : 'fixture ' + name);
  const before = names.map(name => fs.readFileSync(path.join(release, name)));
  const runtime = path.join(directory, 'runner-temp'); fs.mkdirSync(runtime);
  const calls = path.join(directory, 'calls.jsonl');
  const env = { GITHUB_REF_NAME: 'windows-v1.2.3', GITHUB_SHA: sourceA, WINDOWS_VERSION: '1.2.3', GITHUB_ENV: path.join(directory, 'github-env'), GH_REPO: 'fixture/public', GH_TOKEN: '', RUNNER_TEMP: runtime, REVIEW_NEW_SHA: sourceB, REVIEW_CALLS: calls, REVIEW_MODE: mode };
  const prelude = `
function gh {
  $call=@($args)
  ConvertTo-Json -Compress -InputObject $call | Add-Content $env:REVIEW_CALLS
  if ($call[0] -eq 'api' -and $call -contains '--include') { $global:LASTEXITCODE=1; return 'HTTP/2.0 404 Not Found' }
  if ($call[0] -eq 'release' -and $call[1] -eq 'create') {
    if ($env:REVIEW_MODE -eq 'race') { git tag -f $env:GITHUB_REF_NAME $env:REVIEW_NEW_SHA | Out-Null; if($LASTEXITCODE){throw 'fixture move failed'} }
    if ($env:REVIEW_MODE -eq 'deleted-tag') { git tag -d $env:GITHUB_REF_NAME | Out-Null; if($LASTEXITCODE){throw 'fixture delete failed'} }
    if ($env:REVIEW_MODE -eq 'remote-unavailable') { git remote remove origin; if($LASTEXITCODE){throw 'fixture remote removal failed'} }
    $global:LASTEXITCODE=0; return 'https://example.invalid/fixture/release'
  }
  if ($call[0] -eq 'api') { $global:LASTEXITCODE=0; return '{"draft":false,"prerelease":true,"tag_name":"windows-v1.2.3"}' }
  if ($call[0] -eq 'release' -and $call[1] -eq 'download') {
    $destination=$call[[array]::IndexOf($call,'--dir')+1]
    Copy-Item dist/release/* $destination
    if($env:REVIEW_MODE -eq 'corrupt'){Add-Content (Join-Path $destination 'aios.zip') 'corrupt'}
    $global:LASTEXITCODE=0; return
  }
  throw 'unexpected simulated GH call'
}
`;
  const bound = pwsh(step('Bind Windows release source'), directory, env); assert.equal(bound.status, 0, bound.stderr);
  const result = pwsh(prelude + '\n' + step('Publish new immutable Windows prerelease') + '\n' + step('Read back published assets'), directory, env);
  for (const [index, name] of names.entries()) assert.deepEqual(fs.readFileSync(path.join(release, name)), before[index], 'release assets preserved');
  const ghCalls = fs.readFileSync(calls, 'utf8').trim().split(/\r?\n/).map(line => JSON.parse(line.replace(/^\uFEFF/, '')));
  for (const call of ghCalls) if (call[0] === 'release') assert.ok(['create', 'download'].includes(call[1]), 'no edit/delete/clobber');
  assert.deepEqual(fs.readdirSync(runtime), []);
  const tag = run('git', ['rev-parse', '--verify', 'refs/tags/windows-v1.2.3^{commit}'], directory);
  return { result, tag: tag.status === 0 ? tag.stdout.trim() : null, sourceA, sourceB };
}

test('WINPUB-SPEC-01: post-fetch real tag movement fails final readback without rewriting assets/tag', t => {
  const { result, tag, sourceB } = publicationFixture(t, 'race');
  assert.notEqual(result.status, 0, 'moved tag must not qualify with successful asset readback');
  assert.match(result.stderr, /Final remote tag.*mismatch/i);
  assert.equal(tag, sourceB, 'qualification failure must preserve external tag movement');
});

for (const mode of ['happy', 'annotated']) test('final readback accepts unchanged real ' + mode + ' tag and matching SOURCE', t => {
  const { result, tag, sourceA } = publicationFixture(t, mode);
  assert.equal(result.status, 0, result.stderr); assert.equal(tag, sourceA);
});

for (const mode of ['deleted-tag', 'remote-unavailable']) test('final readback fails closed on ' + mode + ' after create', t => {
  const { result, tag, sourceA } = publicationFixture(t, mode);
  assert.notEqual(result.status, 0); assert.match(result.stderr, /Cannot verify final remote tag/);
  assert.equal(tag, mode === 'deleted-tag' ? null : sourceA, 'failure does not recreate or modify tag');
});

for (const [label, mutate] of [
  ['SOURCE commit', source => { source.commit = '0'.repeat(40); }],
  ['SOURCE tag', source => { source.tag = 'windows-v9.9.9'; }],
]) test('final readback rejects ' + label + ' mismatch even when downloaded bytes match', t => {
  const { result } = publicationFixture(t, 'happy', mutate);
  assert.notEqual(result.status, 0); assert.match(result.stderr, /SOURCE.*mismatch/i);
});

function browserGate() {
  const steps = workflow.jobs['windows-release-quality'].steps;
  const index = steps.findIndex(row => row.name === 'Install and verify required Chromium');
  assert.ok(index >= 0, 'verified Chromium prerequisite gate missing');
  assert.ok(index < steps.findIndex(row => row.name === 'Full release preflight'), 'Chromium must precede original preflight consumers');
  for (const consumer of ['Validate and build Windows native target', 'Verify Windows publication contracts']) {
    assert.ok(index < steps.findIndex(row => row.name === consumer), 'Chromium must precede browser consumer: ' + consumer);
  }
  assert.equal(steps[index]['working-directory'], 'mcp-server');
  const source = steps[index].run.match(/node --input-type=module <<'NODE'\r?\n([\s\S]*?)\r?\nNODE/);
  assert.ok(source, 'executable browser qualification gate missing');
  return source[1];
}

test('WINPUB-SPEC-02: empty browser cache is a failing prerequisite, not skip-green', t => {
  const missing = path.join(temp(t), 'absent-browser-cache');
  const result = run(process.execPath, ['--input-type=module', '-e', browserGate()], path.join(root, 'mcp-server'), { PLAYWRIGHT_BROWSERS_PATH: missing }, 45000);
  assert.notEqual(result.status, 0); assert.match(result.stderr, /Required Chromium executable missing/);
});

test('verified Chromium launches/closes and all original browser assertions execute with typed zero-skip evidence', t => {
  // CI installs the exact Playwright browser revision this gate requires.
  // A local machine usually has a different revision, so report the skip
  // explicitly instead of pinning an obsolete revision number here.
  const result = run(process.execPath, ['--input-type=module', '-e', browserGate()], path.join(root, 'mcp-server'), {}, 60000);
  if (/Required Chromium executable missing/u.test(result.stderr || '')) {
    t.skip('Playwright Chromium for this mcp-server revision is not installed locally; CI installs it before this gate');
    return;
  }
  assert.equal(result.status, 0, result.stderr || result.stdout);
  const report = JSON.parse(result.stdout.trim().split(/\r?\n/).at(-1));
  assert.equal(report.event, 'windows-browser-qualified');
  assert.ok(report.counts.tests > 0, 'every declared browser assertion must execute');
  assert.equal(report.counts.passed, report.counts.tests);
  assert.equal(report.counts.failed, 0); assert.equal(report.counts.skipped, 0);
});
