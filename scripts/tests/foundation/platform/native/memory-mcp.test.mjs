import assert from 'node:assert/strict';
import { spawnSync } from 'node:child_process';
import { mkdir, mkdtemp, readFile, readdir, rm, writeFile } from 'node:fs/promises';
import os from 'node:os';
import path from 'node:path';
import { pathToFileURL } from 'node:url';
import test from 'node:test';

import { appendMemoEvent, readPinnedMemo, setActiveMemoStorage } from '../../../../lib/memory/memo/storage.mjs';
import { pinnedServeReceipt } from '../../../../lib/memory/memo/storage/govern/pinned.mjs';
import { binary, cleanup, connect, root, text } from './mcp-client.mjs';

function readLegacyMemos(fixture, storage) {
  const source = pathToFileURL(path.join(root, 'scripts/lib/memory/memo/storage.mjs')).href;
  const script = `import fs from 'node:fs';
const {listMemoEvents} = await import(process.argv[1]);
const input = JSON.parse(fs.readFileSync(0, 'utf8'));
console.log(JSON.stringify(await listMemoEvents(input.root, {storage: input.storage})));`;
  const result = spawnSync(process.execPath, ['--input-type=module', '-e', script, source], {
    env: fixture.env, input: JSON.stringify({ root: fixture.workspace, storage }),
    encoding: 'utf8', windowsHide: true, timeout: 10_000,
  });
  assert.equal(result.error, undefined, result.error?.message);
  assert.equal(result.status, 0, result.stderr);
  return JSON.parse(result.stdout);
}

async function fixture(t, storage = 'file') {
  const base = await mkdtemp(path.join(os.tmpdir(), 'aios-native-memory-'));
  cleanup(t, () => rm(base, { recursive: true, force: true }));
  const workspace = path.join(base, 'project');
  const home = path.join(base, 'home');
  await mkdir(workspace, { recursive: true });
  await mkdir(home, { recursive: true });
  const env = {
    ...process.env, AIOS_WORKSPACE_ROOT: workspace, AIOS_PROJECT_STATE_DIR: '',
    AIOS_HOME: home, AIOS_NO_WORKSPACE_REGISTRY: '0',
  };
  await setActiveMemoStorage(workspace, storage, { env });
  const goEnv = { ...env };
  for (const key of Object.keys(goEnv)) if (key.toUpperCase() === 'PATH') delete goEnv[key];
  goEnv.PATH = path.join(base, 'no-node-on-path');
  const native = connect(t, { command: binary, args: ['memory'], cwd: workspace, env: goEnv });
  const oracle = connect(t, { command: process.execPath, args: [path.join(root, 'scripts/memory-mcp-server.mjs')], cwd: workspace, env });
  let id = 0;
  return {
    workspace, home, env, native, oracle,
    append: options => appendMemoEvent({ workspaceRoot: workspace, storage, ...options, env }),
    async compare(method, params = {}) {
      const requestID = ++id;
      const [actual, expected] = await Promise.all([
        native.request(requestID, method, params), oracle.request(requestID, method, params),
      ]);
      assert.deepEqual(actual, expected);
      return actual;
    },
    call: (connection, name, args) => connection.request(++id, 'tools/call', { name, arguments: args }),
  };
}

test('native memory keeps the existing MCP identity, schema, ping and error results', async t => {
  const f = await fixture(t);
  await f.compare('initialize', { protocolVersion: '2024-11-05', capabilities: {}, clientInfo: { name: 'memory-test', version: '1' } });
  await f.compare('tools/list');
  await f.compare('ping');
  await f.compare('tools/call', { name: 'unknown', arguments: {} });
  await f.compare('tools/call', { name: 'memory_recall', arguments: { query: ' ' } });
  await f.compare('tools/call', { name: 'memory_write', arguments: {} });
  await f.compare('tools/call', { name: 'memory_checkpoint', arguments: { text: '' } });
  for (const args of [null, false, 7, 'text', []]) {
    for (const name of ['memory_recall', 'memory_write', 'memory_checkpoint']) {
      await f.compare('tools/call', { name, arguments: args });
    }
  }
});

for (const storage of ['file', 'split']) {
  test(`native memory ${storage} writes remain readable by the existing store`, async t => {
    const f = await fixture(t, storage);
    const value = 'Native durable memo 你好 world';
    const response = await f.call(f.native, 'memory_write', { text: `  ${value}  `, agent: 'Example-Agent' });
    assert.match(text(response), /^Memo stored: memo:default:/u);
    assert.ok(text(response).endsWith(` — ${value}`));
    const rows = readLegacyMemos(f, storage);
    assert.equal(rows.length, 1);
    assert.equal(rows[0].text, value);
    assert.equal(rows[0].scope, 'project_shared');
    assert.equal(rows[0].agent, 'example-agent');
    assert.equal(rows[0].claimStatus, 'verified');
    assert.equal(rows[0].provenance.trust, 'local_manual');
    assert.equal(rows[0].seq, 1);
    const registry = path.join(f.home, '.aios', 'workspaces');
    const files = await readdir(registry);
    assert.equal(files.length, 1);
    const raw = await readFile(path.join(registry, files[0]), 'utf8');
    assert.doesNotMatch(raw, /Native durable memo/u);
    assert.equal(JSON.parse(raw).path, f.workspace);

    const checkpoint = await f.call(f.native, 'memory_checkpoint', { text: 'Go milestone ✅' });
    const content = await readPinnedMemo(f.workspace, { storage, env: f.env });
    assert.equal(content, '[checkpoint] Go milestone ✅\n');
    const receipt = pinnedServeReceipt(content);
    assert.equal(text(checkpoint), `Checkpoint pinned and served: Go milestone ✅ (window ${receipt.chars}/${receipt.maxChars} chars, ${receipt.entriesIncluded}/${receipt.entriesTotal} entries served)`);
  });
}

