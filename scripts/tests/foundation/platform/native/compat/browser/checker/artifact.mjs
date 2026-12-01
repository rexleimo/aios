import fs from 'node:fs';
import path from 'node:path';
import crypto from 'node:crypto';
import assert from 'node:assert/strict';

const hash = bytes => crypto.createHash('sha256').update(bytes).digest('hex');

// Parent owns build/cutover. Bind its actual fresh production-closure proof.
// Never invokes a builder, accepts an arbitrary binary or treats old652 as current.
export function bindCurrentArtifact(root) {
  const read = file => fs.readFileSync(path.resolve(root, file));
  const aliasFile = '.aios/planning/go-native/native-go125-build.json';
  const aliasBytes = read(aliasFile), alias = JSON.parse(aliasBytes);
  assert.match(alias.proof, /^native-go125-build-[a-zA-Z0-9-]+\.json$/);
  const proofFile = '.aios/planning/go-native/' + alias.proof;
  const proofBytes = read(proofFile), proof = JSON.parse(proofBytes);
  const { proof: ignored, ...projected } = alias;
  assert.deepEqual(projected, proof, 'build pointer must match immutable build proof');
  assert.deepEqual(proof.drift, []);
  assert.ok(proof.records.length >= 2 && proof.records.every(row => row.exitCode === 0 && !row.error));
  assert.equal(proof.verificationEnvironment.GOVERSION, 'go1.25.0');
  for (const input of proof.inputs) assert.equal(hash(read(input.path)), input.sha256, 'fresh build source drift: ' + input.path);
  const binaryFile = 'dist/native/' + (process.platform === 'win32' ? 'aios-native.exe' : 'aios-native');
  const manifestFile = 'dist/native/capabilities.json';
  const manifestBytes = read(manifestFile), manifest = JSON.parse(manifestBytes);
  const binaryHash = hash(read(binaryFile));
  assert.equal(binaryHash, proof.artifact.binarySha256);
  assert.equal(binaryHash, manifest.binarySha256);
  assert.deepEqual(manifest, proof.artifact.manifest);
  const sdk = path.join(proof.verificationEnvironment.GOROOT, 'bin', process.platform === 'win32' ? 'go.exe' : 'go');
  assert.ok(path.isAbsolute(sdk) && fs.statSync(sdk).isFile());
  return {
    permission: 'parent authorized local Go1.25 artifact transition; no live configuration cutover',
    binary: { file: binaryFile, sha256: binaryHash },
    manifest: { file: manifestFile, sha256: hash(manifestBytes), value: manifest },
    alias: { file: aliasFile, sha256: hash(aliasBytes) },
    proof: { file: proofFile, sha256: hash(proofBytes), inputScope: proof.inputScope, observedAt: proof.observedAt },
    productionInputs: proof.inputs,
    sdk: { path: sdk, sha256: hash(fs.readFileSync(sdk)), facts: proof.verificationEnvironment },
    historicalBinary: { sha256: '652ad97596c93c0dbd6341a5634e3481104bc6580094bba632cb2e133a32821b', status: 'historical only, not restored or treated as current-source equivalent' },
  };
}
