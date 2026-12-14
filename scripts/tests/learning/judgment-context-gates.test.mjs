import assert from 'node:assert/strict';
import fs from 'node:fs/promises';
import os from 'node:os';
import path from 'node:path';
import test from 'node:test';

import { writeJudgmentConfig, defaultJudgmentConfig, DEFAULT_VENDOR_CONFIG } from '../../lib/learning/judgment/config.mjs';
import {
  MEMORY_WORTHINESS_QUESTION_ID,
  precheckMemoryCandidate,
  evaluateMemoryWorthinessGate,
  precheckSkillCandidates,
  evaluateSkillSelectionGate,
} from '../../lib/learning/judgment/context-gates.mjs';
import {
  installRexClientProjections,
  pruneRexProjectionToEntryOnly,
} from '../../lib/clients/rex-harness/client-projection.mjs';
import { parseRexClientProjectionArgs } from '../../install-rex-client-projections.mjs';

function makeEnabledEnv(base = {}) {
  return { ...base, TYPESAFE_API_KEY: 'test-key-never-logged' };
}

async function setupEnabledConfig(t) {
  const dir = await fs.mkdtemp(path.join(os.tmpdir(), 'aios-context-gates-'));
  t.after(async () => fs.rm(dir, { recursive: true, force: true }));
  const configPath = path.join(dir, 'judgment.json');
  const baseConfig = defaultJudgmentConfig();
  baseConfig.vendors.typesafe = {
    ...DEFAULT_VENDOR_CONFIG,
    enabled: true,
    actFloor: 0.8,
    confirmFloor: 0.5,
  };
  writeJudgmentConfig(baseConfig, { configPath });
  return { dir, configPath };
}

function scriptedFetch(responses) {
  let calls = 0;
  const fetchFn = async () => {
    const idx = Math.min(calls, responses.length - 1);
    calls += 1;
    const item = responses[idx];
    if (item instanceof Error) throw item;
    return {
      ok: item.ok ?? true,
      status: item.status ?? 200,
      headers: { get: () => item.requestId ?? 'req-test' },
      json: async () => item.body,
    };
  };
  fetchFn.callCount = () => calls;
  return fetchFn;
}

test('memory worthiness precheck filters empty, short, and duplicate candidates with zero network calls', async (t) => {
  const { configPath } = await setupEnabledConfig(t);
  const fetchFn = scriptedFetch([]);

  assert.equal(precheckMemoryCandidate({ candidateText: '   ' }).reason, 'empty');
  assert.equal(precheckMemoryCandidate({ candidateText: 'too short' }).reason, 'too_short');
  assert.equal(
    precheckMemoryCandidate({
      candidateText: '  Use  kebab-case  filenames ',
      existingFacts: ['use kebab-case filenames'],
    }).reason,
    'duplicate',
  );

  const dupGate = await evaluateMemoryWorthinessGate({
    candidateText: '  Use  kebab-case  filenames ',
    existingFacts: ['use kebab-case filenames'],
    configPath,
    env: makeEnabledEnv(),
    transport: fetchFn,
  });
  assert.equal(dupGate.decision, 'skip');
  assert.equal(dupGate.gate, 'precheck');
  assert.equal(dupGate.reason, 'duplicate');
  assert.equal(fetchFn.callCount(), 0);
});

test('memory worthiness gate allows candidates cleanly with zero calls when judgment is disabled', async (t) => {
  const dir = await fs.mkdtemp(path.join(os.tmpdir(), 'aios-context-gates-disabled-'));
  t.after(async () => fs.rm(dir, { recursive: true, force: true }));
  const configPath = path.join(dir, 'missing-judgment.json');
  const fetchFn = scriptedFetch([]);

  const result = await evaluateMemoryWorthinessGate({
    candidateText: 'Rex projections default to full unless --entry-only is passed.',
    configPath,
    env: {},
    transport: fetchFn,
  });
  assert.equal(result.decision, 'allow');
  assert.equal(result.gate, 'disabled');
  assert.equal(fetchFn.callCount(), 0);
});

