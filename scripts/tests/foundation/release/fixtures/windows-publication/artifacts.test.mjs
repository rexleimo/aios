import assert from 'node:assert/strict';
import { spawnSync } from 'node:child_process';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import test from 'node:test';
import { parse } from 'yaml';
import { copyReleaseOwner, seedNativeArtifacts, sha256, writeFile } from '../native-distribution.mjs';

const workflow = parse(fs.readFileSync('.github/workflows/windows-shell-smoke.yml', 'utf8'));
const run = (command, args, cwd, env = {}, timeout = 20000) => spawnSync(command, args, {
  cwd, env: { ...process.env, ...env }, encoding: 'utf8', windowsHide: true, timeout,
});
const temp = t => {
  const root = fs.mkdtempSync(path.join(os.tmpdir(), 'aios-windows-assets-'));
  t.after(() => fs.rmSync(root, { recursive: true, force: true }));
  return root;
};
const checked = result => assert.equal(result.status, 0, result.stderr || result.stdout || result.error?.message);

for (const problem of ['none', 'missing Windows', 'corrupt dependency']) {
  test('Windows target declaration through existing assembler: ' + problem, t => {
    const root = temp(t), producer = path.join(root, 'producer');
    copyReleaseOwner(root);
    const [target] = seedNativeArtifacts(producer, [problem === 'missing Windows' ? 'linux-x64' : 'win32-x64'], { withDependency: problem === 'corrupt dependency' });
    if (problem === 'corrupt dependency') fs.appendFileSync(target.payload, 'corrupt');
    fs.cpSync(path.join(producer, 'dist/native'), path.join(root, 'artifacts/producer'), { recursive: true });
    const result = run(process.execPath, ['scripts/assemble-native-release.mjs', '--artifacts', 'artifacts', '--output', 'dist/native', '--target', 'win32-x64'], root);
    if (problem === 'none') {
      checked(result);
      checked(run(process.execPath, ['scripts/prepare-native-release.mjs', '--target', 'win32-x64'], root));
      assert.deepEqual(JSON.parse(fs.readFileSync(path.join(root, 'dist/native/distribution.json'))).requiredTargets, ['win32-x64']);
    } else {
      assert.notEqual(result.status, 0);
      assert.match(result.stderr, problem === 'missing Windows' ? /Missing required native target/ : /dependency|unavailable/i);
      assert.equal(fs.existsSync(path.join(root, 'dist/native')), false);
    }
  });
}

// This executable is a protocol fixture, never a production qualification.
// It lets the actual archive smoke execute a Windows process from each archive.
function seedArchiveSmoke(t) {
  const root = temp(t), tree = path.join(root, 'aios');
  copyReleaseOwner(root);
  const [target] = seedNativeArtifacts(tree, ['win32-x64']);
  fs.unlinkSync(target.binary);
  const source = writeFile(root, 'fixture.go', 'package main\nimport "fmt"\nfunc main(){fmt.Println(`{"runtime":"aios-native"}`)}\n');
  checked(run('go', ['build', '-o', target.binary, source], root, { GOTOOLCHAIN: 'local', GOENV: 'off', CGO_ENABLED: '0' }, 60000));
  const caps = { ...target.capabilities, binarySha256: sha256(fs.readFileSync(target.binary)) };
  fs.writeFileSync(target.capabilityPath, JSON.stringify(caps));
  fs.cpSync(path.join(tree, 'dist/native'), path.join(root, 'dist/native'), { recursive: true });
  checked(run(process.execPath, ['scripts/prepare-native-release.mjs', '--target', 'win32-x64'], root));
  fs.copyFileSync(path.join(root, 'dist/native/distribution.json'), path.join(tree, 'dist/native/distribution.json'));
  fs.cpSync(path.join(tree, 'packages/aios-native'), path.join(root, 'packages/aios-native'), { recursive: true });
  fs.writeFileSync(path.join(tree, 'VERSION'), '1.2.3\n');
  checked(run('git', ['init', '-q'], root));
  checked(run('git', ['-c', 'user.name=Fixture', '-c', 'user.email=fixture@example.invalid', 'commit', '--allow-empty', '-qm', 'fixture'], root));
  const initial = run('git', ['rev-parse', 'HEAD'], root).stdout.trim();
  checked(run('git', ['update-index', '--add', '--cacheinfo', `160000,${initial},rex-harness`], root));
  checked(run('git', ['-c', 'user.name=Fixture', '-c', 'user.email=fixture@example.invalid', 'commit', '-qm', 'pinned fixture'], root));
  // Real archive writer and its real validation/CRC owner, not a fake tar file.
  for (const rel of ['scripts/write-release-archive.mjs', 'scripts/lib/execution/lifecycle/release/release-archive.mjs']) {
    writeFile(root, rel, fs.readFileSync(rel));
  }
  fs.mkdirSync(path.join(root, 'dist/release'), { recursive: true });
  for (const [name, format] of [['aios.zip', 'zip'], ['aios.tar.gz', 'tar.gz']]) {
    checked(run(process.execPath, ['scripts/write-release-archive.mjs', '--tree', tree, '--out', path.join(root, 'dist/release', name), '--format', format], root));
  }
  for (const name of ['aios-install.sh', 'aios-install.ps1']) writeFile(root, 'dist/release/' + name, 'installer fixture');
  const runtime = path.join(root, 'runner-temp'); fs.mkdirSync(runtime);
  const env = { RUNNER_TEMP: runtime, WINDOWS_VERSION: '1.2.3', GITHUB_REF_NAME: 'windows-v1.2.3', GITHUB_REPOSITORY: 'fixture/public', GITHUB_RUN_ID: '42', GITHUB_RUN_ATTEMPT: '1' };
  if (process.platform !== 'win32') {
    env.SystemRoot = path.join(root, 'system');
    const tool = writeFile(env.SystemRoot, 'System32/tar.exe', '#!/bin/sh\ncase "$2" in\n  *.zip) exec unzip -q "$2" -d "$4" ;;\n  *) exec tar "$@" ;;\nesac\n');
    fs.chmodSync(tool, 0o755);
  }
  return { root, tree, target, env };
}

