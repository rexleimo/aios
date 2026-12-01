// Parent proof interpretation only. No compiler, builder, native command or socket.
import fs from 'node:fs';
import path from 'node:path';
import assert from 'node:assert/strict';
import { root, planning, nativeRoot, binaryFile, load, bind, hash, within, relativeFile, workItemKey } from '../../../../../../../../../.aios/planning/go-native/debug-native-public-files.mjs';

const selectedKeys = ['GoFiles', 'CgoFiles', 'CFiles', 'CXXFiles', 'HFiles', 'SFiles', 'SysoFiles', 'EmbedFiles'];
export function parseGoList(text) {
  const result = [];
  let start = -1, depth = 0, quoted = false, escaped = false;
  for (let index = 0; index < text.length; index++) {
    const char = text[index];
    if (quoted) { if (escaped) escaped = false; else if (char === '\\') escaped = true; else if (char === '"') quoted = false; continue; }
    if (char === '"') { quoted = true; continue; }
    if (char === '{') { if (depth++ === 0) start = index; }
    else if (char === '}' && --depth === 0) { result.push(JSON.parse(text.slice(start, index + 1))); start = -1; }
    else if (depth === 0 && !/\s/u.test(char)) throw Error('non-JSON package list bytes');
  }
  if (depth || quoted || !result.length) throw Error('incomplete compiled package list');
  return result;
}
export function inspectRootBuild() {
  const pointerFile = path.join(planning, 'native-go125-build.json');
  const pointer = load(pointerFile);
  assert.match(pointer.proof, /^native-go125-build-[0-9]+-[a-f0-9]{12}\.json$/u);
  const proofFile = path.join(planning, pointer.proof), proof = load(proofFile);
  const { proof: ignored, ...projection } = pointer;
  assert.deepEqual(projection, proof, 'build pointer/proof mismatch');
  assert.deepEqual(proof.drift, []);
  assert.equal(proof.env.GOTOOLCHAIN, 'go1.25.0');
  assert.equal(proof.env.CGO_ENABLED, '0');
  assert.equal(proof.env.GOWORK, 'off');
  assert.equal(proof.verificationEnvironment.GOVERSION, 'go1.25.0');
  assert.equal(proof.verificationEnvironment.GOHOSTOS, ({ win32: 'windows', linux: 'linux', darwin: 'darwin' })[process.platform]);
  assert.equal(proof.verificationEnvironment.GOHOSTARCH, ({ x64: 'amd64', arm64: 'arm64' })[process.arch]);
  assert.equal(proof.records.length, 2);
  assert.ok(proof.records.every(record => record.exitCode === 0 && !record.error));
  assert.deepEqual(proof.records[0].args, ['version']);
  assert.ok(proof.records[0].stdout.startsWith('go version go1.25.0 '));
  assert.deepEqual(proof.records[1].args, ['packages/aios-native/build.mjs']);
  assert.equal(path.resolve(proof.records[1].cwd), root);
  const inputs = proof.inputs.map(entry => {
    assert.match(entry.sha256, /^[a-f0-9]{64}$/u);
    const actual = bind(relativeFile(root, entry.path));
    return { ...actual, expectedSha256: entry.sha256, matchesBuild: actual.sha256 === entry.sha256 };
  });
  assert.equal(new Set(inputs.map(entry => entry.path)).size, inputs.length);
  for (const file of ['go.mod', 'go.sum', 'build.mjs', 'cmd/aios-native/main.go', 'cmd/aios-native/commands.go', `cmd/aios-native/console_${process.platform === 'win32' ? 'windows' : 'posix'}.go`]) {
    assert.ok(inputs.some(entry => entry.path === path.join(root, 'packages/aios-native', file)), `proof missing production input ${file}`);
  }
  const manifestFile = path.join(nativeRoot, 'capabilities.json'), manifest = load(manifestFile), binary = bind(binaryFile);
  assert.equal(binary.sha256, proof.artifact.binarySha256);
  assert.equal(binary.sha256, manifest.binarySha256);
  assert.deepEqual(manifest, proof.artifact.manifest);
  const dependencies = [];
  for (const dependency of Object.values(manifest.nativeDependencies || {})) {
    const file = relativeFile(nativeRoot, dependency.manifest), fact = bind(file);
    assert.equal(fact.sha256, dependency.manifestSha256); dependencies.push(fact);
    for (const entry of Object.values(load(file).files)) {
      assert.equal(path.basename(entry.name), entry.name);
      const asset = bind(path.join(path.dirname(file), entry.name)); assert.equal(asset.sha256, entry.sha256); dependencies.push(asset);
    }
  }
  const sdkRoot = proof.verificationEnvironment.GOROOT;
  assert.ok(path.isAbsolute(sdkRoot));
  const sdkExecutable = bind(path.join(sdkRoot, 'bin', process.platform === 'win32' ? 'go.exe' : 'go'));
  const staleInputs = inputs.filter(entry => !entry.matchesBuild);
  return { pointer: bind(pointerFile), immutableProof: bind(proofFile), proof, inputs, staleInputs, binary, manifest: { ...bind(manifestFile), value: manifest }, dependencies, sdkExecutable, status: staleInputs.length ? 'STALE_SOURCE_NO_EXECUTION' : 'SOURCE_MATCHES_PROOF_NOT_EXECUTION_PERMISSION' };
}
function equalFacts(actual, expected) {
  const select = rows => rows.map(({ path: file, sha256 }) => ({ path: path.resolve(file), sha256 })).sort((a, b) => a.path.localeCompare(b.path));
  assert.deepEqual(select(actual), select(expected));
}
export function bindExecutionAdmission() {
  const built = inspectRootBuild();
  assert.equal(built.staleInputs.length, 0, 'parent final compiled source is stale');
  const pointerFile = path.join(planning, 'debug-native-permanent-parent-admission.json');
  const pointer = load(pointerFile);
  assert.equal(pointer.authority, 'parent');
  assert.match(pointer.capture, /^debug-native-public-capture-[a-f0-9-]{36}\.json$/u);
  const captureFile = path.join(planning, pointer.capture), capture = load(captureFile);
  assert.equal(bind(captureFile).sha256, pointer.sha256);
  assert.equal(capture.authority, 'parent');
  assert.equal(capture.workItemKey, workItemKey);
  assert.equal(capture.status, 'FINAL_COMPILED_CAPTURE_WITH_LOCAL_FIXTURE_PERMISSION');
  equalFacts([bind(path.join(planning, 'debug-native-permanent-inputs.json'))], [capture.checkerInputs]);
  equalFacts([bind(path.join(planning, 'debug-native-permanent-history-freeze.json'))], [capture.historyFreeze]);
  equalFacts([built.pointer, built.immutableProof, built.binary, built.manifest], capture.artifactBindings);
  equalFacts(built.inputs, capture.productionInputs);
  equalFacts(built.dependencies, capture.nativeDependencies);
  const permission = capture.fixturePermissions;
  assert.equal(permission.copyActualRootBinaryAndDependencies, true);
  assert.equal(permission.executeCopiedNativeOnly, true);
  assert.equal(permission.loopback127001Port0, true);
  assert.equal(permission.syntheticHomeStateCwdAndNoNodePath, true);
  assert.equal(permission.noUserDiagnosticOrDiscovery, true);
  assert.equal(permission.noBuildOrCutover, true);
  assert.equal(capture.greenReceiptRequiredBeforeFirstRun, false);
  if (capture.stageContextReceiptRef !== null) assert.match(capture.stageContextReceiptRef, /^receipt:[a-zA-Z0-9._-]+$/u);
  assert.match(capture.compiledClosure.path, /^debug-native-public-closure-[a-f0-9-]{36}\.json$/u);
  const closureFile = path.join(planning, capture.compiledClosure.path), closure = load(closureFile);
  assert.equal(bind(closureFile).sha256, capture.compiledClosure.sha256);
  assert.equal(closure.authority, 'parent');
  equalFacts([built.immutableProof], [closure.immutableBuildProof]);
  assert.deepEqual(closure.sdkFacts, built.proof.verificationEnvironment);
  const listing = closure.packageList;
  assert.equal(path.resolve(listing.executable), built.sdkExecutable.path);
  assert.deepEqual(listing.args, ['list', '-mod=readonly', '-deps', '-json', './cmd/aios-native']);
  assert.equal(path.resolve(listing.cwd), path.join(root, 'packages/aios-native'));
  assert.equal(listing.exitCode, 0); assert.ok(!listing.error);
  assert.equal(hash(listing.stdout), listing.stdoutSha256);
  const packages = parseGoList(listing.stdout), selected = new Set();
  assert.ok(packages.some(pkg => pkg.Name === 'main' && pkg.ImportPath === 'github.com/rexleimo/aios/packages/aios-native/cmd/aios-native'));
  for (const pkg of packages) {
    assert.ok(!pkg.Error && !(pkg.DepsErrors || []).length && !pkg.Incomplete);
    const allowed = pkg.Module?.Main ? path.join(root, 'packages/aios-native') : pkg.Standard ? closure.sdkFacts.GOROOT : closure.sdkFacts.GOMODCACHE;
    assert.ok(path.isAbsolute(pkg.Dir) && within(allowed, pkg.Dir), `package outside captured compiler roots: ${pkg.ImportPath}`);
    for (const key of selectedKeys) for (const name of pkg[key] || []) selected.add(relativeFile(pkg.Dir, name));
  }
  const compiled = [...selected].sort().map(bind);
  equalFacts(compiled, closure.before); equalFacts(compiled, closure.after);
  equalFacts(built.dependencies, closure.nativeBefore); equalFacts(built.dependencies, closure.nativeAfter);
  for (const input of built.inputs.filter(entry => /\.(?:go|s|c|h|syso|html|json)$/u.test(entry.path))) assert.ok(selected.has(input.path), `compiled closure excludes parent production input ${input.path}`);
  const sdkSuffix = process.platform === 'win32' ? '.exe' : '';
  const toolDir = `${built.proof.verificationEnvironment.GOHOSTOS}_${built.proof.verificationEnvironment.GOHOSTARCH}`;
  const sdkRequired = ['VERSION', `bin/go${sdkSuffix}`, ...['compile', 'link', 'asm'].map(name => `pkg/tool/${toolDir}/${name}${sdkSuffix}`)];
  const sdk = closure.sdkBefore.map(entry => { assert.ok(within(closure.sdkFacts.GOROOT, entry.path)); return bind(entry.path); });
  equalFacts(sdk, closure.sdkBefore); equalFacts(sdk, closure.sdkAfter);
  for (const file of sdkRequired) assert.ok(sdk.some(entry => entry.path === path.join(closure.sdkFacts.GOROOT, file)), `SDK capture lacks ${file}`);
  const metadata = closure.binaryMetadata;
  assert.equal(path.resolve(metadata.executable), built.sdkExecutable.path);
  assert.deepEqual(metadata.args, ['version', '-m', binaryFile]);
  assert.equal(metadata.exitCode, 0); assert.ok(!metadata.error);
  assert.match(metadata.stdout.split(/\r?\n/u)[0], /:\s+go1\.25\.0$/u);
  assert.ok(metadata.stdout.includes('github.com/rexleimo/aios/packages/aios-native/cmd/aios-native'));
  return { ...built, capture: bind(captureFile), admissionPointer: bind(pointerFile), closure: bind(closureFile), compiled, sdk, permissions: permission, stageContextReceiptRef: capture.stageContextReceiptRef, actualSdkMetadata: metadata };
}
export function executionBindings(admission) {
  return [admission.pointer, admission.immutableProof, admission.binary, admission.manifest, ...admission.inputs, ...admission.dependencies, admission.sdkExecutable, admission.capture, admission.admissionPointer, admission.closure, ...admission.compiled, ...admission.sdk];
}
