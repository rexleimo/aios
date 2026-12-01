import path from 'node:path';
import assert from 'node:assert/strict';
import {domain, planning, root, read, filesUnder, verifyBinding, digest, bind, sha, inside} from './artifact.mjs';

export function verifyOracleArchive(archive, originals, origin) {
  assert.deepEqual(Object.keys(archive).sort(), ['kind', 'origin', 'sources']);
  assert.equal(archive.kind, 'aios.surfaces.public-oracle-sources.v1'); assert.deepEqual(archive.origin, origin);
  assert.equal(originals.kind, 'aios.surfaces.public-input-seal.v1');
  assert.deepEqual(archive.sources.map(({sourcePath, sha256, bytes}) => ({path: sourcePath, sha256, bytes})),
    originals.originalNodeSources.map(({path: file, sha256, bytes}) => ({path: file, sha256, bytes})), 'original oracle provenance changed');
  assert.equal(new Set(archive.sources.map(row => row.sourcePath)).size, originals.originalNodeSources.length);
  for (const row of archive.sources) {
    assert.deepEqual(Object.keys(row).sort(), ['base64', 'bytes', 'sha256', 'sourcePath']);
    assert.ok(row.sourcePath.startsWith('scripts/')); inside(root, row.sourcePath);
    const raw = Buffer.from(row.base64, 'base64'); assert.equal(raw.toString('base64'), row.base64);
    assert.equal(raw.length, row.bytes); assert.equal(sha(raw), row.sha256, 'archived oracle bytes changed');
  }
  return archive.sources;
}
export function oracleSnapshot() {
  const inputs = read(path.join(planning, 'surfaces-native-public-archived-inputs.json'));
  assert.equal(path.resolve(root, inputs.oracleArchive.path), path.join(domain, 'fixtures/oracle-sources.json'));
  assert.equal(path.resolve(root, inputs.originalInputSeal.path), path.join(planning, 'surfaces-native-public-inputs.json'));
  const archive = read(verifyBinding(inputs.oracleArchive).path), originals = read(verifyBinding(inputs.originalInputSeal).path);
  assert.deepEqual(inputs.originalNodeSources, originals.originalNodeSources, 'original19 metadata changed');
  return {archive: bind(inputs.oracleArchive.path), origin: bind(inputs.originalInputSeal.path),
    sources: verifyOracleArchive(archive, originals, inputs.originalInputSeal)};
}

export function protectedInputs() {
  const inputFile = path.join(planning, 'surfaces-native-public-archived-inputs.json'), historyFile = path.join(planning, 'surfaces-native-public-history.json');
  const inputs = read(inputFile), history = read(historyFile);
  assert.equal(inputs.kind, 'aios.surfaces.public-input-seal.v1'); assert.equal(history.kind, 'aios.surfaces.public-history-seal.v1');
  const actual = filesUnder(domain).map(file => path.relative(root, file).split(path.sep).join('/')).sort();
  assert.deepEqual(actual, inputs.permanentFiles.map(row => row.path).sort(), 'permanent checker/fixture file-set changed');
  const records = inputs.permanentFiles.map(verifyBinding), oracle = oracleSnapshot();
  const previous = [...inputs.priorPreparationOutputs, inputs.beforeimages, inputs.calibration, inputs.sourceOrigins, inputs.amendmentBaseline].map(verifyBinding);
  const historical = history.frozenFiles.map(verifyBinding);
  // 中文注释：保护的是显式历史记录，不扫描未来 parent capture 前缀，也不锁其他域的测试。
  return {inputSeal: bind(inputFile), historySeal: bind(historyFile),
    recordsDigest: digest(records), historyDigest: digest(historical), permanentFiles: inputs.permanentFiles.length,
    oracleArchive: oracle.archive, oracleOrigin: oracle.origin, oracleDigest: digest(oracle.sources), priorPreparationDigest: digest(previous),
    originalNodeSources: oracle.sources.length, frozenFiles: historical.length, gatewayAdditionsDisclosed: history.foreignGatewayAdditions.length};
}
