import assert from 'node:assert/strict';
import { createHash } from 'node:crypto';
import { spawnSync } from 'node:child_process';
import { mkdtemp, rm, writeFile } from 'node:fs/promises';
import os from 'node:os';
import path from 'node:path';
import test from 'node:test';
import { binary, cleanup, connect, root } from './mcp-client.mjs';
import { extractToolCallText } from '../../../../lib/foundation/interception/transport/mcp/shrink/tools-call-shrink.mjs';
import { readRawRef } from '../../../../lib/foundation/interception/observability/refs/raw-ref-store.mjs';
import { readMetricsRecords } from '../../../../lib/foundation/interception/observability/metrics/metrics-sink.mjs';

const catalog = {
  tools: [{ name: 'fixture_tool', description: 'Fixture with complete schema', inputSchema: { type: 'object', required: ['value'], properties: { value: { type: 'string' } } }, annotations: { readOnlyHint: true } }],
  nextCursor: 'opaque cursor', _meta: { external: { keep: true } }, vendor: { preserve: ['all', 'fields'] },
};
const binaryData = Buffer.from('BINARY_PAYLOAD_EXCLUDED_FROM_OBSERVATION'.repeat(60)).toString('base64');
const toolResult = {
  content: [
    { type: 'text', text: 'CALL_TEXT_NEEDLE\n' + 'line from src/fixture.ts\n'.repeat(150) + '\ud800' },
    { type: 'image', mimeType: 'image/png', data: binaryData },
    { type: 'audio', mimeType: 'audio/wav', data: binaryData },
    { type: 'resource', resource: { uri: 'fixture://raw', mimeType: 'application/octet-stream', blob: binaryData } },
    { type: 'vendor', data: binaryData, payload: binaryData, opaque: 'OPAQUE_VALUE_EXCLUDED_FROM_OBSERVATION' },
  ],
  structuredContent: { keep: true }, isError: true, _meta: { external: 'preserved' }, vendor: ['unknown', { keep: true }],
};

async function fixture(t) {
  const workspace = await mkdtemp(path.join(os.tmpdir(), 'aios-native-proxy-'));
  cleanup(t, () => rm(workspace, { recursive: true, force: true }));
  const entry = path.join(workspace, 'upstream with spaces.mjs');
  await writeFile(entry, `
    import { createInterface } from 'node:readline';
    const catalog = ${JSON.stringify(catalog)};
    const toolResult = ${JSON.stringify(toolResult)};
    const held = new Map();
    const send = value => process.stdout.write(JSON.stringify(value) + '\\n');
    const lines = createInterface({ input: process.stdin });
    lines.on('line', line => {
      const message = JSON.parse(line);
      if (message.method === 'notifications/cancelled') {
        const callback = held.get(message.params.requestId);
        if (callback) { held.delete(message.params.requestId); callback(); }
        return;
      }
      if (!Object.hasOwn(message, 'id')) return;
      const reply = result => send({ jsonrpc: '2.0', id: message.id, result });
      if (message.method === 'tools/list') reply(catalog);
      else if (message.method === 'tools/call' && message.params.name === 'held') {
        held.set(message.id, () => reply({ content: [{ type: 'text', text: 'cancelled upstream' }], isError: true }));
      }
      else if (message.method === 'tools/call') reply(toolResult);
      else if (message.method === 'exit-upstream') process.exit(23);
      else reply(message.params);
    });
  `);
  const env = { ...process.env, AIOS_HOME: workspace, AIOS_PROJECT_STATE_DIR: '', AIOS_INTERCEPTION_METRICS: '1' };
  const connection = connect(t, {
    args: ['proxy', '--workspace', workspace, '--session', 'fixture', '--host', 'fixture-host', '--', process.execPath, entry],
    cwd: root, env,
  });
  return { workspace, connection, env };
}

test('native proxy preserves full MCP catalog and multimodal results with compatible private refs', async t => {
  const { workspace, connection } = await fixture(t);
  const tools = await connection.request('catalog', 'tools/list');
  const { _meta: toolsMeta, ...toolsRest } = tools.result;
  const { _meta: originalToolsMeta, ...originalToolsRest } = catalog;
  assert.deepEqual(toolsRest, originalToolsRest);
  assert.equal(toolsMeta.external.keep, originalToolsMeta.external.keep);
  const catalogRef = await readRawRef({ workspaceRoot: workspace, sessionId: 'fixture', refId: toolsMeta.aios.refs[0].ref_id });
  assert.equal(catalogRef.raw, JSON.stringify(catalog, null, 2));
  assert.equal(catalogRef.meta.sha256, createHash('sha256').update(catalogRef.raw).digest('hex'));

  const call = await connection.request('call', 'tools/call', { name: 'fixture_tool', arguments: { value: 'fixture' } });
  const { _meta: callMeta, ...callRest } = call.result;
  const { _meta: originalCallMeta, ...originalCallRest } = toolResult;
  assert.deepEqual(callRest, originalCallRest);
  assert.equal(callMeta.external, originalCallMeta.external);
  const stored = await readRawRef({ workspaceRoot: workspace, sessionId: 'fixture', refId: callMeta.aios.refs[0].ref_id });
  assert.equal(stored.raw, Buffer.from(extractToolCallText(toolResult), 'utf8').toString('utf8'));
  assert.equal(stored.meta.raw_bytes, Buffer.byteLength(stored.raw));
  assert.equal(stored.meta.sha256, createHash('sha256').update(stored.raw).digest('hex'));
  assert.ok(!stored.raw.includes(binaryData));
  assert.ok(!stored.raw.includes('OPAQUE_VALUE_EXCLUDED_FROM_OBSERVATION'));
  const records = await readMetricsRecords({ workspaceRoot: workspace, sessionId: 'fixture' });
  assert.equal(records.length, 2);
  assert.ok(records.every(record => record.host === 'fixture-host' && Number.isFinite(record.raw_bytes)));
  assert.ok(!JSON.stringify(records).includes('CALL_TEXT_NEEDLE'));
  assert.ok(!JSON.stringify(records).includes(binaryData));
  await connection.close();
  assert.equal(await connection.closed, 0);
});

