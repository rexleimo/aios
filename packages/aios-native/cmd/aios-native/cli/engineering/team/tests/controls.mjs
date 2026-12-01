import fs from 'node:fs';
import path from 'node:path';
import assert from 'node:assert/strict';
import { spawn } from 'node:child_process';
import { pathToFileURL } from 'node:url';
import { randomUUID } from 'node:crypto';
import expected from './fixtures/expected.json' with { type: 'json' };
import { classify, missingDiagnostic } from './contract.mjs';
import { root, guard, unchanged, copyRuntime, copiedUnchanged, stamp } from './guard.mjs';
import { sandbox, dispose } from './lifetime.mjs';
import { calibrate, copyAuthor } from './oracle.mjs';
import { makeRig, alive, osIdentity } from './fixtures/owned-rig.mjs';

const result = { schemaVersion: 1, kind: 'team-native-permanent-seam-controls',
  results: [], cleanup: [], nativeExecuted: false, receipts: [], typedDecision: null };
const record = (id, detail) => result.results.push({ id, status: 'PASS_CONTROL_ONLY', ...detail });
async function fixture(id, body) {
  const rig = makeRig();
  try { await body(rig); }
  finally { result.cleanup.push(await rig.cleanup()); }
}
try {
  if (process.argv.length !== 2) throw new Error('controls have fixed inputs and accept no overrides');
  const oracle = await calibrate();
  assert.equal(oracle.status, 'ACTUAL_COPIED_NODE_PUBLIC_PASS', oracle.error);
  assert.deepEqual(oracle.actual, expected);
  assert.deepEqual(oracle.stateEffects, { workspace: [], profile: [], bin: [] });
  result.oracle = oracle;
  record('ACTUAL_NODE_PUBLIC_WORK_DRY_RUN', { projection: oracle.actual, copiedFiles: oracle.byteProof.length });
  const positive = { ...oracle.run, stdout: JSON.stringify(JSON.parse(oracle.run.stdout).report), stderr: '' };
  assert.equal(classify(positive, expected, true).code, 0);
  record('CLASSIFIER_POSITIVE_FROM_REAL_PUBLIC_REPORT', { code: 0, origin: 'copied Node public result, not native candidate' });
  const missing = { ...positive, stdout: '', stderr: missingDiagnostic + '\n', exitCode: 1 };
  assert.equal(classify(missing, expected, true).code, 1);
  record('EXACT_MISSING_PUBLIC_COMMAND_CLASSIFIER', { code: 1, nativeObserved: false });
  for (const [id, change] of [
    ['IMPORT_INFRA', { error: 'Cannot find module', exitCode: 1 }],
    ['TIMEOUT', { timedOut: true }], ['NO_READER_JOIN', { stdoutEOF: false }],
    ['UNPROVABLE_CLEANUP', { cleanupUncertain: true }], ['ASSISTED_CLEANUP', { assistedCleanup: true }],
    ['UNEXPECTED_EXIT', { exitCode: 7 }],
  ]) {
    assert.equal(classify({ ...positive, ...change }, expected, true).code, 2);
    record(id, { code: 2 });
  }
  assert.equal(classify(positive, expected, false).code, 2);
  record('HASH_GUARD_DRIFT', { code: 2 });
  const wrong = JSON.parse(positive.stdout); wrong.taskTitle = 'different-public-task';
  assert.equal(classify({ ...positive, stdout: JSON.stringify(wrong) }, expected, true).code, 1);
  record('WRONG_PUBLIC_OUTPUT_WITH_EXIT_ZERO', { code: 1 });
  await fixture('surviving-grandchild', async (rig) => {
    const child = rig.launch('normal-grandchild');
    const descendant = await rig.waitFor((e) => e.type === 'grandchild-ready'); await child.exit;
    const identity = osIdentity(descendant.pid); assert.equal(identity.proof, 'measured');
    assert(alive(descendant.pid).alive); assert.equal(child.stdoutEOF, false);
    assert.equal(classify({ ...positive, stdoutEOF: child.stdoutEOF, cleanupUncertain: true }, expected, true).code, 2);
    record('REAL_SUCCESSFUL_CHILD_SURVIVING_GRANDCHILD', { directExit: child.exitCode, identity,
      readerStillOpen: true, legacyFinalJson: JSON.parse(child.stdout.trim()), code: 2 });
  });
  await fixture('timeout-valid-json', async (rig) => {
    const child = rig.launch('timeout-json');
    const descendant = await rig.waitFor((e) => e.type === 'grandchild-ready');
    const timer = setTimeout(() => child.child.kill(), 60); await child.exit; clearTimeout(timer);
    assert.equal(JSON.parse(child.stdout.trim()).status, 'completed'); assert(alive(descendant.pid).alive);
    assert.equal(classify({ ...positive, timedOut: true }, expected, true).code, 2);
    record('REAL_TIMEOUT_VALID_HANDOFF_IS_NOT_CLEANUP_OR_RECEIPT', { protocolOutput: child.stdout,
      rawStderr: child.stderr, code: 2, descendantPid: descendant.pid });
  });
  await fixture('cancel-output', async (rig) => {
    const child = rig.launch('output-until-cancel'); await rig.waitFor((e) => e.type === 'output-ready');
    const abort = new AbortController(); abort.signal.addEventListener('abort', () => child.child.kill(), { once: true });
    abort.abort(); await child.close;
    assert(child.stdoutEOF && child.stderrEOF && child.exited);
    assert(child.stdout.includes('before cancellation') && !child.stdout.includes('separate synthetic stderr'));
    record('REAL_CANCEL_DURING_SEPARATE_OUTPUT', { stdout: child.stdout, stderr: child.stderr, joined: true });
  });
  await fixture('spawn-failure', async (rig) => {
    const child = spawn(path.join(rig.dir, 'intentionally-absent.exe'), [], { cwd: rig.dir,
      windowsHide: true, stdio: ['ignore', 'pipe', 'pipe'] });
    const error = await new Promise((resolve) => child.once('error', resolve));
    await new Promise((resolve) => child.once('close', resolve));
    assert.equal(error.code, 'ENOENT'); assert.equal(child.pid, undefined);
    record('REAL_SPAWN_FAILURE_NO_PROCESS', { code: error.code, closed: true });
  });
  await fixture('host-exception', async (rig) => {
    const child = rig.launch('output-until-cancel'); await rig.waitFor((e) => e.type === 'output-ready');
    let thrown;
    try { throw new Error('synthetic host loop failure'); } catch (e) { thrown = e.message; }
    assert(alive(child.child.pid).alive);
    assert.equal(classify({ ...positive, cleanupUncertain: true }, expected, true).code, 2);
    record('REAL_CHILD_AT_HOST_EXCEPTION_REQUIRES_JOIN', { thrown, stillAliveBeforeFinally: true, code: 2 });
  });
  const authorBox = sandbox();
  try {
    const author = copyAuthor(authorBox);
    const pi = await import(pathToFileURL(path.join(author.author, 'scripts/lib/clients/pi/rpc-client.mjs')).href);
    await fixture('pi-pending-waiter', async (rig) => {
      let child;
      const session = pi.createPiRpcSession({
        spawnImpl: () => { child = rig.launch('rpc', { stdio: ['pipe', 'pipe', 'pipe'] }); return child.child; },
        spawnSpecImpl: () => ({ command: process.execPath, args: [], shell: false }), env: {}, responseTimeoutMs: 3000,
      });
      session.start(); await rig.waitFor((e) => e.type === 'rpc-ready');
      const pending = session.getState().then(() => ({ rejected: false }), (e) => ({ rejected: true, message: e.message }));
      await rig.waitFor((e) => e.type === 'rpc-command' && e.commandType === 'get_state');
      await session.close(); const waiter = await pending; await child.close;
      assert(waiter.rejected && child.stdoutEOF && child.stderrEOF);
      record('ACTUAL_COPIED_PI_PUBLIC_CLOSE_PENDING_WAITER', { waiter, readersJoined: true });
    });
    result.piAuthorByteProof = author.files.map((f) => ({ ...f, originalUnchanged: stamp(f.original).sha256 === f.sha256,
      copyUnchanged: stamp(f.target).sha256 === f.sha256 }));
    assert(result.piAuthorByteProof.every((f) => f.originalUnchanged && f.copyUnchanged));
  } finally { result.cleanup.push(dispose(authorBox)); }
  await fixture('recorded-pid-replacement', async (rig) => {
    const child = rig.launch('sentinel'); await rig.waitFor((e) => e.type === 'sentinel-ready');
    const identity = osIdentity(child.child.pid); assert.equal(identity.proof, 'measured');
    const recorded = { pid: child.child.pid, creationIdentity: 'synthetic-former-owner' };
    assert.notEqual(recorded.creationIdentity, identity.creationIdentity); assert(alive(child.child.pid).alive);
    assert.equal(classify({ ...positive, cleanupUncertain: true }, expected, true).code, 2);
    record('LIVE_REPLACEMENT_PID_PRESERVED_UNCERTAIN_REPLAY_BLOCKED', { identity, recorded,
      signalledRecoveredPid: false, code: 2, actualKernelReuseForced: false });
  });
  const before = guard();
  const bundleBox = sandbox();
  try {
    const copied = copyRuntime(before, bundleBox); assert(copiedUnchanged(copied));
    const copiedCapabilities = path.join(bundleBox.install, 'capabilities.json');
    const exactBytes = fs.readFileSync(copiedCapabilities);
    fs.writeFileSync(copiedCapabilities, Buffer.concat([exactBytes, Buffer.from(' ')]));
    assert.equal(copiedUnchanged(copied), false);
    assert.equal(classify(positive, expected, copiedUnchanged(copied)).code, 2);
    fs.writeFileSync(copiedCapabilities, exactBytes); assert(copiedUnchanged(copied));
    record('ACTUAL_OWNED_COPY_HASH_TAMPER_REJECTED_AND_RESTORED', { code: 2, rootManifestWritten: false });
    record('FRESH_PROOF_EXACT_RUNTIME_COPY_NO_EXECUTION', { binarySHA256: stamp(copied.binary).sha256,
      filesCopied: copied.copied.length, nativeExecuted: false });
  } finally { result.cleanup.push(dispose(bundleBox)); }
  const after = guard();
  result.guards = { before, after, sameCurrentCohort: unchanged(before, after),
    note: 'Preparation observes other-owner file additions separately. Actual checker requires exact before/after equality.' };
  result.status = 'PASS_PERMANENT_CONTROLS_ONLY';
} catch (error) {
  result.status = 'FAIL_PERMANENT_CONTROL'; result.error = error.stack; process.exitCode = 2;
}
const output = path.join(root, '.aios/planning/go-native', `team-native-public-controls-${randomUUID()}.json`);
fs.writeFileSync(output, `${JSON.stringify(result, null, 2)}\n`, { flag: 'wx' });
process.stdout.write(`${JSON.stringify({ status: result.status, controls: result.results.length,
  output, nativeExecuted: false, error: result.error,
  cleanupComplete: result.cleanup.every((c) => c.removed === true || c.tempRemoved === true) })}\n`);
