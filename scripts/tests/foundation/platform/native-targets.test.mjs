import assert from 'node:assert/strict';
import { createHash } from 'node:crypto';
import { spawnSync } from 'node:child_process';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import test from 'node:test';
import { resolveNativeRuntime } from '../../../lib/foundation/platform/native-runtime.mjs';

const digest = bytes => createHash('sha256').update(bytes).digest('hex');
const host = { platform: process.platform, arch: process.arch };
const selected = { service: 'shell', command: 'cli', completeArtifact: true };

function fixture(t) {
  const root = fs.mkdtempSync(path.join(os.tmpdir(), 'aios-native-targets-'));
  t.after(() => fs.rmSync(root, { recursive: true, force: true }));
  return root;
}

function artifact(root, { platform = host.platform, arch = host.arch, flat = false, metadata = true } = {}) {
  const key = platform + '-' + arch;
  const directory = path.join(root, 'dist/native', ...(flat ? [] : [key]));
  fs.mkdirSync(directory, { recursive: true });
  const binary = path.join(directory, platform === 'win32' ? 'aios-native.exe' : 'aios-native');
  const bytes = 'fixture native bytes ' + key + (flat ? ' legacy' : ' target');
  fs.writeFileSync(binary, bytes, { mode: 0o755 });
  const manifestPath = path.join(directory, 'capabilities.json');
  const manifest = { schemaVersion: 1, runtime: 'aios-native', services: ['shell', 'memory'], commands: ['cli'], binarySha256: digest(bytes), ...(metadata ? { platform, arch } : {}) };
  fs.writeFileSync(manifestPath, JSON.stringify(manifest));
  return { key, platform, arch, directory, binary, manifestPath, manifest };
}

function distribution(root, artifacts) {
  const document = {
    schemaVersion: 1,
    runtime: 'aios-native',
    requiredTargets: artifacts.map(target => target.key),
    targets: Object.fromEntries(artifacts.map(target => [target.key, { platform: target.platform, arch: target.arch, capabilitiesSha256: digest(fs.readFileSync(target.manifestPath)) }])),
  };
  const filename = path.join(root, 'dist/native/distribution.json');
  fs.writeFileSync(filename, JSON.stringify(document));
  return { document, filename };
}

for (const platform of ['win32', 'linux', 'darwin']) {
  for (const arch of ['x64', 'arm64']) {
    test('explicit artifact inspection selects only ' + platform + '-' + arch, t => {
      const root = fixture(t);
      const target = artifact(root, { platform, arch });
      distribution(root, [target]);
      assert.equal(resolveNativeRuntime(root, { ...selected, platform, arch }), target.binary);
    });
  }
}

test('host target takes precedence over a valid legacy flat installation', t => {
  const root = fixture(t);
  artifact(root, { flat: true, metadata: false });
  const target = artifact(root);
  assert.equal(resolveNativeRuntime(root, selected), target.binary);
});

test('legacy flat selection stays compatible when no distribution or host target exists', t => {
  const root = fixture(t);
  const legacy = artifact(root, { flat: true, metadata: false });
  assert.equal(resolveNativeRuntime(root, selected), legacy.binary);
  assert.equal(resolveNativeRuntime(root), legacy.binary);
});

test('corrupt present host target never falls back to valid flat bytes', t => {
  const root = fixture(t);
  artifact(root, { flat: true });
  const target = artifact(root);
  fs.appendFileSync(target.binary, 'changed');
  assert.equal(resolveNativeRuntime(root, selected), null);
  assert.equal(resolveNativeRuntime(root), null);
});

for (const field of ['platform', 'arch']) {
  test('target capability ' + field + ' must match the selected directory', t => {
    const root = fixture(t);
    artifact(root, { flat: true });
    const target = artifact(root);
    target.manifest[field] = field === 'platform' ? 'foreign' : 'foreignarch';
    fs.writeFileSync(target.manifestPath, JSON.stringify(target.manifest));
    assert.equal(resolveNativeRuntime(root, selected), null);
  });
}

test('a declared distribution missing this host does not use legacy flat artifacts', t => {
  const root = fixture(t);
  artifact(root, { flat: true });
  const other = artifact(root, { platform: host.platform === 'linux' ? 'darwin' : 'linux' });
  distribution(root, [other]);
  assert.equal(resolveNativeRuntime(root, selected), null);
  assert.equal(resolveNativeRuntime(root), null);
});

for (const problem of ['malformed JSON', 'wrong runtime', 'empty targets', 'duplicate requirement', 'unbound requirement', 'escaping target key']) {
  test('invalid distribution refuses selection: ' + problem, t => {
    const root = fixture(t);
    artifact(root, { flat: true });
    const target = artifact(root);
    const declared = distribution(root, [target]);
    if (problem === 'wrong runtime') declared.document.runtime = 'other-runtime';
    if (problem === 'empty targets') declared.document.targets = {};
    if (problem === 'duplicate requirement') declared.document.requiredTargets.push(target.key);
    if (problem === 'unbound requirement') declared.document.requiredTargets.push('linux-unknown');
    if (problem === 'escaping target key') declared.document.targets['../outside'] = declared.document.targets[target.key];
    fs.writeFileSync(declared.filename, problem === 'malformed JSON' ? '{broken' : JSON.stringify(declared.document));
    assert.equal(resolveNativeRuntime(root, selected), null);
    assert.equal(resolveNativeRuntime(root), null);
  });
}

