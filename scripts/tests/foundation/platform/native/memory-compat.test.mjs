import assert from 'node:assert/strict';
import fs from 'node:fs/promises';
import os from 'node:os';
import path from 'node:path';
import test from 'node:test';
import { binary, cleanup, connect, root, text } from './mcp-client.mjs';

async function observation(t, scenario, storage, native) {
  const workspace = await fs.mkdtemp(path.join(os.tmpdir(), 'aios-memory-compat-'));
  cleanup(t, () => fs.rm(workspace, { recursive: true, force: true }));
  const memo = path.join(workspace, '.aios', 'memo');
  await fs.mkdir(memo, { recursive: true });
  await fs.writeFile(path.join(memo, 'config.json'), JSON.stringify({ active: storage }));
  const row = {
    schemaVersion: 1, eventId: 'legacy-event', seq: 1, kind: 'memo', scope: 'project_shared',
    ts: '2020-01-01T00:00:00.000Z', refs: [], text: 'reviewneedle future fact',
    validAt: 'December 31, 2099 23:59:59',
  };
  async function seed(name, event) {
    const target = storage === 'file'
      ? path.join(memo, 'file', 'events.jsonl')
      : path.join(memo, 'split', 'events', 'default', name);
    await fs.mkdir(path.dirname(target), { recursive: true });
    await fs.writeFile(target, JSON.stringify(event) + '\n');
  }
  if (scenario === 'legacy-date') await seed('a.json', row);
  if (scenario === 'legacy-surrogate') await seed('a.json', { ...row, validAt: row.ts, text: 'reviewneedle \ud800 tail' });
  if (scenario === 'split-order') {
    for (const [file, word, eventId] of [['a.json', 'alpha', 'memo:\u00e9'], ['B.json', 'bravo', 'memo:e\u0301']]) {
      const legacy = { ...row, eventId, validAt: row.ts, text: `reviewneedle ${word}` };
      delete legacy.seq;
      await seed(file, legacy);
    }
  }
  const connection = connect(t, {
    command: native ? binary : process.execPath,
    args: native ? ['memory'] : [path.join(root, 'scripts/memory-mcp-server.mjs')],
    cwd: workspace,
    env: { ...process.env, AIOS_WORKSPACE_ROOT: workspace, AIOS_PROJECT_STATE_DIR: '', AIOS_HOME: workspace, AIOS_NO_WORKSPACE_REGISTRY: '1' },
  });
  const args = scenario === 'input-surrogate'
    ? { name: 'memory_write', arguments: { text: 'reviewneedle \ud800 tail' } }
    : scenario === 'agent-case' || scenario === 'agent-unicode17'
      ? { name: 'memory_write', arguments: { text: 'reviewneedle', agent: scenario === 'agent-case' ? '\u039f\u03a3' : '\ua7cb\u1c89\ua7cc\ua7da\u{10d50}\u{16ea0}\u03a3' } }
      : { name: 'memory_recall', arguments: { query: 'reviewneedle', limit: 20 } };
  const response = await connection.request(1, 'tools/call', args);
  assert.equal(response.result?.isError, undefined, JSON.stringify(response));
  const content = text(response).replace(/^Memo stored: .*? — /u, 'Memo stored: EVENT — ');
  if (scenario === 'input-surrogate' || scenario === 'agent-case' || scenario === 'agent-unicode17') {
    const target = storage === 'file' ? path.join(memo, 'file', 'events.jsonl') : path.join(memo, 'split', 'events', 'default');
    const raw = storage === 'file'
      ? await fs.readFile(target, 'utf8')
      : await fs.readFile(path.join(target, (await fs.readdir(target))[0]), 'utf8');
    const event = JSON.parse(raw.trim());
    return { content, text: event.text, agent: event.agent, provenance: event.provenance?.producer };
  }
  return content;
}

for (const storage of ['file', 'split']) {
  for (const scenario of ['legacy-date', 'input-surrogate', 'legacy-surrogate', 'agent-case', 'agent-unicode17']) {
    test(`native ${storage} memory preserves ${scenario}`, async t => {
      const actual = await observation(t, scenario, storage, true);
      const expected = await observation(t, scenario, storage, false);
      assert.deepEqual(actual, expected);
    });
  }
}

test('native split memory keeps locale traversal for tied legacy records', async t => {
  const actual = await observation(t, 'split-order', 'split', true);
  const expected = await observation(t, 'split-order', 'split', false);
  assert.deepEqual(actual, expected);
});
