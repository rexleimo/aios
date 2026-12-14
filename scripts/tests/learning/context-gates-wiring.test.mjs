import assert from 'node:assert/strict';
import fs from 'node:fs/promises';
import os from 'node:os';
import path from 'node:path';
import test from 'node:test';

import {
  DEFAULT_VENDOR_CONFIG,
  defaultJudgmentConfig,
  writeJudgmentConfig,
} from '../../lib/learning/judgment/config.mjs';
import {
  detectRexProjectionMode,
  installRexClientProjections,
} from '../../lib/clients/rex-harness/client-projection.mjs';
import { runJudgmentCommand } from '../../lib/learning/judgment/cli.mjs';
import { parseJudgmentArgs } from '../../lib/tooling/cli/parse-args/govern/judgment.mjs';
import { handleMemoAddCommand } from '../../lib/memory/memo/cli/commands/ops/events.mjs';
import { splitFlags } from '../../lib/memory/memo/cli/core/flags.mjs';
import {
  loadMemoStorageApi,
  getActiveMemoStorage,
} from '../../lib/memory/memo/cli/core/storage-api.mjs';

function makeEnabledConfig(configPath) {
  const cfg = defaultJudgmentConfig();
  cfg.vendors.typesafe = {
    ...DEFAULT_VENDOR_CONFIG,
    enabled: true,
    actFloor: 0.8,
    confirmFloor: 0.5,
  };
  writeJudgmentConfig(cfg, { configPath });
}

function scriptedFetch(responses) {
  let calls = 0;
  const fn = async () => {
    const idx = Math.min(calls, responses.length - 1);
    calls += 1;
    const item = responses[idx];
    return {
      ok: item.ok ?? true,
      status: item.status ?? 200,
      headers: { get: () => item.requestId ?? 'req-wiring' },
      json: async () => item.body,
    };
  };
  fn.callCount = () => calls;
  return fn;
}

function captureIo() {
  const lines = [];
  return {
    lines,
    io: {
      log: (msg) => lines.push(String(msg)),
      warn: (msg) => lines.push(String(msg)),
      error: (msg) => lines.push(String(msg)),
    },
  };
}

function captureStdout() {
  let text = '';
  return {
    stdout: { write: (chunk) => { text += String(chunk); } },
    read: () => text,
  };
}

test('installRexClientProjections mode=auto preserves entry-only across updates and keeps full as full', async (t) => {
  const rootDir = path.resolve('.');
  const projectRoot = await fs.mkdtemp(path.join(os.tmpdir(), 'aios-rex-auto-mode-'));
  t.after(async () => fs.rm(projectRoot, { recursive: true, force: true }));

  const codexRoot = path.join(projectRoot, '.codex', 'skills');
  assert.equal(detectRexProjectionMode({ targetRoot: codexRoot }), 'full');

  const entryInstall = await installRexClientProjections({
    rootDir,
    projectRoot,
    client: 'codex',
    scope: 'project',
    mode: 'entry-only',
    io: { log: () => {} },
  });
  assert.equal(entryInstall.status, 'installed');
  assert.deepEqual(entryInstall.conflicts, []);
  assert.equal(detectRexProjectionMode({ targetRoot: codexRoot }), 'entry-only');
  assert.deepEqual(await fs.readdir(codexRoot), ['rex-workflow']);

  const autoUpdate = await installRexClientProjections({
    rootDir,
    projectRoot,
    client: 'codex',
    scope: 'project',
    mode: 'auto',
    io: { log: () => {} },
  });
  assert.equal(autoUpdate.mode, 'auto');
  assert.equal(autoUpdate.status, 'unchanged');
  assert.deepEqual(autoUpdate.conflicts, []);
  assert.deepEqual(await fs.readdir(codexRoot), ['rex-workflow']);
  assert.equal(detectRexProjectionMode({ targetRoot: codexRoot }), 'entry-only');

  const fullRestore = await installRexClientProjections({
    rootDir,
    projectRoot,
    client: 'codex',
    scope: 'project',
    mode: 'full',
    io: { log: () => {} },
  });
  assert.equal(fullRestore.status, 'installed');
  assert.deepEqual(fullRestore.conflicts, []);
  assert.equal(detectRexProjectionMode({ targetRoot: codexRoot }), 'full');
  assert.ok((await fs.readdir(codexRoot)).length > 1);

  const geminiRoot = path.join(projectRoot, '.gemini', 'skills');
  await installRexClientProjections({
    rootDir,
    projectRoot,
    client: 'gemini',
    scope: 'project',
    mode: 'auto',
    io: { log: () => {} },
  });
  const geminiSkills = await fs.readdir(geminiRoot);
  assert.ok(geminiSkills.length > 1);
  assert.equal(detectRexProjectionMode({ targetRoot: geminiRoot }), 'full');
});

