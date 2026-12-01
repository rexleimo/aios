import fs from 'node:fs';
import path from 'node:path';
import crypto from 'node:crypto';
import assert from 'node:assert/strict';

export const domain = import.meta.dirname;
export const root = path.resolve(domain, '../../../../../../..');
export const planning = path.join(root, '.aios/planning/go-native');
export const approvedTemp = 'C:/Users/Administrator/AppData/Local/Temp/opencode';
export const sha = bytes => crypto.createHash('sha256').update(bytes).digest('hex');
export const read = file => JSON.parse(fs.readFileSync(file, 'utf8'));
export function bind(file) {
  const absolute = path.resolve(root, file), stat = fs.lstatSync(absolute);
  assert.ok(stat.isFile() && !stat.isSymbolicLink(), 'regular file required: ' + file);
  assert.equal(fs.realpathSync(absolute).toLowerCase(), absolute.toLowerCase(), 'redirected file: ' + file);
  const bytes = fs.readFileSync(absolute);
  return {path: absolute, bytes: bytes.length, sha256: sha(bytes)};
}
export function inside(base, relative) {
  assert.ok(typeof relative === 'string' && relative && !relative.includes('\0') && !path.win32.isAbsolute(relative) && !path.posix.isAbsolute(relative));
  const file = path.resolve(base, relative), delta = path.relative(base, file);
  assert.ok(delta && !delta.startsWith('..') && !path.isAbsolute(delta), 'path escape');
  return file;
}
export function verifyBinding(row) {
  const current = bind(row.path); assert.equal(current.sha256, row.sha256, 'hash drift: ' + row.path);
  if (row.bytes !== undefined) assert.equal(current.bytes, row.bytes, 'size drift: ' + row.path);
  return current;
}
export function filesUnder(directory) {
  return fs.readdirSync(directory, {withFileTypes: true}).flatMap(entry => {
    const file = path.join(directory, entry.name);
    assert.ok(!entry.isSymbolicLink(), 'symlink in authenticated tree');
    return entry.isDirectory() ? filesUnder(file) : entry.isFile() ? [file] : assert.fail('nonregular input');
  }).sort();
}
export const digest = rows => sha(JSON.stringify(rows));
const normalized = rows => rows.map(row => ({path: path.resolve(root, row.path), sha256: row.sha256})).sort((a, b) => a.path.localeCompare(b.path));
export function verifyRecords(rows) {
  assert.ok(Array.isArray(rows) && rows.length);
  assert.equal(new Set(rows.map(row => path.resolve(root, row.path).toLowerCase())).size, rows.length, 'duplicate authenticated path');
  return rows.map(verifyBinding);
}

