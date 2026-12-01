import fs from 'node:fs';
import path from 'node:path';
import crypto from 'node:crypto';
import { fileURLToPath } from 'node:url';
import { resolveNativeRuntime } from '../../../../../../../../scripts/lib/foundation/platform/native-runtime.mjs';

export const root = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '../../../../../../../..');
export const sha = (v) => crypto.createHash('sha256').update(v).digest('hex');
export const canonical = (v) => JSON.stringify(v);
export function stamp(file) {
  const absolute = path.resolve(root, file);
  if (!fs.lstatSync(absolute).isFile()) throw new Error(`regular file required: ${file}`);
  const raw = fs.readFileSync(absolute);
  return { path: file, bytes: raw.length, sha256: sha(raw) };
}
export function inventory(dir, prefix = dir) {
  const output = [];
  for (const entry of fs.readdirSync(path.resolve(root, dir), { withFileTypes: true })) {
    const p = path.join(dir, entry.name);
    if (entry.isDirectory()) output.push(...inventory(p, prefix));
    else if (entry.isFile()) output.push({ ...stamp(p), path: path.relative(path.resolve(root, prefix), path.resolve(root, p)).replaceAll('\\', '/') });
    else throw new Error(`nonregular guard member ${p}`);
  }
  return output.sort((a, b) => a.path.localeCompare(b.path));
}
const parse = (p) => JSON.parse(fs.readFileSync(path.resolve(root, p), 'utf8'));
const need = (condition, text) => { if (!condition) throw new Error(text); };
export function guard() {
  const pointerPath = '.aios/planning/go-native/native-go125-build.json';
  const pointer = parse(pointerPath);
  need(/^native-go125-build-\d+-[a-f0-9]{12}\.json$/.test(pointer.proof || ''), 'immutable build proof required');
  const proofPath = path.posix.join('.aios/planning/go-native', pointer.proof);
  const proof = parse(proofPath);
  const { proof: ignored, ...withoutPointer } = pointer;
  need(canonical(proof) === canonical(withoutPointer), 'build pointer differs from immutable proof');
  need(proof.verificationEnvironment?.GOVERSION === 'go1.25.0' && proof.env?.GOWORK === 'off'
    && proof.env?.CGO_ENABLED === '0', 'parent Go1.25 build facts required');
  need(proof.drift?.length === 0 && proof.records?.length >= 2 && proof.records.every((r) => r.exitCode === 0 && !r.error), 'successful drift-free build required');
  need(Array.isArray(proof.inputs) && proof.inputs.length > 50, 'actual production closure missing');
  for (const n of ['packages/aios-native/go.mod', 'packages/aios-native/go.sum', 'packages/aios-native/build.mjs',
    'packages/aios-native/cmd/aios-native/main.go', 'packages/aios-native/cmd/aios-native/cli/dispatch.go']) {
    need(proof.inputs.some((i) => i.path === n), `missing production input ${n}`);
  }
  const sourceClosure = proof.inputs.map((s) => {
    const actual = stamp(s.path); need(actual.sha256 === s.sha256, `production source drift ${s.path}`); return actual;
  });
  const binary = resolveNativeRuntime(root, { command: 'cli' });
  need(binary, 'canonical native selector rejected CLI/runtime dependency bundle');
  need(stamp(binary).sha256 === proof.artifact?.binarySha256, 'binary/build proof mismatch');
  const manifestPath = 'dist/native/capabilities.json';
  const capabilities = parse(manifestPath);
  need(canonical(capabilities) === canonical(proof.artifact.manifest), 'full capabilities/build mismatch');
  const runtimeFiles = [stamp(binary), stamp(manifestPath)];
  for (const dep of Object.values(capabilities.nativeDependencies || {})) {
    const manifest = path.join('dist/native', dep.manifest);
    need(stamp(manifest).sha256 === dep.manifestSha256, 'dependency manifest drift');
    runtimeFiles.push(stamp(manifest));
    for (const item of Object.values(parse(manifest).files || {})) {
      need(typeof item.name === 'string' && !/[/\\:\0]/.test(item.name), 'unsafe dependency payload name');
      const file = path.join(path.dirname(manifest), item.name);
      need(stamp(file).sha256 === item.sha256, `runtime dependency drift ${item.name}`);
      runtimeFiles.push(stamp(file));
    }
  }
  const sdkRoot = proof.verificationEnvironment.GOROOT;
  const sdkFiles = inventory(sdkRoot);
  need(sdkFiles.length > 100, 'actual Go SDK inventory missing');
  const moduleFiles = inventory('packages/aios-native');
  return { binary, pointer: stamp(pointerPath), proof: stamp(proofPath), sourceClosure,
    sdkRoot, sdkFiles, moduleFiles, runtimeFiles, capabilities,
    seals: { sources: sha(canonical(sourceClosure)), sdk: sha(canonical(sdkFiles)), module: sha(canonical(moduleFiles)),
      runtime: sha(canonical(runtimeFiles)), proof: stamp(proofPath).sha256 } };
}
export function unchanged(before, after) { return canonical(before.seals) === canonical(after.seals)
  && before.pointer.sha256 === after.pointer.sha256; }
export function copyRuntime(before, box) {
  const copied = before.runtimeFiles.map((file) => {
    const absolute = path.resolve(root, file.path);
    const rel = path.relative(path.join(root, 'dist/native'), absolute);
    need(rel && !rel.startsWith('..') && !path.isAbsolute(rel), 'runtime file outside native bundle');
    const target = path.join(box.install, rel);
    fs.mkdirSync(path.dirname(target), { recursive: true }); fs.copyFileSync(absolute, target);
    need(stamp(target).sha256 === file.sha256, 'copied runtime differs');
    return { path: target, originalPath: file.path, sha256: file.sha256 };
  });
  return { binary: path.join(box.install, path.basename(before.binary)), copied };
}
export function copiedUnchanged(bundle) { return bundle.copied.every((f) => stamp(f.path).sha256 === f.sha256); }
export function authorization() {
  const file = '.aios/planning/go-native/team-native-permanent-freeze.json';
  const seal = parse(file);
  need(seal.kind === 'team-native-permanent-test-freeze', 'permanent test freeze required');
  const records = [...seal.permanentFiles, ...seal.frozenInputs].map((s) => {
    const actual = stamp(s.path); need(actual.sha256 === s.sha256, `checker/frozen artifact drift ${s.path}`); return actual;
  });
  return { freeze: stamp(file), records, sha256: sha(canonical(records)),
    note: 'Input evidence seal only; no previous GREEN receipt or new user approval required.' };
}