test('memo add worthiness gate skips overhead when disabled, blocks junk when enabled, and honors --no-gate', async (t) => {
  const dir = await fs.mkdtemp(path.join(os.tmpdir(), 'aios-memo-gate-wiring-'));
  t.after(async () => fs.rm(dir, { recursive: true, force: true }));
  const workspaceRoot = path.join(dir, 'ws');
  await fs.mkdir(workspaceRoot, { recursive: true });
  const missingConfig = path.join(dir, 'no-judgment.json');
  const enabledConfig = path.join(dir, 'judgment.json');
  makeEnabledConfig(enabledConfig);

  const storageApi = await loadMemoStorageApi();
  const storage = await getActiveMemoStorage(workspaceRoot, storageApi);

  const disabledCapture = captureIo();
  const noopFetch = scriptedFetch([]);
  await handleMemoAddCommand({
    secondary: 'ok short',
    rest: [],
    workspaceRoot,
    activeSpace: 'default',
    workspaceMemoEntryMaxChars: 1200,
    io: disabledCapture.io,
    env: { AIOS_HOME: dir },
    deps: { configPath: missingConfig, homeDir: dir, transport: noopFetch },
  });
  assert.equal(noopFetch.callCount(), 0);
  const afterDisabled = await storageApi.listMemoEvents(workspaceRoot, { storage, space: 'default', limit: 10 });
  assert.equal(afterDisabled.length, 1);

  const rejectCapture = captureIo();
  const rejectFetch = scriptedFetch([{
    body: { answers: { memory_worthiness: { type: 'noul', noul: 0.15 } } },
  }]);
  await handleMemoAddCommand({
    secondary: 'Thanks we can check next step now',
    rest: [],
    workspaceRoot,
    activeSpace: 'default',
    workspaceMemoEntryMaxChars: 1200,
    io: rejectCapture.io,
    env: { AIOS_HOME: dir, TYPESAFE_API_KEY: 'test-key' },
    deps: { configPath: enabledConfig, homeDir: dir, transport: rejectFetch },
  });
  assert.equal(rejectFetch.callCount(), 1);
  assert.match(rejectCapture.lines.join('\n'), /Memo not added.*--no-gate/i);
  const afterRejected = await storageApi.listMemoEvents(workspaceRoot, { storage, space: 'default', limit: 10 });
  assert.equal(afterRejected.length, 1);

  assert.equal(splitFlags(['ok', '--no-gate']).flags.gate, false);
  const bypassCapture = captureIo();
  await handleMemoAddCommand({
    secondary: 'Thanks we can check next step now',
    rest: ['--no-gate'],
    workspaceRoot,
    activeSpace: 'default',
    workspaceMemoEntryMaxChars: 1200,
    io: bypassCapture.io,
    env: { AIOS_HOME: dir, TYPESAFE_API_KEY: 'test-key' },
    deps: { configPath: enabledConfig, homeDir: dir, transport: rejectFetch },
  });
  assert.equal(rejectFetch.callCount(), 1);
  const afterBypass = await storageApi.listMemoEvents(workspaceRoot, { storage, space: 'default', limit: 10 });
  assert.equal(afterBypass.length, 2);
});

test('aios judgment select-skills parses CLI args and supports disabled passthrough + ranked JSON output', async (t) => {
  assert.throws(
    () => parseJudgmentArgs(['judgment', 'select-skills', '--task', 'fix bug']),
    /requires --candidates/,
  );

  const parsed = parseJudgmentArgs([
    'judgment',
    'select-skills',
    '--task', 'Fix memory leak',
    '--candidates', '[{"id":"rex-debug"}]',
    '--max', '2',
    '--json',
  ]);
  assert.equal(parsed.options.subcommand, 'select-skills');
  assert.equal(parsed.options.max, 2);
  assert.equal(parsed.options.json, true);

  const dir = await fs.mkdtemp(path.join(os.tmpdir(), 'aios-judgment-select-skills-'));
  t.after(async () => fs.rm(dir, { recursive: true, force: true }));
  const configPath = path.join(dir, 'judgment.json');
  makeEnabledConfig(configPath);

  const candidates = JSON.stringify([
    { id: 'frontend-design', description: 'UI components' },
    { id: 'rex-debug', description: 'Evidence-first debugging' },
    { id: 'rex-tdd', description: 'Test-driven changes' },
    { id: 'rex-pr', description: 'Open pull requests' },
  ]);

  const disabledOut = captureStdout();
  const disabledRes = await runJudgmentCommand(
    { subcommand: 'select-skills', task: 'Debug crash', candidates, max: 2, json: true, configPath: path.join(dir, 'missing.json') },
    { stdout: disabledOut.stdout, env: {}, homeDir: dir },
  );
  assert.equal(disabledRes.exitCode, 0);
  const disabledPayload = JSON.parse(disabledOut.read());
  assert.equal(disabledPayload.gate, 'disabled');
  assert.equal(disabledPayload.selected.length, 4);

  const rankedOut = captureStdout();
  const rankedFetch = scriptedFetch([{
    body: {
      answers: {
        skill_0: { type: 'noul', noul: 0.1 },
        skill_1: { type: 'noul', noul: 0.94 },
        skill_2: { type: 'noul', noul: 0.88 },
        skill_3: { type: 'noul', noul: 0.2 },
      },
    },
  }]);
  const rankedRes = await runJudgmentCommand(
    { subcommand: 'select-skills', task: 'Debug crash and write test', candidates, max: 2, json: true, configPath },
    { stdout: rankedOut.stdout, env: { TYPESAFE_API_KEY: 'test-key' }, homeDir: dir, transport: rankedFetch },
  );
  assert.equal(rankedRes.exitCode, 0);
  const rankedPayload = JSON.parse(rankedOut.read());
  assert.equal(rankedPayload.gate, 'judgment');
  assert.deepEqual(rankedPayload.selected.map((s) => s.id), ['rex-debug', 'rex-tdd']);
});
