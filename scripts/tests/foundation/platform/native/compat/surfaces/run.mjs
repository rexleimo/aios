import fs from 'node:fs';
import path from 'node:path';
import crypto from 'node:crypto';
import assert from 'node:assert/strict';
import {domain, planning, approvedTemp, bind, read, admitCurrent, cloneRuntime, verifyRecords, filesUnder} from './artifact.mjs';
import {protectedInputs} from './history.mjs';
import {fixtureContract, publicArgs, inventory, evaluatePublic, finalOutcome} from './outcome.mjs';
import {runOwned, isolatedEnv, prepareEnvironment} from './process/run.mjs';

// 中文注释：唯一公共检查命令；所有阶段使用同一正向场景，无 phase/expected/binary 入口。
const id = crypto.randomUUID(), beganAt = new Date().toISOString();
const record = {kind: 'aios.surfaces.public-observation.v1', runId: id, beganAt, activationId: 'c933fc10-bb10-4c14-a6f9-13a71fcd6a4c',
  stageId: 'decide-testability', caseId: 'MCP-LIST-PRIVACY', scope: 'one permanent public positive slice, not full322 coverage',
  checker: bind(path.join(domain, 'run.mjs')), receiptRef: null, processes: [], infrastructureErrors: [], fixtureRoots: null};
let sandbox, admission, beforeHistory, copied, behavior = {code: 2, result: 'INFRA', reason: 'public scenario not executed'};
let orphanRisk = false;
const execute = async (file, args, cwd, env) => {
  orphanRisk = true;
  const observation = await runOwned(file, args, {sandbox, cwd, env}); record.processes.push(observation);
  orphanRisk = !record.processes.every(row => row.joined);
  assert.ok(observation.joined && observation.readersClosed, 'owned process/readers not settled');
  return observation;
};
try {
  assert.equal(process.argv.length, 2, 'checker accepts no arguments');
  beforeHistory = protectedInputs(); record.historyBefore = beforeHistory;
  admission = admitCurrent(); record.admissionBefore = admission;
  sandbox = fs.mkdtempSync(path.join(approvedTemp, 'surfaces-native-public-run-'));
  const workspace = path.join(sandbox, 'workspace'), home = path.join(sandbox, 'home'), state = path.join(sandbox, 'state');
  for (const directory of [workspace, home, state]) fs.mkdirSync(directory);
  prepareEnvironment(sandbox);
  const contract = fixtureContract(); assert.equal(contract.id, 'MCP-LIST-PRIVACY');
  for (const row of contract.files) {
    const target = path.resolve(workspace, row.path); assert.ok(target.startsWith(workspace + path.sep));
    fs.mkdirSync(path.dirname(target), {recursive: true}); fs.writeFileSync(target, Buffer.from(row.state.base64, 'base64'), {flag: 'wx'});
    assert.equal(bind(target).sha256, row.state.sha256, 'fixture clone differs from frozen input');
  }
  copied = cloneRuntime(admission, sandbox); record.copy = copied;
  const env = {...isolatedEnv(sandbox), AIOS_ICU_LIBRARY_DIR: path.join(copied.install, 'icu/win32-x64')};
  const metadata = await execute(admission.go, ['version', '-m', copied.binary], workspace, {...env, GOROOT: admission.sdkRoot});
  assert.ok(!metadata.timedOut && !metadata.outputLimit && !metadata.spawnError && metadata.exitCode === 0, 'Go build metadata unavailable');
  assert.match(metadata.stdout.split(/\r?\n/u)[0], /:\s+go1\.25\.0$/u);
  const capabilities = async () => {
    const result = await execute(copied.binary, ['capabilities'], workspace, env);
    assert.ok(!result.timedOut && !result.outputLimit && !result.spawnError && result.exitCode === 0 && result.stderr === '', 'capabilities transport failed');
    assert.deepEqual(JSON.parse(result.stdout), admission.capabilities, 'actual capabilities differ from bound registry');
  };
  await capabilities();
  const snapshot = () => {
    const operations = new Set(record.processes.map(row => path.basename(row.operation)));
    return {workspace: inventory(workspace), home: inventory(home), state: inventory(state),
      rootNames: fs.readdirSync(sandbox).filter(name => !operations.has(name)).sort()};
  };
  const before = snapshot();
  const observation = await execute(copied.binary, publicArgs(workspace), workspace, env);
  const after = snapshot(); record.fixtureRoots = {workspace, home, state, before, after};
  behavior = evaluatePublic(observation, workspace, before, after);
  await capabilities();
} catch (error) {record.infrastructureErrors.push(error.message);}
finally {
  try {
    if (copied) {
      verifyRecords(copied.copied);
      assert.deepEqual(filesUnder(copied.install), copied.copied.map(row => row.path).sort(), 'runtime clone file-set changed');
    }
    if (admission) {record.admissionAfter = admitCurrent(); assert.deepEqual(record.admissionAfter, admission, 'current compiled/runtime/SDK/proof drift during capture');}
    if (beforeHistory) {record.historyAfter = protectedInputs(); assert.deepEqual(record.historyAfter, beforeHistory, 'sealed checker/oracle/history drift');}
  } catch (error) {record.infrastructureErrors.push('stability: ' + error.message);}
  const joined = !orphanRisk && record.processes.every(row => row.joined && row.readersClosed);
  record.cleanup = {joined, removed: !sandbox, sockets: 'No sockets created by checker; child descendants contained by owned Job until active count zero'};
  if (sandbox && joined) {
    try {
      assert.equal(fs.lstatSync(sandbox).isSymbolicLink(), false);
      assert.equal(path.dirname(sandbox).toLowerCase(), path.resolve(approvedTemp).toLowerCase());
      fs.rmSync(sandbox, {recursive: true}); assert.equal(fs.existsSync(sandbox), false);
      record.cleanup.removed = true; record.cleanup.path = sandbox;
    } catch (error) {record.infrastructureErrors.push('cleanup: ' + error.message);}
  }
  if (sandbox && !joined) {record.cleanup.retained = sandbox; record.infrastructureErrors.push('unproven join; owned Temp retained');}
  record.behavior = behavior; record.outcome = finalOutcome(behavior, record.infrastructureErrors, record.cleanup); record.finishedAt = new Date().toISOString();
  const file = path.join(planning, 'surfaces-native-public-run-' + id + '.json');
  fs.writeFileSync(file, JSON.stringify(record, null, 2) + '\n', {flag: 'wx'});
  const manifest = path.join(planning, 'surfaces-native-public-run-' + id + '-manifest.json');
  fs.writeFileSync(manifest, JSON.stringify({kind: 'aios.surfaces.public-run-seal.v1', outputs: [bind(file)], checker: record.checker,
    result: record.outcome, receiptRef: null}, null, 2) + '\n', {flag: 'wx'});
  console.log(JSON.stringify({result: record.outcome.result, code: record.outcome.code, reason: record.outcome.reason, output: bind(file), manifest: bind(manifest), receiptRef: null}));
  process.exitCode = record.outcome.code;
}
