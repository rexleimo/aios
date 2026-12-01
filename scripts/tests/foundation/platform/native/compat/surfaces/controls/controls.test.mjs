import fs from 'node:fs';
import path from 'node:path';
import assert from 'node:assert/strict';
import {randomUUID} from 'node:crypto';
import {pathToFileURL} from 'node:url';
import test, {after} from 'node:test';
import {approvedTemp, bind, read, planning, domain, root, sha, verifyRecords, verifyBinding, cloneRuntime, validateAdmissionShape, verifyCompiled} from '../artifact.mjs';
import {fixtureContract, expectedValue, inventory, evaluatePublic, finalOutcome, publicArgs} from '../outcome.mjs';
import {runOwned, isolatedEnv, prepareEnvironment} from '../process/run.mjs';
import {protectedInputs, oracleSnapshot, verifyOracleArchive} from '../history.mjs';

const observations = [], boxes = [];
function setup() {
  const box = fs.mkdtempSync(path.join(approvedTemp, 'surfaces-native-public-control-'));
  for (const name of ['workspace', 'home', 'state']) fs.mkdirSync(path.join(box, name));
  prepareEnvironment(box); boxes.push({path: box, joined: true, removed: false}); return box;
}
function dispose(box) {
  const record = boxes.find(row => row.path === box); assert.ok(record.joined, 'no deletion without join');
  fs.rmSync(box, {recursive: true}); record.removed = !fs.existsSync(box); assert.ok(record.removed);
}
async function capture(mode, box, timeoutMs = 15000) {
  const owner = boxes.find(row => row.path === box); owner.joined = false;
  const result = await runOwned(process.execPath, [path.join(import.meta.dirname, 'child.mjs'), mode, path.join(box, 'workspace')],
    {sandbox: box, cwd: path.join(box, 'workspace'), env: isolatedEnv(box), timeoutMs});
  owner.joined = result.joined && result.readersClosed;
  observations.push({control: mode, ...result, productionExecuted: false}); assert.ok(owner.joined); return result;
}
after(() => {
  for (const box of boxes) if (!box.removed && box.joined) dispose(box.path);
  const file = path.join(planning, 'surfaces-native-public-archived-controls-' + randomUUID() + '.json');
  fs.writeFileSync(file, JSON.stringify({kind: 'aios.surfaces.public-controls.v1', observations, boxes, nativeExecuted: false,
    actualPublicREDObserved: false, acceptance: 'checker controls only; source oracle calibration separate; no synthetic production proof accepted'}, null, 2) + '\n', {flag: 'wx'});
  assert.ok(boxes.every(row => row.joined && row.removed));
});

