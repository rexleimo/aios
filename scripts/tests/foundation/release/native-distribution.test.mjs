import assert from 'node:assert/strict';
import { spawnSync } from 'node:child_process';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import test from 'node:test';
import { resolveNativeRuntime } from '../../../lib/foundation/platform/native-runtime.mjs';
import { corruptArchiveWriter, copyReleaseOwner, declareFixtureDistribution, inspectOrExtractZip, seedNativeArtifacts, sha256, targetKeys, writeFile } from './fixtures/native-distribution.mjs';
import { resolveBash, seedFixtureRepo } from './fixtures/package-release.mjs';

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
    const [target] = seedNativeArtifacts(root);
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
    assert.equal(fs.readFileSync(path.join(path.dirname(binary), 'icu/library.bin'), 'utf8'), 'fixture dependency ' + target.key);
  }
});

test('an explicitly required target cannot be assembled from legacy flat bytes', t => {
  const root = fixture(t);
  const [target] = seedNativeArtifacts(root);
  const nativeRoot = path.dirname(target.directory);
  fs.copyFileSync(target.binary, path.join(nativeRoot, path.basename(target.binary)));
  fs.copyFileSync(target.capabilityPath, path.join(nativeRoot, 'capabilities.json'));
  fs.cpSync(path.join(target.directory, 'icu'), path.join(nativeRoot, 'icu'), { recursive: true });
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
  fs.appendFileSync(targets[1].payload, 'changed');
  const result = run(source, ['--stage', destination]);
  assert.notEqual(result.status, 0);
  assert.match(result.stderr, /Native release target unavailable/u);
  assert.equal(fs.existsSync(path.join(destination, 'dist/native')), false);
});

const packagers = process.platform === 'win32' ? ['bash', 'powershell'] : ['bash'];
const tar = process.platform === 'win32' ? path.join(process.env.SystemRoot || 'C:/Windows', 'System32/tar.exe') : 'tar';

function packageRelease(root, shell, output) {
  const args = shell === 'bash' ? ['scripts/package-release.sh', '--out', output] : ['-NoProfile', '-ExecutionPolicy', 'Bypass', '-File', 'scripts/package-release.ps1', '-Out', output];
  const result = spawnSync(shell === 'bash' ? resolveBash() : shell, args, { cwd: root, encoding: 'utf8', windowsHide: true, timeout: 45000, maxBuffer: 8 * 1024 * 1024 });
  assert.ifError(result.error);
  return result;
}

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

function writer(root, tree, output, format) {
  writeFile(root, 'scripts/write-release-archive.mjs', fs.readFileSync(path.resolve('scripts/write-release-archive.mjs')));
  return spawnSync(process.execPath, [path.join(root, 'scripts/write-release-archive.mjs'), '--tree', tree, '--out', output, '--format', format], { cwd: root, encoding: 'utf8', windowsHide: true, timeout: 20000 });
}

for (const format of ['tar.gz', 'zip']) {
  test('writer retains exact native and Go bytes despite export attributes: ' + format, t => {
    const root = fixture(t), tree = path.join(root, 'staged/aios');
    declareFixtureDistribution(root, seedNativeArtifacts(root));
    assert.equal(run(root, ['--stage', tree]).status, 0);
    writeFile(tree, '.gitattributes', 'dist/native/** export-ignore\n');
    const attributes = 'go.mod export-ignore\ncmd/** export-ignore\n*.txt export-subst\n';
    writeFile(tree, 'packages/aios-native/.gitattributes', attributes);
    const literal = '$Format:%H$\nraw\r\n';
    writeFile(tree, 'packages/aios-native/version.txt', literal);
    const output = path.join(root, 'ready.' + format), extraction = path.join(root, 'extracted');
    const result = writer(root, tree, output, format);
    assert.ifError(result.error);
    assert.equal(result.status, 0, result.stderr);
    fs.mkdirSync(extraction);
    const extracted = format === 'zip' && process.platform !== 'win32' ? inspectOrExtractZip(output, extraction) : spawnSync(tar, ['-xf', output, '-C', extraction], { encoding: 'utf8', windowsHide: true, timeout: 10000 });
    assert.ifError(extracted.error);
    assert.equal(extracted.status, 0, extracted.stderr);
    const installation = path.join(extraction, 'aios');
    for (const relative of ['go.mod', 'go.sum', 'build.mjs', 'cmd/aios-native/main.go', '.gitattributes', 'version.txt']) assert.deepEqual(fs.readFileSync(path.join(installation, 'packages/aios-native', relative)), fs.readFileSync(path.join(tree, 'packages/aios-native', relative)));
    for (const key of targetKeys) {
      const [platform, arch] = key.split('-');
      assert.equal(typeof resolveNativeRuntime(installation, { platform, arch, completeArtifact: true }), 'string');
    }
    assert.equal(fs.readFileSync(path.join(installation, 'packages/aios-native/version.txt'), 'utf8'), literal);
  });

  for (const problem of ['empty targets', 'missing requirements', 'unbound requirement', 'wrong schema', 'corrupt target']) {
    test('writer refuses invalid distribution preserving ready output: ' + problem + '/' + format, t => {
      const root = fixture(t), tree = path.join(root, 'staged/aios');
      declareFixtureDistribution(tree, seedNativeArtifacts(tree));
      const document = readManifest(tree);
      if (problem === 'empty targets') document.targets = {};
      if (problem === 'missing requirements') delete document.requiredTargets;
      if (problem === 'unbound requirement') document.requiredTargets.push('linux-arm64');
      if (problem === 'wrong schema') document.schemaVersion = 2;
      if (problem === 'corrupt target') fs.appendFileSync(path.join(tree, 'dist/native/linux-x64/aios-native'), 'bad');
      fs.writeFileSync(manifestPath(tree), JSON.stringify(document));
      const output = writeFile(root, 'ready.' + format, 'existing ready sentinel');
      const result = writer(root, tree, output, format);
      assert.ifError(result.error);
      assert.notEqual(result.status, 0, 'invalid distribution must refuse');
      assert.equal(fs.readFileSync(output, 'utf8'), 'existing ready sentinel');
    });
  }
}

