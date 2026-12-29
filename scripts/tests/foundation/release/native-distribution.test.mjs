import assert from 'node:assert/strict';
import { spawnSync } from 'node:child_process';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import test from 'node:test';
import { resolveNativeRuntime } from '../../../lib/foundation/platform/native-runtime.mjs';
import { copyReleaseOwner, declareFixtureDistribution, seedNativeArtifacts, sha256, targetKeys, writeFile } from './fixtures/native-distribution.mjs';

function fixture(t) {
  const root = fs.mkdtempSync(path.join(os.tmpdir(), 'aios-native-distribution-'));
  t.after(() => fs.rmSync(root, { recursive: true, force: true }));
  copyReleaseOwner(root);
  return root;
}

function run(root, args) {
  const result = spawnSync(process.execPath, [path.join(root, 'scripts/prepare-native-release.mjs'), ...args], { cwd: root, encoding: 'utf8', windowsHide: true, timeout: 15000 });
  assert.ifError(result.error);
  return result;
}

const declareArgs = keys => keys.flatMap(key => ['--target', key]);
const manifestPath = root => path.join(root, 'dist/native/distribution.json');
const readManifest = root => JSON.parse(fs.readFileSync(manifestPath(root)));

test('public assembly declares only explicit targets and binds each exact capability file', t => {
  const root = fixture(t);
  const targets = seedNativeArtifacts(root);
  seedNativeArtifacts(root, ['linux-arm64']);
  const result = run(root, declareArgs([...targetKeys].reverse()));
  assert.equal(result.status, 0, result.stderr);
  const manifest = readManifest(root);
  assert.equal(manifest.schemaVersion, 1);
  assert.equal(manifest.runtime, 'aios-native');
  assert.deepEqual(manifest.requiredTargets, targetKeys);
  assert.deepEqual(Object.keys(manifest.targets), targetKeys);
  for (const target of targets) assert.deepEqual(manifest.targets[target.key], { platform: target.platform, arch: target.arch, capabilitiesSha256: sha256(fs.readFileSync(target.capabilityPath)) });
});

for (const keys of [[], ['linux-x64', 'linux-x64'], ['../escape-x64'], ['linux-x64/escape'], ['linux-']]) {
  test('assembly rejects missing, duplicate or path-bearing target declarations: ' + JSON.stringify(keys), t => {
    const root = fixture(t);
    seedNativeArtifacts(root);
    const result = run(root, declareArgs(keys));
    assert.notEqual(result.status, 0);
    assert.match(result.stderr, /At least one --target|Invalid native target declaration/u);
    assert.equal(fs.existsSync(manifestPath(root)), false);
  });
}

for (const problem of ['missing target', 'binary digest', 'capability platform', 'missing dependency', 'dependency digest', 'escaping dependency']) {
  test('assembly rejects unavailable required artifact before publishing: ' + problem, t => {
    const root = fixture(t);
    const withDependency = problem.includes('dependency');
    const [target] = seedNativeArtifacts(root, targetKeys, { withDependency });
    if (problem === 'missing target') fs.rmSync(target.directory, { recursive: true });
    if (problem === 'binary digest') fs.appendFileSync(target.binary, 'changed');
    if (problem === 'capability platform') { target.capabilities.platform = 'wrong'; fs.writeFileSync(target.capabilityPath, JSON.stringify(target.capabilities)); }
    if (problem === 'missing dependency') fs.unlinkSync(target.dependencyPath);
    if (problem === 'dependency digest') fs.appendFileSync(target.payload, 'changed');
    if (problem === 'escaping dependency') {
      const outside = path.join(root, 'outside');
      fs.renameSync(path.dirname(target.payload), outside);
      fs.symlinkSync(outside, path.dirname(target.payload), process.platform === 'win32' ? 'junction' : 'dir');
    }
    const result = run(root, declareArgs(targetKeys));
    assert.notEqual(result.status, 0);
    assert.match(result.stderr, /Native release target unavailable/u);
    assert.equal(fs.existsSync(manifestPath(root)), false);
  });
}

