// Closed public entry. No flags, binary override, phase, payload or expected exit.
import assert from 'node:assert/strict';
import fs from 'node:fs';
import path from 'node:path';
import { fileURLToPath } from 'node:url';
import { root, planning, activationId, workItemKey, load, bind, verifyBindings, verifyProtected, uniqueRecord } from '../../../../../../../../../.aios/planning/go-native/debug-native-public-files.mjs';
import { bindExecutionAdmission, executionBindings } from './debug-native-public-artifact.mjs';
import { frozenAssertions, assessClosed, verifyOwnInputs } from './debug-native-public-contract.mjs';
import { freshOwned, copyProduction, runNative, decodeStdout, checkCopiedBytes, cleanupOwned } from './debug-native-public-fixture.mjs';

export async function checkActualPublic() {
  const record = { schemaVersion: 1, kind: 'debug-native.closed-public-run.v1', activationId, workItemKey, stageId: 'decide-testability',
    startedAt: new Date().toISOString(), classification: 'NOT_RUN_PARENT_CAPTURE_REQUIRED', exitCode: 2, commands: [],
    actualGoExecuted: false, runtimeAcceptance: 'FULL_124_REQUIRED_NOT_RUN', receiptRef: null, scope: 'initialize/list all 14/get_stats only', cleanup: { created: false, removed: true } };
  let owned, admission, protectedInputs, ownInputs, boundInputs;
  try {
    assert.equal(process.argv.length, 2, 'closed checker accepts no arguments');
    assert.equal(path.resolve(process.cwd()), root, 'fixed ROOT scenario cwd required');
    ownInputs = verifyOwnInputs();
    protectedInputs = load(path.join(planning, 'debug-native-permanent-history-freeze.json'));
    verifyProtected(protectedInputs);
    const assertions = await frozenAssertions(protectedInputs);
    admission = bindExecutionAdmission();
    boundInputs = executionBindings(admission); verifyBindings(boundInputs);
    record.before = { artifact: admission, ownInputs: bind(path.join(planning, 'debug-native-permanent-inputs.json')), protectedInputs: bind(path.join(planning, 'debug-native-permanent-history-freeze.json')), bindings: boundInputs };
    record.fixturePermissions = admission.permissions;
    record.stageContextReceiptRef = admission.stageContextReceiptRef;
    owned = freshOwned(); record.cleanup = { created: true, removed: false, directory: owned.directory };
    const copied = copyProduction(owned, admission);
    record.copyBefore = checkCopiedBytes(owned);
    record.nativePathExcludesNode = fs.readdirSync(owned.environment.PATH).length === 0;
    assert.equal(record.nativePathExcludesNode, true);
    record.actualGoExecuted = true;
    const capabilities = await runNative(owned, copied, ['capabilities'], ''); record.commands.push(capabilities);
    assert.ok(capabilities.joined && !capabilities.infrastructureError && !capabilities.timedOut && !capabilities.signal);
    assert.equal(capabilities.exitCode, 0, 'actual artifact capabilities infrastructure failed');
    const declared = JSON.parse(capabilities.stdout), manifest = admission.manifest.value;
    for (const key of ['schemaVersion', 'runtime', 'commands', 'services']) assert.deepEqual(declared[key], manifest[key], 'actual binary/manifest disagreement');
    const input = assertions.requests.map(request => JSON.stringify(request)).join('\n') + '\n';
    const run = await runNative(owned, copied, ['debug-hub', '--port', '0'], input); record.commands.push(run);
    const decoded = decodeStdout(Buffer.from(run.stdoutBase64, 'base64'));
    record.decoded = decoded;
    record.assessment = assessClosed(assertions, run, decoded);
    record.classification = record.assessment.classification; record.exitCode = record.assessment.exitCode;
  } catch (error) {
    record.classification = record.actualGoExecuted ? 'INFRASTRUCTURE' : 'NOT_RUN_SOURCE_BUILD_OR_PARENT_CAPTURE';
    record.exitCode = 2; record.error = { name: error.name, code: error.code, message: error.message };
  } finally {
    try {
      if (protectedInputs) verifyProtected(protectedInputs);
      if (ownInputs) verifyOwnInputs();
      if (boundInputs) { verifyBindings(boundInputs); const after = bindExecutionAdmission(); assert.deepEqual(executionBindings(after), boundInputs); record.after = { bindings: executionBindings(after), stable: true }; }
      if (owned) record.copyAfter = checkCopiedBytes(owned);
    } catch (error) { record.exitCode = 2; record.classification = 'INFRASTRUCTURE_INPUT_OR_COPY_DRIFT'; record.afterError = error.message; }
    try {
      if (owned) record.cleanup = { created: true, ...await cleanupOwned(owned) };
      if (!record.cleanup.removed || record.cleanup.errors?.length) { record.exitCode = 2; record.classification = 'INFRASTRUCTURE_CLEANUP'; }
    } catch (error) { record.exitCode = 2; record.classification = 'INFRASTRUCTURE_CLEANUP'; record.cleanupError = error.message; }
    record.endedAt = new Date().toISOString();
    record.command = { executable: process.execPath, args: [fileURLToPath(import.meta.url)], cwd: process.cwd() };
    const output = uniqueRecord('run', record);
    console.log(JSON.stringify({ classification: record.classification, exitCode: record.exitCode, actualGoExecuted: record.actualGoExecuted, output, cleanup: record.cleanup, fullScope: record.runtimeAcceptance, receiptRef: null }));
  }
  return record.exitCode;
}
if (process.argv[1] && path.resolve(process.argv[1]) === fileURLToPath(import.meta.url)) {
  try { process.exitCode = await checkActualPublic(); }
  catch (error) { console.error(JSON.stringify({ classification: 'INFRASTRUCTURE_RECORD_WRITE', message: error.message })); process.exitCode = 2; }
}