for (const shell of packagers) {
  test(shell + ' packager emits matching declared native closure and Go sources in both archives', async t => {
    const root = fixture(t), output = path.join(root, 'out');
    await seedFixtureRepo(root);
    const sourceManifest = fs.readFileSync(manifestPath(root));
    const ignored = spawnSync('git', ['check-ignore', 'dist/native/distribution.json'], { cwd: root, encoding: 'utf8', windowsHide: true, timeout: 10000 });
    assert.equal(ignored.status, 0, 'generated native artifacts must be ignored so git archive alone is insufficient');
    const result = packageRelease(root, shell, output);
    assert.equal(result.status, 0, result.stderr || result.stdout);
    for (const name of ['aios.tar.gz', 'aios.zip', 'aios-install.sh', 'aios-install.ps1']) assert.equal(fs.statSync(path.join(output, name)).isFile(), true);
    for (const archive of ['aios.tar.gz', 'aios.zip']) {
      const unixZip = archive.endsWith('.zip') && process.platform !== 'win32';
      const listing = unixZip ? inspectOrExtractZip(path.join(output, archive)) : spawnSync(tar, ['-tvf', path.join(output, archive)], { encoding: 'utf8', windowsHide: true, timeout: 10000 });
      assert.ifError(listing.error);
      assert.equal(listing.status, 0, listing.stderr);
      if (listing.tool) t.diagnostic(listing.tool);
      for (const key of ['darwin-arm64', 'linux-x64']) {
        const entry = listing.stdout.split(/\r?\n/u).find(line => line.trimEnd().endsWith('aios/dist/native/' + key + '/aios-native'));
        assert.match(entry || '', /^-rwx/u, 'Unix native archive member must retain executable mode: ' + key + ' in ' + archive);
      }
    }
    fs.rmSync(path.join(root, 'dist/native'), { recursive: true });
    for (const archive of ['aios.tar.gz', 'aios.zip']) {
      const extraction = path.join(root, archive + '-extracted');
      fs.mkdirSync(extraction);
      const zip = archive.endsWith('.zip') && process.platform !== 'win32';
      const extracted = zip ? inspectOrExtractZip(path.join(output, archive), extraction) : spawnSync(tar, ['-xf', path.join(output, archive), '-C', extraction], { encoding: 'utf8', windowsHide: true, timeout: 10000 });
      assert.ifError(extracted.error);
      assert.equal(extracted.status, 0, extracted.stderr);
      const installation = path.join(extraction, 'aios');
      assert.deepEqual(fs.readFileSync(manifestPath(installation)), sourceManifest);
      for (const key of targetKeys) {
        const [platform, arch] = key.split('-');
        assert.equal(typeof resolveNativeRuntime(installation, { platform, arch, service: 'memory', completeArtifact: true }), 'string');
      }
      for (const relative of ['go.mod', 'go.sum', 'build.mjs', 'cmd/aios-native/main.go']) assert.deepEqual(fs.readFileSync(path.join(installation, 'packages/aios-native', relative)), fs.readFileSync(path.join(root, 'packages/aios-native', relative)));
      assert.equal(fs.existsSync(path.join(installation, 'mcp-server/dist')), false);
      assert.equal(fs.existsSync(path.join(installation, 'apps/shell/ui/.next')), false);
    }
  });

  for (const problem of ['missing distribution', 'corrupt required target']) {
    test(shell + ' packager fails before ready archives: ' + problem, async t => {
      const root = fixture(t), output = path.join(root, 'out');
      await seedFixtureRepo(root);
      if (problem === 'missing distribution') fs.unlinkSync(manifestPath(root));
      else fs.appendFileSync(path.join(root, 'dist/native/linux-x64/icu/library.bin'), 'changed');
      const result = packageRelease(root, shell, output);
      assert.notEqual(result.status, 0);
      assert.match(result.stderr + result.stdout, /distribution\.json|Native release target unavailable/u);
      assert.equal(fs.existsSync(path.join(output, 'aios.tar.gz')), false);
      assert.equal(fs.existsSync(path.join(output, 'aios.zip')), false);
    });
  }
}

for (const shell of packagers) {
  test(shell + ' packager refuses a ZIP whose CRC alone is corrupted', async t => {
    const root = fixture(t), output = path.join(root, 'out');
    await seedFixtureRepo(root);
    const injected = corruptArchiveWriter(fs.readFileSync(path.join(root, 'scripts/write-release-archive.mjs'), 'utf8'));
    fs.writeFileSync(path.join(root, 'scripts/write-release-archive.mjs'), injected.content);
    const sentinel = writeFile(output, 'aios.zip', 'existing ready zip sentinel');
    const result = packageRelease(root, shell, output);
    t.diagnostic('CRC packager status=' + result.status + ' stderr=' + (result.stderr || '').slice(0, 500) + ' stdout=' + (result.stdout || '').slice(0, 500));
    assert.notEqual(result.status, 0, 'corrupted ZIP CRC must fail before publication');
    assert.match(result.stderr + result.stdout, /CRC/u);
    assert.equal(fs.readFileSync(sentinel, 'utf8'), 'existing ready zip sentinel', 'failed validation must preserve existing ready ZIP');
    t.diagnostic('CRC fixture writer ' + injected.sha256);
  });
}
