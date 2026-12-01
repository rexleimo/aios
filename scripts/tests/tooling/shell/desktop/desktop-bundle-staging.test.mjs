// The self-contained installer is only as good as the tree it stages. These tests
// pin the three things a downloaded DMG/exe must carry and the two failures that
// silently produce an unusable installer: a missing required path and a missing
// Node runtime. Staging helpers accept injected fs/paths so no real build is needed.
import assert from 'node:assert/strict';
import fs from 'node:fs';
import path from 'node:path';
import test from 'node:test';

import { stageTree, stageNode, stageBuiltUi, stageRuntimeDependencies } from '../../../../../scripts/prepare-desktop-bundle.mjs';
import { resolveNativeRuntime } from '../../../../lib/foundation/platform/native-runtime.mjs';
import { addMemoryDependency, digest, fixtureRoot, nativeName } from './fixtures/staging.mjs';

test('staging copies the whole capability tree and drops generated output', () => {
  const root = fixtureRoot();
  const dest = path.join(root, 'staged');
  const entries = stageTree(root, dest);

  assert.ok(entries >= 25, 'every declared release path is staged');
  assert.ok(fs.existsSync(path.join(dest, 'scripts')));
  assert.ok(fs.existsSync(path.join(dest, 'config')));
  assert.ok(fs.existsSync(path.join(dest, 'apps', 'shell', 'ui')));
  assert.ok(fs.existsSync(path.join(dest, 'apps', 'shell', 'data')),
    'console data loaders must exist in the installed tree');
  assert.equal(fs.existsSync(path.join(dest, 'apps', 'shell', 'ui', '.next')), false,
    '.next is rebuilt in CI and must not be copied from the source tree');
  fs.rmSync(root, { recursive: true, force: true });
});

test('staging fails loudly on a missing required path', () => {
  const root = fixtureRoot();
  fs.rmSync(path.join(root, 'rex-harness'), { recursive: true, force: true });
  assert.throws(() => stageTree(root, path.join(root, 'staged')), /required path missing: rex-harness/);
  fs.rmSync(root, { recursive: true, force: true });
});

test('the freshly built UI is copied in, and a missing build fails loudly', () => {
  const root = fixtureRoot();
  const dest = path.join(root, 'staged');
  const ui = path.join(root, 'apps', 'shell', 'ui');
  fs.writeFileSync(path.join(ui, '.next', 'BUILD_ID'), 'fresh-build');
  fs.mkdirSync(path.join(ui, 'node_modules', 'next', 'dist', 'bin'), { recursive: true });
  fs.writeFileSync(path.join(ui, 'node_modules', 'next', 'dist', 'bin', 'next'), '// next\n');
  stageTree(root, dest);

  const buildRel = stageBuiltUi(root, dest);
  assert.ok(buildRel.endsWith(path.join('.next', 'BUILD_ID')));
  assert.equal(fs.readFileSync(path.join(dest, 'apps', 'shell', 'ui', '.next', 'BUILD_ID'), 'utf8'), 'fresh-build');
  assert.ok(fs.existsSync(path.join(dest, 'apps', 'shell', 'ui', 'node_modules', 'next', 'dist', 'bin', 'next')));

  const empty = fixtureRoot();
  fs.rmSync(path.join(empty, 'apps', 'shell', 'ui', '.next'), { recursive: true, force: true });
  fs.mkdirSync(path.join(empty, 'staged'), { recursive: true });
  assert.throws(() => stageBuiltUi(empty, path.join(empty, 'staged')), /UI build did not produce/);
  fs.rmSync(root, { recursive: true, force: true });
  fs.rmSync(empty, { recursive: true, force: true });
});