test('native memory recall matches all legacy sources, Unicode scores and visibility filtering', async t => {
  const f = await fixture(t);
  await f.append({ text: 'deployment checklist keeps the launch pipeline reproducible', agent: 'fixture' });
  await f.append({ text: '写完文章后点击发布按钮，小红书内容进入审核流程。', agent: 'fixture', entities: ['小红书'] });
  await f.append({ text: 'hidden private deployment credential', scope: 'agent_private', agent: 'other-agent' });
  await f.append({ text: 'unverified candidate deployment note', runtimeIdentity: { principalId: 'fixture-agent', producerType: 'agent', agentId: 'fixture-agent', capabilities: [] } });
  await mkdir(path.join(f.workspace, 'docs', 'plans'), { recursive: true });
  await mkdir(path.join(f.workspace, 'scripts'), { recursive: true });
  await mkdir(path.join(f.workspace, '.aios', 'context-db', 'index'), { recursive: true });
  await writeFile(path.join(f.workspace, 'README.md'), 'deployment guide and launch notes');
  await writeFile(path.join(f.workspace, 'docs', 'plans', 'launch.md'), 'deployment launch plan');
  await writeFile(path.join(f.workspace, 'scripts', 'launch.mjs'), 'export const deployment = "launch";');
  await writeFile(path.join(f.workspace, '.aios', 'context-db', 'index', 'events.jsonl'), `${JSON.stringify({ eventId: 'event:fixture', sessionId: 'session-fixture', text: 'deployment session observation', ts: '2026-11-27T00:00:00.000Z', role: 'assistant', kind: 'message', refs: [] })}\n{malformed-index-row\n`);

  for (const query of ['deployment', '新文章怎么发布', '小红书', 'nonexistent lookup marker']) {
    const response = await f.compare('tools/call', { name: 'memory_recall', arguments: { query, limit: 20 } });
    assert.doesNotMatch(text(response), /hidden private|unverified candidate/u);
  }
  for (const limit of [1, 2.8, 0, '3', null, 'invalid', true, false, [], ['2'], {}, '1e-7', '1e21', '0x1fffffffffffffffffffff']) {
    await f.compare('tools/call', { name: 'memory_recall', arguments: { query: 'deployment', limit } });
  }
});

test('native memory preserves valid UTF-8 clipping in the public write response', async t => {
  const f = await fixture(t);
  const args = { text: `${'x'.repeat(198)}😀 suffix` };
  const actual = text(await f.call(f.native, 'memory_write', args));
  assert.match(actual, /^Memo stored: .+ — x+.*…$/u);
  assert.equal(actual.includes('\ufffd'), false, 'clipped UTF-8 response must not contain replacement chars');
});

test('native memory preserves valid UTF-8 in recall excerpts around supplementary characters', async t => {
  for (const scenario of ['memo-prefix', 'excerpt-end', 'excerpt-start']) {
    await t.test(scenario, async child => {
      const f = await fixture(child);
      if (scenario === 'memo-prefix') {
        await f.append({ text: `${'x'.repeat(278)}😀 tail deployment`, agent: 'fixture' });
      } else {
        const content = scenario === 'excerpt-end'
          ? `${'A'.repeat(100)}deployment${'B'.repeat(189)}😀 tail`
          : `${'A'.repeat(50)}😀${'B'.repeat(79)}deployment tail`;
        await writeFile(path.join(f.workspace, 'README.md'), content);
      }
      const response = await f.call(f.native, 'memory_recall', { query: 'deployment', limit: 20 });
      assert.equal(response.result?.isError, undefined, JSON.stringify(response));
      const out = text(response);
      assert.match(out, scenario === 'memo-prefix' ? /x+/u : /deployment/u);
      assert.equal(out.includes('\ufffd'), false, 'recall excerpt must remain valid UTF-8');
    });
  }
});

test('native memory lock waits leave ping responsive and cancellation preserves the foreign lock', async t => {
  const f = await fixture(t);
  const lock = path.join(f.workspace, '.aios', 'memo', '.locks', 'canonical-events.lock');
  const metadata = `${JSON.stringify({ schemaVersion: 1, lockId: 'foreign-fixture', pid: process.pid, acquiredAt: new Date().toISOString() })}\n`;
  await mkdir(path.dirname(lock), { recursive: true });
  await writeFile(lock, metadata);
  const pending = f.native.request('blocked-write', 'tools/call', { name: 'memory_write', arguments: { text: 'must not append' } });
  assert.deepEqual((await f.native.request('control-ping', 'ping')).result, {});
  f.native.send({ jsonrpc: '2.0', method: 'notifications/cancelled', params: { requestId: 'blocked-write' } });
  const response = await pending;
  assert.equal(response.result.isError, true);
  assert.match(text(response), /cancel/iu);
  assert.equal(await readFile(lock, 'utf8'), metadata);
});