test('fixture is exact original322 input and independently calibrated Node JSON', () => {
  const draft = read(path.join(planning, 'surfaces-native-public-fixture-draft.json')), fixture = fixtureContract();
  assert.deepEqual(fixture, draft);
  const original = read(path.join(planning, 'surfaces-native-test-cases.json')).cases.find(row => row.id === fixture.id);
  assert.deepEqual(fixture.files, original.arrange.files);
  for (const row of fixture.files) assert.equal(sha(Buffer.from(row.state.base64, 'base64')), row.state.sha256);
  assert.equal(fixture.expected.landings[0].servers[0].fingerprint, sha('{"args":["x"],"command":"inert"}'));
});
test('sealed own checker and explicit original history allow new capture-prefix records', () => {
  const before = protectedInputs(), file = path.join(planning, 'surfaces-native-public-archived-control-disclosure-' + randomUUID() + '.json');
  try {
    fs.writeFileSync(file, '{"controlOnly":true}\n', {flag: 'wx'});
    assert.deepEqual(protectedInputs(), before);
    assert.ok(before.permanentFiles > 0 && before.originalNodeSources > 0 && before.frozenFiles > 0);
  } finally {if (fs.existsSync(file)) fs.unlinkSync(file);}
});
test('one positive invocation with no expectation, binary or phase argument', () => {
  const argv = publicArgs('C:\\fixture workspace');
  assert.deepEqual(argv, ['cli', 'mcp', 'list', '--client', 'claude', '--scope', 'home', '--file', 'C:\\fixture workspace\\config.json', '--ledger-dir', 'C:\\fixture workspace\\ledger', '--json']);
  for (const forbidden of ['phase', 'binary', 'expected', 'previousGreenReceipt']) {
    const value = {kind: 'aios.surfaces.public-parent-admission.v1', status: 'ADMITTED', [forbidden]: 'forged'};
    assert.throws(() => validateAdmissionShape(value));
  }
});
test('actual current parent compiled/SDK facts validate read-only; wrong proof hash rejects as infrastructure', () => {
  const pointer = read(path.join(planning, 'native-go125-build.json')), proof = path.join(planning, pointer.proof);
  const closurePointer = read(path.join(planning, 'native-compiled-closure-latest.json'));
  const closureFile = path.join(planning, closurePointer.closure.path), closure = read(closureFile);
  assert.equal(bind(closureFile).sha256, closurePointer.closure.sha256);
  assert.equal(bind(path.join(root, 'dist/native/aios-native.exe')).sha256, pointer.artifact.binarySha256);
  const compiled = verifyCompiled(closure, proof); assert.equal(compiled.length, closurePointer.compiledInputs);
  const sdk = verifyRecords(read(closure.sdkInventory.path).files); assert.equal(sdk.length, closurePointer.sdkInputs);
  const wrong = structuredClone(closure); wrong.immutableBuildProof.sha256 = '0'.repeat(64); assert.throws(() => verifyCompiled(wrong, proof));
  observations.push({control: 'READ_ONLY_CURRENT_PARENT_COHORT', immutableBuildProof: bind(proof), compiledClosure: bind(closureFile),
    compiledInputs: compiled.length, sdkInputs: sdk.length, productionExecuted: false, runtimeAcceptance: false});
});
test('actual correct transport control reaches positive assertions without being production evidence', async () => {
  const box = setup(), workspace = path.join(box, 'workspace'), before = inventory(workspace);
  const run = await capture('correct-control', box);
  assert.equal(evaluatePublic(run, workspace, before, inventory(workspace)).code, 0);
  assert.ok(run.totalProcesses >= 2 && run.admitted && run.ownerPID !== run.targetPID && Number.isInteger(run.targetPID));
  dispose(box);
});
for (const mode of ['wrong-output', 'leak', 'public-fail']) test('actual completed ' + mode + ' is behavior1', async () => {
  const box = setup(), workspace = path.join(box, 'workspace'), before = inventory(workspace);
  const run = await capture(mode, box); assert.equal(evaluatePublic(run, workspace, before, inventory(workspace)).code, 1);
  dispose(box);
});
test('actual completed output cannot hide read-only state mutation', async () => {
  const box = setup(), workspace = path.join(box, 'workspace'), before = inventory(workspace);
  const run = await capture('correct-control', box); fs.writeFileSync(path.join(workspace, 'unexpected-lock'), 'effect');
  assert.equal(evaluatePublic(run, workspace, before, inventory(workspace)).code, 1); dispose(box);
});
test('actual core is copied byte-for-byte but never executed; corrupt/missing clone is infrastructure2', () => {
  const box = setup(), file = path.join(root, 'dist/native/aios-native.exe');
  const proof = read(path.join(planning, 'native-go125-build.json')); assert.equal(bind(file).sha256, proof.artifact.binarySha256);
  const clone = cloneRuntime({runtime: [bind(file)]}, box); verifyRecords(clone.copied);
  const fd = fs.openSync(clone.binary, 'r+'); fs.writeSync(fd, Buffer.from('wrong'), 0, 5, 0); fs.closeSync(fd);
  assert.throws(() => verifyRecords(clone.copied)); fs.unlinkSync(clone.binary); assert.throws(() => verifyBinding(clone.copied[0]));
  assert.equal(finalOutcome({code: 1, result: 'RED'}, ['clone/hash/missing'], {joined: true, removed: true}).code, 2); dispose(box);
});
test('real changed input and duplicate/missing identity records reject before dispatch', () => {
  const box = setup(), file = path.join(box, 'input'); fs.writeFileSync(file, 'original'); const row = bind(file);
  verifyRecords([row]); fs.writeFileSync(file, 'changed'); assert.throws(() => verifyRecords([row]));
  assert.throws(() => verifyRecords([row, row])); fs.unlinkSync(file); assert.throws(() => verifyRecords([row])); dispose(box);
});
test('owned descendants/readers join on timeout; separate owned sentinel remains alive', async () => {
  const tree = setup(), sentinel = setup();
  const settled = await Promise.allSettled([capture('tree', tree, 1200), capture('sentinel', sentinel, 10000)]);
  for (const row of settled) assert.equal(row.status, 'fulfilled');
  const failed = settled[0].value, live = settled[1].value;
  assert.ok(failed.timedOut && failed.jobJoined && failed.primaryJoined && failed.totalProcesses >= 3);
  const descendant = read(path.join(tree, 'workspace/grandchild-started'));
  assert.ok(descendant.pid !== failed.ownerPID && descendant.parentPID === failed.targetPID);
  assert.equal(live.stdout, 'sentinel-alive\n'); assert.equal(live.exitCode, 0);
  assert.equal(evaluatePublic(failed, path.join(tree, 'workspace'), [], []).code, 2);
  dispose(tree); dispose(sentinel);
});
test('actual output overflow is infrastructure2 with whole Job joined', async () => {
  const box = setup(), run = await capture('overflow', box);
  assert.ok(run.outputLimit); assert.equal(evaluatePublic(run, path.join(box, 'workspace'), [], []).code, 2); dispose(box);
});
test('real stdin EOF/readers settle; unknown cleanup overrides a behavior RED to infrastructure2', async () => {
  const box = setup(), run = await capture('eof', box); assert.equal(run.stdout, 'EOF\n');
  assert.equal(finalOutcome({code: 1, result: 'RED'}, [], {joined: true, removed: false}).code, 2);
  assert.equal(evaluatePublic({...run, readersClosed: false}, path.join(box, 'workspace'), [], []).code, 2);
  dispose(box);
});
test('altered archive bytes and forged original-source provenance are infrastructure2', () => {
  const snapshot = oracleSnapshot(), archive = read(snapshot.archive.path), originals = read(snapshot.origin.path);
  const changed = structuredClone(archive); changed.sources[0].base64 = Buffer.from('changed original oracle').toString('base64');
  assert.throws(() => verifyOracleArchive(changed, originals, archive.origin), /archived oracle|strictly equal/u);
  const forged = structuredClone(archive); forged.sources[0].sourcePath = 'scripts/forged-business.mjs';
  assert.throws(() => verifyOracleArchive(forged, originals, archive.origin), /provenance/u);
  const falseOrigin = structuredClone(archive); falseOrigin.origin.sha256 = '0'.repeat(64);
  assert.throws(() => verifyOracleArchive(falseOrigin, originals, archive.origin));
  for (const reason of ['archive bytes', 'archive provenance'])
    assert.equal(finalOutcome({code: 0, result: 'GREEN'}, [reason], {joined: true, removed: true}).code, 2);
  observations.push({control: 'ARCHIVE_TAMPER_REJECTED', sourceRecords: snapshot.sources.length, productionExecuted: false});
});
test('owned replica can migrate live Node CLI while protected oracle remains byte-identical', async () => {
  const box = setup(), replica = path.join(box, 'replica'); fs.mkdirSync(replica);
  const inputFile = path.join(planning, 'surfaces-native-public-archived-inputs.json'), inputs = read(inputFile);
  const historyFile = path.join(planning, 'surfaces-native-public-history.json'), historical = read(historyFile);
  const records = [...inputs.permanentFiles, ...inputs.priorPreparationOutputs, ...historical.frozenFiles,
    inputs.beforeimages, inputs.calibration, inputs.sourceOrigins, inputs.amendmentBaseline, bind(inputFile), bind(historyFile)];
  const copied = new Set();
  for (const record of records) {
    const source = path.resolve(root, record.path), relative = path.relative(root, source);
    assert.ok(relative && !relative.startsWith('..') && !path.isAbsolute(relative));
    if (copied.has(relative)) continue; copied.add(relative);
    const target = path.join(replica, relative); fs.mkdirSync(path.dirname(target), {recursive: true}); fs.copyFileSync(source, target);
  }
  const originalOracle = oracleSnapshot();
  for (const record of originalOracle.sources) {
    const target = path.join(replica, record.sourcePath); fs.mkdirSync(path.dirname(target), {recursive: true});
    fs.writeFileSync(target, Buffer.from(record.base64, 'base64'), {flag: 'wx'});
  }
  const helper = await import(pathToFileURL(path.join(replica, path.relative(root, domain), 'history.mjs')).href);
  const before = helper.protectedInputs(), counterpart = path.join(replica, 'scripts/lib/clients/mcp/cli.mjs');
  const originalHash = bind(counterpart).sha256; fs.writeFileSync(counterpart, 'export const migratedGoBinding = true;\n');
  assert.notEqual(bind(counterpart).sha256, originalHash);
  assert.deepEqual(helper.protectedInputs(), before); assert.deepEqual(helper.oracleSnapshot().sources, originalOracle.sources);
  observations.push({control: 'OWNED_LIVE_SHIM_CHANGED_WITHOUT_FREEZING_ORACLE', replica, sourcePath: 'scripts/lib/clients/mcp/cli.mjs',
    beforeHash: originalHash, afterHash: bind(counterpart).sha256, oracleArchiveHash: originalOracle.archive.sha256, ROOTLiveChanged: false, productionExecuted: false});
  dispose(box);
});
test('actual compiled-source SDK and runtime copies still reject before/after hash drift as infrastructure2', async () => {
  const box = setup(), workspace = path.join(box, 'workspace'), before = inventory(workspace);
  const run = await capture('correct-control', box);
  const behavior = evaluatePublic(run, workspace, before, inventory(workspace)); assert.equal(behavior.code, 0);
  const pointer = read(path.join(planning, 'native-compiled-closure-latest.json')), closure = read(path.join(planning, pointer.closure.path));
  const rows = {compiled: closure.before.find(row => row.path.startsWith(root) && row.path.endsWith('.go')),
    SDK: read(closure.sdkInventory.path).files.find(row => row.bytes > 0 && row.bytes < 4096), runtime: bind(path.join(root, 'dist/native/aios-native.exe'))};
  for (const [role, record] of Object.entries(rows)) {
    verifyBinding(record); const copy = path.join(workspace, role); fs.writeFileSync(copy, fs.readFileSync(record.path), {flag: 'wx'}); const admitted = bind(copy);
    assert.equal(admitted.sha256, record.sha256); verifyRecords([admitted]);
    fs.appendFileSync(copy, Buffer.from([0])); assert.throws(() => verifyRecords([admitted]), /hash drift/u);
    assert.equal(finalOutcome(behavior, [role + ' hash drift'], {joined: true, removed: true}).code, 2);
    observations.push({control: 'OWNED_ACTUAL_' + role + '_HASH_DRIFT_REJECTED', origin: record, admittedCopy: admitted,
      afterHash: bind(copy).sha256, actualPublicCoreExecuted: false, productionExecuted: false});
  }
  dispose(box);
});