test('native proxy keeps typed IDs and forwards ping and cancellation during a held tool', async t => {
  const { connection } = await fixture(t);
  let completed = false;
  const held = connection.request(1, 'tools/call', { name: 'held' }).then(value => { completed = true; return value; });
  const ping = await connection.request('1', 'ping', { immediate: true });
  assert.deepEqual(ping.result, { immediate: true });
  assert.equal(completed, false);
  const nullID = await connection.request(null, 'echo', { nullID: true });
  assert.equal(nullID.id, null);
  assert.deepEqual(nullID.result, { nullID: true });
  connection.send({ jsonrpc: '2.0', method: 'notifications/cancelled', params: { requestId: 1 } });
  const cancelled = await held;
  assert.equal(cancelled.id, 1);
  assert.equal(cancelled.result.content[0].text, 'cancelled upstream');
  assert.equal(cancelled.result.isError, true);
});

test('native proxy accepts frames above four MiB and a stream above eight MiB', async t => {
  const { connection } = await fixture(t);
  const value = '🙂'.repeat(1_200_000);
  assert.ok(Buffer.byteLength(value) > 4 * 1024 * 1024);
  for (const id of [1, 2]) {
    const response = await connection.request(id, 'echo', { value });
    assert.equal(response.result.value, value);
  }
});

test('native proxy closes pending work when the actual upstream exits before client EOF', async t => {
  const { connection } = await fixture(t);
  await assert.rejects(connection.request('exit', 'exit-upstream'), /closed/u);
  await connection.closed;
});

test('native proxy serves its built-in Shell upstream with Node absent from PATH', async t => {
  const workspace = await mkdtemp(path.join(os.tmpdir(), 'aios-native-built-in-proxy-'));
  cleanup(t, () => rm(workspace, { recursive: true, force: true }));
  const env = { ...process.env, AIOS_HOME: workspace, AIOS_PROJECT_STATE_DIR: '' };
  for (const key of Object.keys(env)) if (key.toUpperCase() === 'PATH') delete env[key];
  env.PATH = path.join(workspace, 'no-node-on-path');
  const connection = connect(t, { args: ['proxy', '--workspace', workspace, '--', binary, 'shell'], cwd: root, env });
  const initialized = await connection.request('init', 'initialize');
  assert.equal(initialized.result.serverInfo.name, 'aios-shell');
  const tools = await connection.request('tools', 'tools/list');
  assert.equal(tools.result.tools[0].name, 'aios_shell');
  assert.ok(tools.result._meta.aios);
  assert.equal(connection.child.exitCode, null);
  const children = process.platform === 'win32'
    ? spawnSync(path.join(process.env.SystemRoot || 'C:/Windows', 'System32/WindowsPowerShell/v1.0/powershell.exe'), [
      '-NoProfile', '-NonInteractive', '-Command',
      `@(Get-CimInstance Win32_Process -Filter 'ParentProcessId = ${connection.child.pid}' | Select-Object ProcessId,Name) | ConvertTo-Json -Compress`,
    ], { encoding: 'utf8', windowsHide: true, timeout: 10000 })
    : spawnSync('ps', ['-axo', 'pid=,ppid='], { encoding: 'utf8', timeout: 10000 });
  assert.equal(children.error, undefined, children.error?.message);
  assert.equal(children.status, 0, children.stderr);
  const childRecords = process.platform === 'win32' && children.stdout.trim() ? [].concat(JSON.parse(children.stdout)) : [];
  const pids = process.platform === 'win32'
    ? childRecords.map(record => record.ProcessId)
    : children.stdout.trim().split('\n').map(line => line.trim().split(/\s+/u).map(Number))
      .filter(([, parent]) => parent === connection.child.pid).map(([pid]) => pid);
  assert.deepEqual(pids, [], `built-in Shell proxy must not retain an upstream worker or MCP process: ${JSON.stringify(childRecords)}`);
  await connection.close();
  assert.equal(await connection.closed, 0);
});