test('memory worthiness gate maps System One verdict signals to allow / hold / skip and honors onError', async (t) => {
  const { configPath } = await setupEnabledConfig(t);
  const env = makeEnabledEnv();

  const allowFetch = scriptedFetch([{
    body: { answers: { [MEMORY_WORTHINESS_QUESTION_ID]: { type: 'noul', noul: 0.92 } } },
  }]);
  const allowed = await evaluateMemoryWorthinessGate({
    candidateText: 'Rex client projections isolate marker metadata via .rex-projection.json.',
    configPath,
    env,
    transport: allowFetch,
  });
  assert.equal(allowed.decision, 'allow');
  assert.equal(allowed.gate, 'judgment');
  assert.equal(allowFetch.callCount(), 1);

  const holdFetch = scriptedFetch([{
    body: { answers: { [MEMORY_WORTHINESS_QUESTION_ID]: { type: 'noul', noul: 0.65 } } },
  }]);
  const held = await evaluateMemoryWorthinessGate({
    candidateText: 'Consider naming helper functions cleanly in new modules.',
    configPath,
    env,
    transport: holdFetch,
  });
  assert.equal(held.decision, 'hold');

  const skipFetch = scriptedFetch([{
    body: { answers: { [MEMORY_WORTHINESS_QUESTION_ID]: { type: 'noul', noul: 0.25 } } },
  }]);
  const skipped = await evaluateMemoryWorthinessGate({
    candidateText: 'Ok got it thanks we can continue checking next step.',
    configPath,
    env,
    transport: skipFetch,
  });
  assert.equal(skipped.decision, 'skip');

  const failFetch = scriptedFetch([
    { ok: false, status: 500, body: { error: 'boom' } },
  ]);
  const failed = await evaluateMemoryWorthinessGate({
    candidateText: 'Durable error policy check candidate statement.',
    configPath,
    env,
    onError: 'abort',
    transport: failFetch,
  });
  assert.equal(failed.decision, 'skip');
  assert.equal(failed.gate, 'error');
});

test('skill selection gate passes through when empty, within budget, or disabled', async (t) => {
  const { configPath } = await setupEnabledConfig(t);
  const fetchFn = scriptedFetch([]);
  const twoSkills = [
    { id: 'rex-implement', description: 'Implement approved plan' },
    { id: 'rex-code-review', description: 'Review diff' },
  ];

  const pre = precheckSkillCandidates({ taskSummary: 'Implement feature X', candidates: twoSkills, maxSelected: 3 });
  assert.equal(pre.passthrough, true);
  assert.equal(pre.reason, 'within_budget');

  const emptyTask = await evaluateSkillSelectionGate({
    taskSummary: '   ',
    candidates: [
      ...twoSkills,
      { id: 'rex-debug', description: 'Debug' },
      { id: 'rex-pr', description: 'Author PR' },
    ],
    maxSelected: 2,
    configPath,
    env: makeEnabledEnv(),
    transport: fetchFn,
  });
  assert.equal(emptyTask.gate, 'precheck');
  assert.equal(emptyTask.reason, 'empty_task');
  assert.equal(emptyTask.selected.length, 4);
  assert.equal(fetchFn.callCount(), 0);

  const disabled = await evaluateSkillSelectionGate({
    taskSummary: 'Debug flaky test',
    candidates: [
      ...twoSkills,
      { id: 'rex-debug', description: 'Debug' },
      { id: 'rex-pr', description: 'Author PR' },
    ],
    maxSelected: 2,
    configPath: path.join(path.dirname(configPath), 'missing.json'),
    env: {},
    transport: fetchFn,
  });
  assert.equal(disabled.gate, 'disabled');
  assert.equal(disabled.selected.length, 4);
  assert.equal(fetchFn.callCount(), 0);
});

