import test from 'node:test';
import assert from 'node:assert/strict';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import process from 'node:process';
import { listLocalAgents, removeLocalAgent, runLocalAgentPreflight, saveLocalAgent } from '../../lib/bot/local-agent-config.mjs';

test('local agent config requires a passing preflight before saving and never exposes env values', () => {
  const root = fs.mkdtempSync(path.join(os.tmpdir(), 'aios-local-agent-'));
  const file = path.join(root, 'local-agents.json');
  const entry = { id: 'fixture-local', command: process.execPath, args: ['-e', 'process.stdout.write("ready")'], preflightArgs: [], env: { FIXTURE_SECRET: '${FIXTURE_SECRET}' } };
  try {
    const blocked = runLocalAgentPreflight({ ...entry, command: '' });
    assert.equal(blocked.ok, false);
    const before = listLocalAgents(file);
    assert.equal(saveLocalAgent(entry, { file, expectedRevision: before.revision, confirm: false }).error, 'confirmation-required');
    const saved = saveLocalAgent(entry, { file, expectedRevision: before.revision, confirm: true });
    assert.equal(saved.ok, true);
    assert.equal(saved.agent.env.FIXTURE_SECRET, '${FIXTURE_SECRET}');
    assert.equal(listLocalAgents(file).agents[0].verified, true);
    const removed = removeLocalAgent('fixture-local', { file, expectedRevision: saved.revision, confirm: true });
    assert.equal(removed.ok, true);
  } finally { fs.rmSync(root, { recursive: true, force: true }); }
});