function selectedInputs(capture, sdkFacts, command) {
  const list = capture.packageList;
  assert.equal(list.exitCode, 0); assert.equal(sha(list.stdout), list.stdoutSha256);
  assert.deepEqual(list.args, ['list', '-mod=readonly', '-deps', '-json', './cmd/' + command]);
  assert.equal(path.resolve(list.cwd), path.join(root, 'packages/aios-native'));
  assert.equal(path.resolve(list.executable), path.join(sdkFacts.GOROOT, 'bin/go.exe'));
  const packages = list.stdout.trim().split(/\r?\n(?=\{\r?\n)/u).map(text => JSON.parse(text));
  const paths = new Set(), mainSelected = new Set();
  assert.ok(packages.some(pkg => pkg.Name === 'main' && pkg.Module?.Main && path.resolve(pkg.Dir) === path.join(root, 'packages/aios-native/cmd', command)), 'actual command main package absent');
  for (const pkg of packages) {
    assert.ok(!pkg.Error && !pkg.Incomplete && !(pkg.DepsErrors || []).length, 'incomplete compiled package');
    const allowed = pkg.Module?.Main ? path.join(root, 'packages/aios-native') : pkg.Standard ? sdkFacts.GOROOT : sdkFacts.GOMODCACHE;
    assert.ok(path.isAbsolute(pkg.Dir) && path.resolve(pkg.Dir).toLowerCase().startsWith(path.resolve(allowed).toLowerCase() + path.sep), 'compiled package outside admitted roots');
    for (const key of ['GoFiles', 'CgoFiles', 'CFiles', 'CXXFiles', 'HFiles', 'SFiles', 'SysoFiles', 'EmbedFiles'])
      for (const name of pkg[key] || []) {const file = inside(pkg.Dir, name); paths.add(file); if (pkg.Module?.Main) mainSelected.add(file);}
    const declaredGo = [...(pkg.GoFiles || []), ...(pkg.CgoFiles || []), ...(pkg.IgnoredGoFiles || [])].filter(name => !name.endsWith('_test.go')).sort();
    const actualGo = fs.readdirSync(pkg.Dir).filter(name => name.endsWith('.go') && !name.endsWith('_test.go')).sort();
    assert.deepEqual(actualGo, declaredGo, 'compiled package Go file-set drift: ' + pkg.ImportPath);
    if (pkg.EmbedPatterns?.length) {
      const embedded = new Set();
      for (const declared of pkg.EmbedPatterns) {
        const all = declared.startsWith('all:'), pattern = all ? declared.slice(4) : declared;
        for (const found of fs.globSync(pattern, {cwd: pkg.Dir})) {
          const absolute = path.join(pkg.Dir, found), stat = fs.lstatSync(absolute);
          assert.ok(!stat.isSymbolicLink(), 'embed symlink');
          const candidates = stat.isDirectory() ? filesUnder(absolute) : [absolute];
          for (const file of candidates) {
            const relative = path.relative(pkg.Dir, file).split(path.sep).join('/');
            if (all || relative.split('/').every(part => !part.startsWith('.') && !part.startsWith('_'))) embedded.add(relative);
          }
        }
      }
      assert.deepEqual([...embedded].sort(), [...pkg.EmbedFiles].sort(), 'embedded asset set drift');
    }
  }
  assert.deepEqual([...paths].sort(), capture.before.map(row => path.resolve(row.path)).sort(), 'actual compiled closure omitted/extra path');
  assert.deepEqual(normalized(capture.before), normalized(capture.after), 'historical compiled closure was unstable');
  return {mainSelected, records: verifyRecords(capture.before)};
}
function verifyMetadata(metadata, sdkFacts, binary) {
  assert.equal(metadata.exitCode, 0); assert.equal(sha(metadata.stdout), metadata.stdoutSha256);
  assert.deepEqual(metadata.args, ['version', '-m', binary]);
  assert.equal(path.resolve(metadata.executable), path.join(sdkFacts.GOROOT, 'bin/go.exe'));
  assert.match(metadata.stdout.split(/\r?\n/u)[0], /:\s+go1\.25\.0$/u);
}
export function verifyCompiled(closure, proof) {
  const built = read(proof), install = path.join(root, 'dist/native');
  assert.equal(closure.authority, 'parent'); assert.deepEqual(closure.sdkFacts, built.verificationEnvironment);
  assert.equal(verifyBinding(closure.immutableBuildProof).sha256, bind(proof).sha256);
  const core = selectedInputs(closure, closure.sdkFacts, 'aios-native');
  const mainSelected = new Set(core.mainSelected), records = new Map(core.records.map(row => [row.path, row]));
  verifyMetadata(closure.binaryMetadata, closure.sdkFacts, path.join(install, 'aios-native.exe'));
  // Parent captures one actual compiled closure per registry artifact, in this same admitted document.
  // No companion is required before the registry declares one. Same-module cmd name follows executable basename.
  const artifacts = built.artifact.manifest.artifacts || {}, captures = closure.artifacts || {};
  assert.deepEqual(Object.keys(captures).sort(), Object.keys(artifacts).sort(), 'registry artifact compiled closure missing/extra');
  for (const [key, artifact] of Object.entries(artifacts)) {
    const binary = inside(install, artifact.file), command = path.basename(binary, '.exe');
    assert.match(command, /^[a-z][a-z0-9-]*$/u); assert.equal(path.extname(binary), '.exe');
    assert.equal(bind(binary).sha256, artifact.sha256);
    const capture = captures[key], selected = selectedInputs(capture, closure.sdkFacts, command);
    verifyMetadata(capture.binaryMetadata, closure.sdkFacts, binary);
    for (const file of selected.mainSelected) mainSelected.add(file);
    for (const record of selected.records) {
      if (records.has(record.path)) assert.deepEqual(records.get(record.path), record, 'artifact closure disagrees with core/shared input');
      records.set(record.path, record);
    }
  }
  const drivers = verifyRecords(closure.buildDriverBefore);
  assert.deepEqual(normalized(closure.buildDriverBefore), normalized(closure.buildDriverAfter));
  const metadata = new Set([...drivers.map(row => row.path), path.join(root, 'packages/aios-native/go.mod'), path.join(root, 'packages/aios-native/go.sum')]);
  assert.deepEqual([...mainSelected].sort(), built.inputs.map(row => path.resolve(root, row.path)).filter(file => !metadata.has(file)).sort(), 'Go main/build input closure disagrees');
  assert.deepEqual(normalized(closure.nativeBefore), normalized(closure.nativeAfter)); verifyRecords(closure.nativeBefore);
  assert.deepEqual(normalized(closure.sdkBefore), normalized(closure.sdkAfter));
  return [...records.values()].sort((a, b) => a.path.localeCompare(b.path));
}

function runtimeFiles(manifest) {
  const install = path.join(root, 'dist/native'), members = new Map();
  const add = (relative, expected) => {
    const file = inside(install, relative), value = bind(file);
    if (expected) assert.equal(value.sha256, expected, 'runtime artifact hash');
    members.set(file, value); return file;
  };
  add('aios-native.exe', manifest.binarySha256); add('capabilities.json');
  function dependencies(declarations = {}) {
    for (const declaration of Object.values(declarations)) {
      const file = add(declaration.manifest, declaration.manifestSha256), data = read(file);
      assert.ok(data.files && Object.keys(data.files).length, 'empty dependency manifest');
      for (const item of Object.values(data.files)) {
        assert.equal(path.basename(item.name), item.name); assert.ok(!/[\\/:\0]/u.test(item.name));
        add(path.relative(install, path.join(path.dirname(file), item.name)), item.sha256);
      }
    }
  }
  dependencies(manifest.nativeDependencies);
  // 中文注释：只复制当前注册表声明的伴随物。当前没有 companion 不阻断既有 core 的行为 RED。
  for (const artifact of Object.values(manifest.artifacts || {})) {
    add(artifact.file, artifact.sha256);
    for (const key of ['sourceManifest', 'assetManifest']) if (artifact[key]) add(artifact[key], artifact[key + 'Sha256']);
    dependencies(artifact.nativeDependencies);
  }
  return [...members.values()].sort((a, b) => a.path.localeCompare(b.path));
}

export function admitCurrent() {
  assert.equal(process.platform, 'win32', 'current parent proof admits Windows only'); assert.equal(process.arch, 'x64');
  assert.equal(process.version, 'v24.16.0'); assert.equal(process.versions.icu, '78.3'); assert.equal(process.versions.unicode, '17.0');
  const admissionFile = path.join(planning, 'surfaces-native-public-parent-admission.json'), admission = read(admissionFile);
  validateAdmissionShape(admission);
  assert.equal(admission.kind, 'aios.surfaces.public-parent-admission.v1'); assert.equal(admission.status, 'ADMITTED');
  verifyBinding(admission.inputSeal); verifyBinding(admission.historySeal);
  assert.equal(path.resolve(root, admission.inputSeal.path), path.join(planning, 'surfaces-native-public-archived-inputs.json'));
  assert.equal(path.resolve(root, admission.historySeal.path), path.join(planning, 'surfaces-native-public-history.json'));
  assert.equal(verifyBinding(admission.node).sha256, bind(process.execPath).sha256, 'current Node identity mismatch');
  const pointerFile = path.join(planning, 'native-go125-build.json'), pointer = read(pointerFile);
  assert.match(pointer.proof, /^native-go125-build-\d+-[a-f0-9]{12}\.json$/u);
  const proofFile = inside(planning, pointer.proof), proof = read(proofFile);
  const {proof: ignored, ...projected} = pointer; assert.deepEqual(projected, proof);
  assert.equal(verifyBinding(admission.buildProof).sha256, bind(proofFile).sha256, 'parent has not admitted current source/build cohort');
  assert.deepEqual(proof.drift, []); assert.equal(proof.verificationEnvironment.GOVERSION, 'go1.25.0');
  assert.deepEqual(proof.env, {GOTOOLCHAIN: 'go1.25.0', CGO_ENABLED: '0', GOWORK: 'off'});
  assert.ok(proof.records.length >= 2 && proof.records.every(row => row.exitCode === 0 && !row.error));
  const source = verifyRecords(proof.inputs);
  for (const relative of ['go.mod', 'go.sum', 'build.mjs', 'cmd/aios-native/main.go', 'cmd/aios-native/cli/dispatch.go'])
    assert.ok(source.some(row => row.path === path.join(root, 'packages/aios-native', relative)), 'missing production root input');
  const closurePointerFile = path.join(planning, 'native-compiled-closure-latest.json'), closurePointer = read(closurePointerFile);
  assert.equal(bind(inside(planning, closurePointer.closure.path)).sha256, admission.compiledClosure.sha256, 'current compiled pointer not admitted');
  assert.equal(closurePointer.binarySHA256, proof.artifact.binarySha256);
  const closure = read(verifyBinding(admission.compiledClosure).path), compiled = verifyCompiled(closure, proofFile);
  assert.equal(verifyBinding(closure.sdkInventory).sha256, admission.sdkInventory.sha256);
  const sdkRecord = read(verifyBinding(admission.sdkInventory).path), sdkRoot = proof.verificationEnvironment.GOROOT;
  assert.deepEqual(sdkRecord.files.map(row => path.resolve(row.path)).sort(), filesUnder(sdkRoot), 'SDK file-set drift');
  const sdk = verifyRecords(sdkRecord.files);
  assert.deepEqual(normalized(closure.sdkBefore), normalized(sdkRecord.files), 'SDK capture differs from explicit inventory');
  assert.ok(sdk.some(row => row.path === path.join(sdkRoot, 'bin/go.exe')) && sdk.some(row => path.basename(row.path) === 'compile.exe'));
  const manifest = read(path.join(root, 'dist/native/capabilities.json'));
  assert.deepEqual(manifest, proof.artifact.manifest); assert.ok(manifest.commands.includes('cli') && manifest.commands.includes('capabilities'));
  const runtime = runtimeFiles(manifest); assert.equal(bind(path.join(root, 'dist/native/aios-native.exe')).sha256, proof.artifact.binarySha256);
  assert.deepEqual(normalized(closure.nativeBefore), normalized(runtime.filter(row => !['aios-native.exe', 'capabilities.json'].includes(path.basename(row.path)))), 'artifact/dependency closure differs from parent capture');
  const capabilities = Object.fromEntries(Object.entries(manifest).filter(([key]) => !['binarySha256', 'nativeDependencies', 'artifacts'].includes(key)));
  return {admission: bind(admissionFile), pointer: bind(pointerFile), closurePointer: bind(closurePointerFile), proof: bind(proofFile), manifest, capabilities, runtime, sdkRoot,
    seals: {source: digest(source), compiled: digest(compiled), sdk: digest(sdk), runtime: digest(runtime), node: bind(process.execPath).sha256},
    counts: {source: source.length, compiled: compiled.length, sdk: sdk.length}, go: path.join(sdkRoot, 'bin/go.exe')};
}

export function cloneRuntime(admission, sandbox) {
  const install = path.join(sandbox, 'install'), original = path.join(root, 'dist/native');
  const copied = admission.runtime.map(row => {
    verifyBinding(row); const relative = path.relative(original, row.path), target = inside(install, relative);
    fs.mkdirSync(path.dirname(target), {recursive: true}); fs.copyFileSync(row.path, target, fs.constants.COPYFILE_EXCL);
    const value = bind(target); assert.equal(value.sha256, row.sha256, 'clone bytes mismatch'); return value;
  });
  return {binary: path.join(install, 'aios-native.exe'), install, copied};
}

export function validateAdmissionShape(value) {
  const schema = read(path.join(domain, 'contract.json'));
  assert.ok(value && typeof value === 'object' && !Array.isArray(value));
  assert.deepEqual(Object.keys(value).sort(), [...schema.required].sort(), 'unknown or missing parent admission field');
  assert.equal(value.kind, schema.properties.kind.const); assert.equal(value.status, schema.properties.status.const);
  for (const key of schema.required.filter(name => !['kind', 'status'].includes(name))) {
    const row = value[key]; assert.ok(row && typeof row === 'object' && !Array.isArray(row));
    assert.deepEqual(Object.keys(row).sort(), ['bytes', 'path', 'sha256']); assert.equal(typeof row.path, 'string'); assert.ok(row.path);
    assert.match(row.sha256, /^[a-f0-9]{64}$/u); assert.ok(Number.isSafeInteger(row.bytes) && row.bytes >= 0);
  }
}
