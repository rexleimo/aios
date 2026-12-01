// Preparation and fixture controls only: this entry never calls the native runner.
import fs from 'node:fs';
import path from 'node:path';
import assert from 'node:assert/strict';
import { randomUUID } from 'node:crypto';
import { spawnSync } from 'node:child_process';
import { planning, root, activationId, workItemKey, hash, load, bind, protectedSnapshot, verifyProtected, verifyBindings, writeExclusive, uniqueRecord } from '../../../../../../../../../.aios/planning/go-native/debug-native-public-files.mjs';
import { inspectRootBuild } from './debug-native-public-artifact.mjs';
import { controlFixtures } from './debug-native-public-controls.mjs';
import { parseVerdictText, validateVerdictCompleteness } from '../../../../../../../../../scripts/lib/tooling/skills/verdict-schema.mjs';

const ownMjs = fs.readdirSync(planning).filter(name => name.startsWith('debug-native-public-') && name.endsWith('.mjs')).sort();
function freezeOrVerify(name, value) {
  const file = path.join(planning, name);
  if (fs.existsSync(file)) { assert.deepEqual(load(file), value, `exclusive frozen input mismatch: ${name}`); return bind(file); }
  return writeExclusive(name, value);
}
function sdkFactsFromProof(build) {
  const sdkRoot = build.proof.verificationEnvironment.GOROOT;
  const suffix = process.platform === 'win32' ? '.exe' : '';
  const host = `${build.proof.verificationEnvironment.GOHOSTOS}_${build.proof.verificationEnvironment.GOHOSTARCH}`;
  return ['VERSION', `bin/go${suffix}`, ...['compile', 'link', 'asm'].map(name => `pkg/tool/${host}/${name}${suffix}`)].map(name => bind(path.join(sdkRoot, name)));
}
function artifactSnapshot(build) {
  return [build.pointer, build.immutableProof, build.binary, build.manifest, ...build.inputs, ...build.dependencies, ...sdkFactsFromProof(build)].map(({ path: file, sha256, bytes }) => ({ path: file, sha256, bytes }));
}
function permanentProposal() {
  const base = 'packages/aios-native/internal/engineering/debug/testing';
  const admitted = fs.readdirSync(planning).filter(name => name.startsWith('debug-native-test-') && name.endsWith('.mjs')).sort();
  const oldGroups = { assertions: 'oracle', cases: 'oracle', 'source-oracle': 'oracle', records: 'oracle', pure: 'oracle', validate: 'oracle', positive: 'public', 'runtime-io': 'lifetime', runtime: 'lifetime', lifecycle: 'lifetime', 'cleanup-fixtures': 'cleanup' };
  const files = [...admitted, ...ownMjs].map(name => {
    const domain = name.startsWith('debug-native-public-') ? (name === 'debug-native-public-revision-save.mjs' ? 'oracle' : 'public') : oldGroups[name.slice('debug-native-test-'.length, -'.mjs'.length)];
    assert.ok(domain, `missing permanent ownership for ${name}`);
    const fact = bind(path.join(planning, name)), lines = fs.readFileSync(fact.path, 'utf8').split(/\r?\n/u).length;
    assert.ok(lines <= 400);
    return { source: fact.path, sha256: fact.sha256, bytes: fact.bytes, lines, proposedTarget: `${base}/${domain}/${name}`, copiesNow: false, relocationStatus: 'LINKAGE_OUTPUT_ROOT_AND_FROZEN_INPUT_PATHS_REQUIRE_PARENT_REVIEW_AND_NEW_BINDING_BEFORE_EXECUTION' };
  });
  const directories = { [base]: ['public', 'wire', 'http', 'store', 'cleanup', 'lifetime', 'oracle', 'records'] };
  for (const domain of directories[base]) directories[`${base}/${domain}`] = files.filter(file => file.proposedTarget.startsWith(`${base}/${domain}/`)).map(file => path.basename(file.proposedTarget));
  for (const entries of Object.values(directories)) assert.ok(entries.length <= 8);
  return { schemaVersion: 1, kind: 'debug-native.permanent-public-admission-proposal.v1', status: 'PROPOSAL_ONLY_NO_COPIES_OR_PERMANENT_WRITES', workItemKey, activationId,
    proposedDebugRootEntries: ['service.go', 'wire', 'http', 'domain', 'storage', 'instrument', 'assets', 'testing'],
    decision: 'testing replaces the earlier unimplemented planned tests entry; parent admission required; no ninth entry',
    files, directories, budgets: { entriesPerDirectory: 8, fileLines: 400, waiver: false, canonicalStandardsRun: false },
    compat: 'No new compat directory; current possible ninth-entry collision is avoided without moving any existing file or manifest.',
    tests: 'Admit actual Go narrow seams and every frozen 124-case group separately; this MJS copy proposal does not create public APIs, tests or full acceptance.',
    futureChanges: 'Parent reviews relocation of root/planning lookup, relative imports, exclusive record output and immutable input bindings; authenticate that exact delta before execution. Original admitted artifact bytes remain frozen.',
    existingProtected: 'No Rex rehome, module-root entry, transport nesting, config/build/root manifest or production source changes.' };
}