test('staging copies only verified closure and survives source removal', t => {
  const source = fixture(t), destination = fixture(t);
  const targets = seedNativeArtifacts(source);
  declareFixtureDistribution(source, targets);
  const sourceManifest = fs.readFileSync(manifestPath(source));
  const unrelated = writeFile(destination, 'package.json', '{"fixture":true}');
  for (const target of targets) writeFile(target.directory, 'unlisted.txt', 'must not ship');
  const result = run(source, ['--stage', destination]);
  assert.equal(result.status, 0, result.stderr);
  assert.deepEqual(fs.readFileSync(manifestPath(destination)), sourceManifest);
  assert.equal(fs.readFileSync(unrelated, 'utf8'), '{"fixture":true}');
  for (const relative of ['go.mod', 'go.sum', 'build.mjs', 'cmd/aios-native/main.go']) assert.deepEqual(fs.readFileSync(path.join(destination, 'packages/aios-native', relative)), fs.readFileSync(path.join(source, 'packages/aios-native', relative)));
  fs.rmSync(path.join(source, 'dist/native'), { recursive: true });
  for (const target of targets) {
    const binary = resolveNativeRuntime(destination, { platform: target.platform, arch: target.arch, service: 'shell', command: 'cli', completeArtifact: true });
    assert.equal(binary, path.join(destination, 'dist/native', target.key, path.basename(target.binary)));
    assert.equal(fs.existsSync(path.join(path.dirname(binary), 'unlisted.txt')), false);
    assert.equal(fs.existsSync(path.join(path.dirname(binary), 'icu')), false);
  }
});

test('an explicitly required target cannot be assembled from legacy flat bytes', t => {
  const root = fixture(t);
  const [target] = seedNativeArtifacts(root);
  const nativeRoot = path.dirname(target.directory);
  fs.copyFileSync(target.binary, path.join(nativeRoot, path.basename(target.binary)));
  fs.copyFileSync(target.capabilityPath, path.join(nativeRoot, 'capabilities.json'));
  fs.rmSync(target.directory, { recursive: true });
  const result = run(root, declareArgs([target.key]));
  assert.notEqual(result.status, 0);
  assert.match(result.stderr, /Native release target unavailable/u);
  assert.equal(fs.existsSync(manifestPath(root)), false);
});

test('staging refuses an existing destination native tree without changing its sentinel', t => {
  const source = fixture(t), destination = fixture(t);
  declareFixtureDistribution(source, seedNativeArtifacts(source));
  const sentinel = writeFile(destination, 'dist/native/sentinel', 'existing destination');
  const moduleSentinel = writeFile(destination, 'packages/aios-native/go.mod', 'existing source');
  const result = run(source, ['--stage', destination]);
  assert.notEqual(result.status, 0);
  assert.match(result.stderr, /Native release destination already exists/u);
  assert.equal(fs.readFileSync(sentinel, 'utf8'), 'existing destination');
  assert.equal(fs.readFileSync(moduleSentinel, 'utf8'), 'existing source');
});

test('staging rejects corrupt source without emitting a partial destination distribution', t => {
  const source = fixture(t), destination = fixture(t);
  const targets = seedNativeArtifacts(source);
  declareFixtureDistribution(source, targets);
  fs.appendFileSync(targets[1].binary, 'changed');
  const result = run(source, ['--stage', destination]);
  assert.notEqual(result.status, 0);
  assert.match(result.stderr, /Native release target unavailable/u);
  assert.equal(fs.existsSync(path.join(destination, 'dist/native')), false);
});

test('declaration refreshes self-consistent rebuilt targets while runtime selection rejects stale hashes', t => {
  const root = fixture(t), targets = seedNativeArtifacts(root);
  declareFixtureDistribution(root, targets);
  const target = targets[1];
  fs.appendFileSync(target.binary, ' rebuilt');
  target.capabilities.binarySha256 = sha256(fs.readFileSync(target.binary));
  fs.writeFileSync(target.capabilityPath, JSON.stringify(target.capabilities));
  assert.equal(resolveNativeRuntime(root, { platform: target.platform, arch: target.arch, completeArtifact: true }), null);
  const result = run(root, declareArgs(targetKeys));
  assert.equal(result.status, 0, result.stderr);
  assert.equal(readManifest(root).targets[target.key].capabilitiesSha256, sha256(fs.readFileSync(target.capabilityPath)));
  assert.equal(resolveNativeRuntime(root, { platform: target.platform, arch: target.arch, completeArtifact: true }), target.binary);
});