test('distribution binds exact selected capability bytes', t => {
  const root = fixture(t);
  artifact(root, { flat: true });
  const target = artifact(root);
  distribution(root, [target]);
  fs.appendFileSync(target.manifestPath, '\n');
  assert.equal(resolveNativeRuntime(root, selected), null);
});

test('a broken host-target junction remains present and cannot trigger flat fallback', t => {
  const root = fixture(t);
  artifact(root, { flat: true });
  const target = path.join(root, 'dist/native', host.platform + '-' + host.arch);
  fs.symlinkSync(path.join(root, 'missing-target'), target, host.platform === 'win32' ? 'junction' : 'dir');
  assert.equal(resolveNativeRuntime(root, selected), null);
});

test('complete target validation rejects a target physically outside the native directory', t => {
  const root = fixture(t);
  artifact(root, { flat: true });
  const target = artifact(root);
  const moved = path.join(root, 'outside-native');
  fs.renameSync(target.directory, moved);
  fs.symlinkSync(moved, target.directory, host.platform === 'win32' ? 'junction' : 'dir');
  assert.equal(resolveNativeRuntime(root, selected), null);
});

test('explicit target inspection rejects path-bearing platform or architecture values', t => {
  const root = fixture(t);
  artifact(root, { flat: true });
  for (const value of ['../outside', '/absolute', 'win32/x64', '']) {
    assert.equal(resolveNativeRuntime(root, { ...selected, platform: value }), null);
    assert.equal(resolveNativeRuntime(root, { ...selected, arch: value }), null);
  }
});

for (const problem of ['distribution directory', 'distribution loop', 'capabilities directory', 'capabilities loop', 'target loop']) {
  test('invalid artifact nodes return unavailable without flat fallback: ' + problem, t => {
    const root = fixture(t);
    artifact(root, { flat: true });
    const target = artifact(root);
    const declared = distribution(root, [target]);
    const filename = problem.startsWith('distribution') ? declared.filename : problem === 'target loop' ? target.directory : target.manifestPath;
    fs.rmSync(filename, { recursive: true });
    if (problem.endsWith('directory')) fs.mkdirSync(filename);
    else fs.symlinkSync(filename, filename, process.platform === 'win32' ? 'junction' : 'dir');
    for (const options of [{}, { service: 'shell', command: 'cli' }, selected]) {
      assert.equal(resolveNativeRuntime(root, options), null);
    }
  });
}

for (const source of ['environment', 'GOENV file']) {
  for (const field of ['GOOS', 'GOARCH']) {
    test('host producer rejects mismatched ' + field + ' from ' + source + ' before artifact preparation', t => {
      const root = fixture(t);
      const moduleRoot = path.join(root, 'packages/aios-native');
      fs.mkdirSync(moduleRoot, { recursive: true });
      fs.copyFileSync(new URL('../../../../packages/aios-native/build.mjs', import.meta.url), path.join(moduleRoot, 'build.mjs'));
      fs.cpSync(new URL('../../../../packages/aios-native/cmd/prepare-icu', import.meta.url), path.join(moduleRoot, 'cmd/prepare-icu'), { recursive: true });
      const nativeRoot = path.join(root, 'dist/native', host.platform + '-' + host.arch);
      const icuSentinel = path.join(nativeRoot, 'icu', host.platform + '-' + host.arch, 'manifest.json');
      fs.mkdirSync(path.dirname(icuSentinel), { recursive: true });
      fs.writeFileSync(icuSentinel, '{}');
      const env = Object.fromEntries(Object.entries(process.env).filter(([key]) => !['GOOS', 'GOARCH', 'GOENV', 'GOTOOLCHAIN'].includes(key.toUpperCase())));
      env.GOENV = 'off';
      env.GOTOOLCHAIN = 'local';
      const mismatch = field === 'GOOS' ? (host.platform === 'linux' ? 'windows' : 'linux') : (host.arch === 'arm64' ? 'amd64' : 'arm64');
      if (source === 'environment') env[field] = mismatch;
      else {
        env.GOENV = path.join(root, 'go-env');
        fs.writeFileSync(env.GOENV, field + '=' + mismatch + '\n');
      }
      const result = spawnSync(process.execPath, [path.join(moduleRoot, 'build.mjs')], { cwd: root, env, encoding: 'utf8', windowsHide: true, timeout: 15000 });
      assert.ifError(result.error);
      assert.notEqual(result.status, 0);
      assert.match(result.stderr, /Native Go target mismatch: expected .*; received /u);
      assert.equal(fs.existsSync(path.join(nativeRoot, 'capabilities.json')), false);
      assert.equal(fs.existsSync(path.join(nativeRoot, host.platform === 'win32' ? 'aios-native.exe' : 'aios-native')), false);
      assert.equal(fs.readFileSync(icuSentinel, 'utf8'), '{}');
    });
  }
}