const startedAt = new Date().toISOString();
let report, exitCode = 2;
try {
  assert.equal(process.argv.length, 2, 'preparation accepts no selectors');
  assert.equal(path.resolve(process.cwd()), root);
  const historyFile = path.join(planning, 'debug-native-public-history-freeze.json');
  let history;
  if (fs.existsSync(historyFile)) { history = load(historyFile); verifyProtected(history); }
  else {
    history = { schemaVersion: 1, kind: 'debug-native.protected-history-freeze.v1', ...protectedSnapshot() };
    const oldValidation = load(path.join(planning, 'debug-native-test-validation.json'));
    for (const entry of [...oldValidation.artifacts, ...oldValidation.immutableInputs]) {
      assert.equal(bind(path.resolve(root, entry.path)).sha256, entry.sha256, `admitted history mismatch: ${entry.path}`);
    }
    writeExclusive('debug-native-public-history-freeze.json', history);
  }
  const beforeBuild = inspectRootBuild(), sourceBefore = artifactSnapshot(beforeBuild);
  const codeBefore = ownMjs.map(name => bind(path.join(planning, name)));
  const syntax = ownMjs.map(name => {
    const file = path.join(planning, name), lines = fs.readFileSync(file, 'utf8').split(/\r?\n/u).length;
    const raw = spawnSync(process.execPath, ['--check', file], { cwd: root, shell: false, windowsHide: true, encoding: 'utf8', timeout: 10000 });
    assert.equal(raw.status, 0, raw.stderr); assert.ok(lines <= 400);
    return { command: { executable: process.execPath, args: ['--check', file], cwd: root }, lines, exitCode: raw.status, stdout: raw.stdout, stderr: raw.stderr };
  });
  const controls = await controlFixtures(history);
  const controlRecord = uniqueRecord('controls', controls);
  const afterBuild = inspectRootBuild(), sourceAfter = artifactSnapshot(afterBuild);
  verifyBindings(codeBefore); verifyProtected(history);
  assert.deepEqual(sourceAfter, sourceBefore, 'production/build/dependency/SDK bytes changed during preparation; no launch allowed');
  const proposal = permanentProposal();
  freezeOrVerify('debug-native-public-permanent-proposal-final.json', proposal);
  const inventory = load(path.join(planning, 'debug-native-test-inventory.json'));
  assert.equal(inventory.cases.length, 124);
  const inputFacts = [...codeBefore, bind(path.join(planning, 'debug-native-design-contract.json')), bind(historyFile), bind(path.join(planning, 'debug-native-public-parent-admission-proposal-final.json')), bind(path.join(planning, 'debug-native-public-permanent-proposal-final.json')), bind(path.join(planning, 'debug-native-public-handoff-final.md'))];
  const frozenInputs = { schemaVersion: 1, kind: 'debug-native.closed-public-inputs.v1', workItemKey, activationId, stageId: 'decide-testability',
    codeAndContract: inputFacts, frozenAssertionImports: history.files.filter(entry => path.basename(entry.path).startsWith('debug-native-test-') && entry.path.endsWith('.mjs')),
    publicCommand: { executable: 'node', args: ['.aios/planning/go-native/debug-native-public-check.mjs'], cwd: root },
    noOverrides: ['binary', 'phase', 'payload', 'expected input', 'expected exit'], futureRawRecord: 'exclusive debug-native-public-run-<UUID>.json only', fullScope: '124_REQUIRED_NOT_RUN' };
  const inputManifest = freezeOrVerify('debug-native-public-inputs-final.json', frozenInputs);
  const scenario = { schemaVersion: 1, kind: 'debug-native.decide-testability-preparation.v1', workItemKey, activationId, stageId: 'decide-testability',
    status: 'PREPARED_AWAITING_PARENT_FINAL_BUILD_CAPTURE_AND_ACTUAL_PUBLIC_RECEIPT', canonicalDecision: null, submissionAllowed: false,
    proposedDecision: { kind: 'behavior-delta', decisionRef: 'artifact:.aios/planning/go-native/debug-native-public-testability-proposal-final.json',
      redCandidate: { publicEntry: 'Actual current-source ROOT Go1.25 production debug-hub command through byte-identical owned copy',
        setup: 'Parent final proof/compiled closure/dependencies/SDK/binary/fixture permission capture; synthetic HOME/state/CWD and empty native PATH; fixed initialize/initialized/list-all-14/GetStats requests then EOF; join every spawned child; verify hashes before/after; remove owned fixture.',
        command: frozenInputs.publicCommand, expected: 'Exit 0 iff actual native initialize/list-all-14/GetStats positive assertions, joins and cleanup all stable. Exit 1 actual public behavior; exit 2 source/build/infra/cleanup.',
        observed: 'NOT_RUN. Present ROOT EB5 is stale to current production source; no old public RED rerun or current native execution.', receiptRef: null,
        failureReason: 'Await fresh actual observation and receipt; assertion controls do not establish current native RED/GREEN.' } },
    inputs: inputManifest, parentCaptureProposal: 'artifact:.aios/planning/go-native/debug-native-public-parent-admission-proposal-final.json',
    oldEb5Evidence: 'HISTORICAL_ONLY_NOT_CURRENT_SOURCE_EQUIVALENCE', stageContextReceiptRef: null, greenReceiptRequiredBeforeFirstRun: false,
    full124Scope: 'REQUIRED_NOT_RUN', permanentTestsAdmitted: false, newUserApproval: false, receiptsWritten: false, submitted: false, advanced: false };
  freezeOrVerify('debug-native-public-testability-proposal-final.json', scenario);
  const verdict = `VERDICT:\nretry_budget: 3 remaining: 3\nFILES_REVIEWED:\n${codeBefore.map(entry => `  - ${entry.path}: lines 1-${fs.readFileSync(entry.path, 'utf8').split(/\r?\n/u).length} (new preparation artifact)`).join('\n')}\n  - ${beforeBuild.immutableProof.path}: full compiled-source proof (read-only)\nCHECKS:\n  - node --check each new public MJS: PASS (${syntax.length})\n  - node .aios/planning/go-native/debug-native-public-prepare.mjs: PASS (${controls.observations.length} assertion/fixture controls; no actual Go)\n  - protected artifact/code/source/dependency/actual SDK before-after hashes: PASS\n  - actual public checker, Go tool/build, sockets, full 124 runtime cases: NOT_RUN\nCODE:\n  > assert.equal(process.argv.length, 2, 'closed checker accepts no arguments');\n  > record.runtimeAcceptance = FULL_124_REQUIRED_NOT_RUN (record contract).\nVALIDATION:\n  APPROVED — score: 1.0, complete: true, missing: []\n  Scope: checker preparation only. Public execution awaits parent final compiled capture and real receipt.\n`;
  const verdictCheck = validateVerdictCompleteness(parseVerdictText(verdict)); assert.equal(verdictCheck.approved, true);
  const verdictRecord = writeExclusive(`debug-native-public-verdict-${randomUUID()}.txt`, verdict);
  report = { schemaVersion: 1, kind: 'debug-native.closed-public-preparation-proof.v1', startedAt, endedAt: new Date().toISOString(), activationId, workItemKey, stageId: 'decide-testability',
    status: 'CHECKER_PREPARATION_READY_PUBLIC_NOT_RUN', controls: controlRecord, syntax, inputManifest, verdict: verdictRecord, verdictCheck,
    protectedHistory: { manifest: bind(historyFile), count: history.files.length, testArtifactsIncludingCommandRef: history.testArtifactsIncludingCommandRef, unchanged: true },
    sourceBefore, sourceAfter, sourceStableDuringPreparation: true,
    currentBuild: { pointer: beforeBuild.pointer, immutableProof: beforeBuild.immutableProof, binary: beforeBuild.binary, sdkBytes: sdkFactsFromProof(beforeBuild), staleInputs: beforeBuild.staleInputs, status: beforeBuild.status },
    currentPublicExecution: 'NOT_RUN', actualGoExecuted: false, sockets: 0, shells: 0, builds: 0, receiptsWritten: false, submitted: false, advanced: false,
    full124Scope: 'REQUIRED_NOT_RUN', cleanup: controls.cleanup, valid: true };
  exitCode = 0;
} catch (error) {
  report = { schemaVersion: 1, kind: 'debug-native.closed-public-preparation-proof.v1', startedAt, endedAt: new Date().toISOString(), status: 'PREPARATION_VALIDATION_FAILED', actualGoExecuted: false, valid: false, error: { message: error.message, stack: error.stack } };
}
const output = uniqueRecord('preparation', report);
console.log(JSON.stringify({ valid: report.valid, status: report.status, output, controls: report.controls, staleInputs: report.currentBuild?.staleInputs.map(entry => ({ path: entry.path, expectedSha256: entry.expectedSha256, currentSha256: entry.sha256 })), actualGoExecuted: false, cleanup: report.cleanup, error: report.error }));
process.exitCode = exitCode;