function smoke(fixture) {
  const step = workflow.jobs['windows-publication'].steps.find(step => step.name === 'Smoke archives and record provenance');
  const encoded = Buffer.from(step.run, 'utf16le').toString('base64');
  return run(process.platform === 'win32' ? 'powershell.exe' : 'pwsh', ['-NoProfile', '-EncodedCommand', encoded], fixture.root, fixture.env, 60000);
}

test('actual archive smoke executes both extracted binaries and hashes every publication asset', t => {
  const fixture = seedArchiveSmoke(t);
  checked(smoke(fixture));
  const release = path.join(fixture.root, 'dist/release');
  const lines = fs.readFileSync(path.join(release, 'SHA256SUMS'), 'utf8').trim().split(/\r?\n/);
  assert.equal(lines.length, 5);
  for (const line of lines) {
    const [, expected, name] = line.match(/^([a-f0-9]{64})  (.+)$/);
    assert.equal(sha256(fs.readFileSync(path.join(release, name))), expected);
  }
  const provenance = JSON.parse(fs.readFileSync(path.join(release, 'SOURCE.json'), 'utf8').replace(/^\uFEFF/, ''));
  assert.equal(provenance.version, '1.2.3');
  assert.deepEqual(provenance.requiredTargets, ['win32-x64']);
  assert.match(provenance.commit, /^[a-f0-9]{40}$/);
  assert.deepEqual(fs.readdirSync(fixture.env.RUNNER_TEMP), []);
});

for (const [label, change, error] of [
  ['archive version drift', fixture => { fixture.env.WINDOWS_VERSION = '9.9.9'; }, /archive VERSION mismatch/],
  ['built binary drift', fixture => fs.appendFileSync(path.join(fixture.root, 'dist/native/win32-x64/aios-native.exe'), 'changed'), /archive binary mismatch/],
  ['source drift', fixture => fs.appendFileSync(path.join(fixture.root, 'packages/aios-native/go.mod'), 'changed'), /archive source mismatch/],
]) {
  test('archive smoke rejects ' + label + ' without ready checksum manifest', t => {
    const fixture = seedArchiveSmoke(t); change(fixture);
    const result = smoke(fixture);
    assert.notEqual(result.status, 0);
    assert.match(result.stderr, error);
    assert.equal(fs.existsSync(path.join(fixture.root, 'dist/release/SHA256SUMS')), false);
    assert.deepEqual(fs.readdirSync(fixture.env.RUNNER_TEMP), []);
  });
}