test('production dependencies are installed inside the staged tree', () => {
  const root = fixtureRoot();
  const dest = path.join(root, 'staged');
  fs.mkdirSync(dest, { recursive: true });
  let seen = null;
  const spawnImpl = (command, args, options) => {
    seen = { command, args, options };
    fs.mkdirSync(path.join(options.cwd, 'node_modules', 'commander'), { recursive: true });
    return { status: 0, stdout: '', stderr: '' };
  };
  assert.equal(stageRuntimeDependencies(dest, { spawnImpl }), 'node_modules');
  assert.match(seen.command, /^npm/);
  assert.deepEqual(seen.args.slice(0, 2), ['ci', '--omit=dev']);
  assert.equal(seen.options.cwd, dest);
  assert.ok(fs.existsSync(path.join(dest, 'node_modules', 'commander')));

  assert.throws(
    () => stageRuntimeDependencies(dest, { spawnImpl: () => ({ status: 1, stdout: '', stderr: 'ENOTFOUND' }) }),
    /ci failed/,
  );
  fs.rmSync(root, { recursive: true, force: true });
});

test('the bundled node is placed at bin/node and refuses a missing runtime', () => {
  const root = fixtureRoot();
  const dest = path.join(root, 'staged');
  const fakeNode = path.join(root, 'node-runtime');
  fs.writeFileSync(fakeNode, '#!/bin/sh\n');

  const rel = stageNode(dest, fakeNode, { platform: 'linux' });
  assert.equal(rel, path.join('bin', 'node'));
  assert.ok(fs.existsSync(path.join(dest, 'bin', 'node')));
  assert.throws(() => stageNode(dest, path.join(root, 'nope'), { platform: 'linux' }), /node runtime missing/);
  fs.rmSync(root, { recursive: true, force: true });
});

test('staging carries the exact native runtime and its selectable dependency closure', (t) => {
  const root = fixtureRoot();
  t.after(() => fs.rmSync(root, { recursive: true, force: true }));
  const destination = path.join(root, 'staged');
  stageTree(root, destination);
  const source = path.join(root, 'dist/native');
  const staged = path.join(destination, 'dist/native');
  assert.ok(fs.existsSync(path.join(staged, nativeName)), 'Desktop must carry its Go runtime');
  assert.equal(digest(fs.readFileSync(path.join(staged, nativeName))), digest(fs.readFileSync(path.join(source, nativeName))));
  assert.equal(fs.readFileSync(path.join(staged, 'capabilities.json'), 'utf8'), fs.readFileSync(path.join(source, 'capabilities.json'), 'utf8'));
  assert.equal(resolveNativeRuntime(destination, { service: 'shell', command: 'cli' }), path.join(staged, nativeName));
  assert.equal(resolveNativeRuntime(destination, { service: 'memory' }), path.join(staged, nativeName));
  const declaration = JSON.parse(fs.readFileSync(path.join(staged, 'capabilities.json'))).nativeDependencies.icu;
  const manifestPath = path.join(staged, declaration.manifest);
  const manifest = JSON.parse(fs.readFileSync(manifestPath));
  for (const file of Object.values(manifest.files)) assert.equal(digest(fs.readFileSync(path.join(path.dirname(manifestPath), file.name))), file.sha256);
});

for (const failure of ['missing binary', 'binary digest mismatch', 'missing dependency', 'corrupt dependency', 'escaping dependency']) {
  test('staging refuses ' + failure + ' instead of shipping an unusable Desktop runtime', (t) => {
    const root = fixtureRoot();
    t.after(() => fs.rmSync(root, { recursive: true, force: true }));
    const native = path.join(root, 'dist/native');
    const capabilitiesPath = path.join(native, 'capabilities.json');
    const capabilities = JSON.parse(fs.readFileSync(capabilitiesPath));
    const declaration = capabilities.nativeDependencies.icu;
    const dependencyManifest = path.join(native, declaration.manifest);
    const dependencyFile = path.join(path.dirname(dependencyManifest), 'fixture-data.bin');
    if (failure === 'missing binary') fs.rmSync(path.join(native, nativeName));
    if (failure === 'binary digest mismatch') fs.appendFileSync(path.join(native, nativeName), 'changed');
    if (failure === 'missing dependency') fs.rmSync(dependencyFile);
    if (failure === 'corrupt dependency') fs.appendFileSync(dependencyFile, 'changed');
    if (failure === 'escaping dependency') {
      fs.copyFileSync(dependencyManifest, path.join(root, 'dist/escape.json'));
      declaration.manifest = '../escape.json';
      fs.writeFileSync(capabilitiesPath, JSON.stringify(capabilities));
    }
    assert.throws(() => stageTree(root, path.join(root, 'staged')), /native.*runtime|native.*artifact/iu);
  });
}