test('explicit declaration can add a valid target excluded by previous metadata', t => {
  const root = fixture(t), targets = seedNativeArtifacts(root);
  declareFixtureDistribution(root, targets.slice(0, 1));
  const result = run(root, declareArgs(targetKeys));
  assert.equal(result.status, 0, result.stderr);
  assert.deepEqual(readManifest(root).requiredTargets, targetKeys);
});

for (const parent of ['packages', 'packages/aios-native']) {
  test('public staging refuses escaping destination junction without touching outside bytes: ' + parent, t => {
    const source = fixture(t), destination = fixture(t), outside = fixture(t);
    declareFixtureDistribution(source, seedNativeArtifacts(source));
    const sentinel = writeFile(outside, parent === 'packages' ? 'aios-native/go.mod' : 'go.mod', 'outside source');
    const link = path.join(destination, parent);
    fs.mkdirSync(path.dirname(link), { recursive: true });
    fs.symlinkSync(outside, link, process.platform === 'win32' ? 'junction' : 'dir');
    const result = run(source, ['--stage', destination]);
    assert.notEqual(result.status, 0, 'escaping stage must refuse');
    assert.equal(fs.readFileSync(sentinel, 'utf8'), 'outside source');
    assert.equal(fs.existsSync(path.join(destination, 'dist/native')), false);
  });
}

test('invalid native source refuses before overwriting existing Go source bytes', t => {
  const source = fixture(t), destination = fixture(t);
  const targets = seedNativeArtifacts(source);
  declareFixtureDistribution(source, targets);
  fs.appendFileSync(targets[0].binary, ' invalid');
  const sentinel = writeFile(destination, 'packages/aios-native/go.mod', 'preserved source');
  const result = run(source, ['--stage', destination]);
  assert.notEqual(result.status, 0);
  assert.equal(fs.readFileSync(sentinel, 'utf8'), 'preserved source');
  assert.equal(fs.existsSync(path.join(destination, 'dist/native')), false);
});

test('staging rejects a destination module link within its root before touching aliased source', t => {
  const source = fixture(t), destination = fixture(t);
  declareFixtureDistribution(source, seedNativeArtifacts(source));
  const sentinel = writeFile(destination, 'other-module/go.mod', 'local alias sentinel');
  fs.mkdirSync(path.join(destination, 'packages'));
  fs.symlinkSync(path.join(destination, 'other-module'), path.join(destination, 'packages/aios-native'), process.platform === 'win32' ? 'junction' : 'dir');
  assert.notEqual(run(source, ['--stage', destination]).status, 0);
  assert.equal(fs.readFileSync(sentinel, 'utf8'), 'local alias sentinel');
  assert.equal(fs.existsSync(path.join(destination, 'dist/native')), false);
});

if (process.platform !== 'win32' && process.getuid?.() !== 0) {
  test('native publication failure rolls back the published module and preserves unrelated payloads', t => {
    const source = fixture(t), destination = fixture(t);
    declareFixtureDistribution(source, seedNativeArtifacts(source));
    const sentinel = writeFile(destination, 'packages/aios-native/go.mod', 'original module');
    const unrelated = writeFile(destination, 'packages/aios-native/keep.txt', 'unrelated module payload');
    const dist = path.join(destination, 'dist');
    fs.mkdirSync(dist); fs.chmodSync(dist, 0o555);
    try {
      assert.notEqual(run(source, ['--stage', destination]).status, 0);
      assert.equal(fs.readFileSync(sentinel, 'utf8'), 'original module');
      assert.equal(fs.readFileSync(unrelated, 'utf8'), 'unrelated module payload');
      assert.equal(fs.existsSync(path.join(dist, 'native')), false);
      assert.equal(fs.readdirSync(destination).some(name => name.startsWith('.native-release-')), false);
    } finally { fs.chmodSync(dist, 0o755); }
  });
}