test('skill selection gate ranks batched candidates by probability and fails open on error', async (t) => {
  const { configPath } = await setupEnabledConfig(t);
  const env = makeEnabledEnv();
  const candidates = [
    { id: 'frontend-design', description: 'Build React UI' },
    { id: 'rex-debug', description: 'Root-cause evidence debugging' },
    { id: 'rex-code-review', description: 'Standards code review' },
    { id: 'rex-tdd', description: 'Test-driven loop' },
  ];

  const batchFetch = scriptedFetch([{
    body: {
      answers: {
        skill_0: { type: 'noul', noul: 0.15 },
        skill_1: { type: 'noul', noul: 0.91 },
        skill_2: { type: 'noul', noul: 0.62 },
        skill_3: { type: 'noul', noul: 0.85 },
      },
    },
  }]);

  const filtered = await evaluateSkillSelectionGate({
    taskSummary: 'Investigate failing integration test and add regression coverage',
    candidates,
    maxSelected: 2,
    configPath,
    env,
    transport: batchFetch,
  });
  assert.equal(batchFetch.callCount(), 1);
  assert.equal(filtered.gate, 'judgment');
  assert.deepEqual(filtered.selected.map((s) => s.id), ['rex-debug', 'rex-tdd']);

  const errorFetch = scriptedFetch([
    { ok: false, status: 500, body: { error: 'upstream error' } },
  ]);
  const failedOpen = await evaluateSkillSelectionGate({
    taskSummary: 'Investigate failing integration test',
    candidates,
    maxSelected: 2,
    configPath,
    env,
    transport: errorFetch,
  });
  assert.equal(failedOpen.gate, 'error');
  assert.equal(failedOpen.selected.length, 4);
});

test('rex projection --entry-only parses flag and prunes only .rex-projection.json dirs', async (t) => {
  const parsedDefault = parseRexClientProjectionArgs([]);
  assert.equal(parsedDefault.mode, undefined);
  const parsedEntryOnly = parseRexClientProjectionArgs(['--client', 'codex', '--entry-only']);
  assert.equal(parsedEntryOnly.mode, 'entry-only');
  assert.equal(parsedEntryOnly.client, 'codex');

  const root = await fs.mkdtemp(path.join(os.tmpdir(), 'aios-rex-entry-only-'));
  t.after(async () => fs.rm(root, { recursive: true, force: true }));

  const targetRoot = path.join(root, '.codex', 'skills');
  await fs.mkdir(path.join(targetRoot, 'rex-workflow'), { recursive: true });
  await fs.writeFile(path.join(targetRoot, 'rex-workflow', '.rex-projection.json'), '{"skill":"rex-workflow"}\n');
  await fs.mkdir(path.join(targetRoot, 'rex-implement'), { recursive: true });
  await fs.writeFile(path.join(targetRoot, 'rex-implement', '.rex-projection.json'), '{"skill":"rex-implement"}\n');
  await fs.mkdir(path.join(targetRoot, 'user-custom-skill'), { recursive: true });
  await fs.writeFile(path.join(targetRoot, 'user-custom-skill', 'SKILL.md'), '# custom');

  const outcome = pruneRexProjectionToEntryOnly({ targetRoot });
  assert.deepEqual(outcome.kept, ['rex-workflow']);
  assert.deepEqual(outcome.pruned, ['rex-implement']);

  const workflowMarker = JSON.parse(await fs.readFile(path.join(targetRoot, 'rex-workflow', '.rex-projection.json'), 'utf8'));
  assert.equal(workflowMarker.projectionMode, 'entry-only');

  const remaining = await fs.readdir(targetRoot);
  assert.deepEqual(remaining.sort(), ['rex-workflow', 'user-custom-skill']);

  await assert.rejects(
    () => installRexClientProjections({ rootDir: root, mode: 'invalid-mode' }),
    /unknown rex projection mode/i,
  );
});