for (const failure of ['missing manifest', 'missing payload', 'corrupt payload', 'escaping manifest']) {
  test('staging refuses an independent memory dependency with ' + failure, (t) => {
    const root = fixtureRoot();
    t.after(() => fs.rmSync(root, { recursive: true, force: true }));
    const dependency = addMemoryDependency(root);
    if (failure === 'missing manifest') fs.rmSync(dependency.manifest);
    if (failure === 'missing payload') fs.rmSync(dependency.payload);
    if (failure === 'corrupt payload') fs.appendFileSync(dependency.payload, 'changed');
    if (failure === 'escaping manifest') {
      fs.copyFileSync(dependency.manifest, path.join(root, 'dist/outside-manifest.json'));
      dependency.capabilities.nativeDependencies.dictionary.manifest = '../outside-manifest.json';
      fs.writeFileSync(dependency.capabilitiesPath, JSON.stringify(dependency.capabilities));
    }
    assert.throws(() => stageTree(root, path.join(root, 'staged')), /native.*runtime|native.*artifact/iu);
  });
}

for (const target of ['native directory', 'dependency directory', 'binary', 'capability manifest', 'dependency manifest', 'dependency payload']) {
  test('staging refuses an escaping filesystem link for ' + target, (t) => {
    const root = fixtureRoot();
    const external = fs.mkdtempSync(path.join(path.dirname(root), 'aios-native-external-'));
    t.after(() => {
      fs.rmSync(root, { recursive: true, force: true });
      fs.rmSync(external, { recursive: true, force: true });
    });
    const native = path.join(root, 'dist/native');
    const dependency = path.join(native, 'icu', process.platform + '-' + process.arch);
    const paths = {
      'native directory': native,
      'dependency directory': dependency,
      binary: path.join(native, nativeName),
      'capability manifest': path.join(native, 'capabilities.json'),
      'dependency manifest': path.join(dependency, 'manifest.json'),
      'dependency payload': path.join(dependency, 'fixture-data.bin'),
    };
    const original = paths[target];
    const isDirectory = fs.statSync(original).isDirectory();
    const moved = path.join(external, path.basename(original));
    fs.renameSync(original, moved);
    fs.symlinkSync(moved, original, isDirectory ? (process.platform === 'win32' ? 'junction' : 'dir') : 'file');
    assert.throws(() => stageTree(root, path.join(root, 'staged')), /native.*runtime|native.*artifact/iu);
  });
}

test('staged native dependency closure remains usable after the complete source tree is removed', (t) => {
  const root = fixtureRoot();
  const targetRoot = fs.mkdtempSync(path.join(path.dirname(root), 'aios-native-independent-stage-'));
  t.after(() => {
    fs.rmSync(root, { recursive: true, force: true });
    fs.rmSync(targetRoot, { recursive: true, force: true });
  });
  addMemoryDependency(root);
  const destination = path.join(targetRoot, 'runtime');
  stageTree(root, destination);
  fs.rmSync(root, { recursive: true, force: true });
  const binary = path.join(destination, 'dist/native', nativeName);
  assert.equal(resolveNativeRuntime(destination, { service: 'shell', command: 'cli' }), binary);
  assert.equal(resolveNativeRuntime(destination, { service: 'memory' }), binary);
  assert.equal(fs.readFileSync(path.join(destination, 'dist/native/memory-only/dictionary.bin'), 'utf8'), 'independent memory data');
});
