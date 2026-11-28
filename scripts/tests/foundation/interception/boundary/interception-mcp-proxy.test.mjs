/* 中文注释：Interception 回归测试覆盖压缩、召回、指标和客户端配置，防止链路退化成 prompt-only。 */
import assert from 'node:assert/strict';
import { mkdtemp, rm, writeFile } from 'node:fs/promises';
import { spawn } from 'node:child_process';
import { createInterface } from 'node:readline';
import { fileURLToPath } from 'node:url';
import os from 'node:os';
import path from 'node:path';
import test from 'node:test';

import { createJsonRpcProxyHandler } from '../../../../lib/foundation/interception/transport/mcp/proxy/json-rpc-proxy.mjs';
import { readMetricsRecords } from '../../../../lib/foundation/interception/observability/metrics/metrics-sink.mjs';
import { readRawRef } from '../../../../lib/foundation/interception/observability/refs/raw-ref-store.mjs';

const SENTINEL = 'UNIQUE_MCP_RAW_PAYLOAD_SENTINEL';
const PROXY_ENTRY = fileURLToPath(new URL('../../../../aios-mcp-proxy.mjs', import.meta.url));

async function spawnProxy(t, source, { missing = false } = {}) {
  const workspace = await mkdtemp(path.join(os.tmpdir(), 'aios-proxy-lifetime-'));
  const fixture = path.join(workspace, 'upstream.mjs');
  await writeFile(fixture, source);
  const upstream = missing ? path.join(workspace, 'missing-upstream-executable') : process.execPath;
  const child = spawn(process.execPath, [PROXY_ENTRY, '--workspace', workspace, '--', upstream, fixture], {
    cwd: workspace, windowsHide: true, stdio: ['pipe', 'pipe', 'pipe'],
  });
  let stderr = '';
  child.stderr.on('data', data => { stderr += data; });
  const waiting = new Map();
  createInterface({ input: child.stdout }).on('line', line => {
    const message = JSON.parse(line);
    waiting.get(message.id)?.(message);
    waiting.delete(message.id);
  });
  const closed = new Promise(resolve => child.once('close', (code, signal) => resolve({ code, signal })));
  t.after(async () => {
    child.stdin.end();
    const timer = setTimeout(() => child.kill(), 3000);
    const result = await closed;
    clearTimeout(timer);
    await rm(workspace, { recursive: true, force: true });
    assert.deepEqual(result, { code: 0, signal: null }, stderr);
  });
  return (id, method = 'tools/call') => new Promise((resolve, reject) => {
    const timer = setTimeout(() => { waiting.delete(id); reject(new Error(`No response for request ${String(id)} after upstream termination`)); }, 2000);
    waiting.set(id, message => { clearTimeout(timer); resolve(message); });
    child.stdin.write(`${JSON.stringify({ jsonrpc: '2.0', id, method, params: { name: 'fixture' } })}\n`);
  });
}

for (const exitCode of [0, 17]) {
  test(`stdio proxy settles all pending and later requests after upstream exit ${exitCode}`, async t => {
    const call = await spawnProxy(t, `
      import {createInterface} from 'node:readline';
      let count = 0;
      for await (const line of createInterface({input: process.stdin})) {
        JSON.parse(line);
        if (++count === 3) process.exit(${exitCode});
      }
    `);
    const ids = [0, 'request-two', null];
    const responses = await Promise.all(ids.map(id => call(id)));
    for (let i = 0; i < ids.length; i++) {
      assert.equal(responses[i].id, ids[i]);
      assert.equal(typeof responses[i].error?.code, 'number');
      assert.match(responses[i].error.message, /upstream|transport/i);
    }
    const later = await call('after-exit');
    assert.equal(later.id, 'after-exit');
    assert.equal(typeof later.error?.code, 'number');
  });
}

test('stdio proxy returns correlated errors when upstream cannot start', async t => {
  const call = await spawnProxy(t, '', { missing: true });
  for (const id of [1, 'after-spawn-failure']) {
    const response = await call(id);
    assert.equal(response.id, id);
    assert.equal(typeof response.error?.code, 'number');
    assert.match(response.error.message, /upstream|transport/i);
  }
});

test('stdio proxy retains concurrent healthy responses and AIOS metadata', async t => {
  const call = await spawnProxy(t, `
    import {createInterface} from 'node:readline';
    for await (const line of createInterface({input: process.stdin})) {
      const request = JSON.parse(line);
      process.stdout.write(JSON.stringify({jsonrpc:'2.0',id:request.id,result:{content:[{type:'text',text:'healthy'}]}})+'\\n');
    }
  `);
  const results = await Promise.all([call(1), call('two')]);
  assert.deepEqual(results.map(result => result.id), [1, 'two']);
  for (const result of results) {
    assert.equal(result.result.content[0].text, 'healthy');
    assert.equal(result.result._meta.aios.type, 'aios.compact_packet');
  }
});

test('json-rpc proxy preserves multimodal tools/call content and stores AIOS metadata by ref', async () => {
  const workspaceRoot = await mkdtemp(path.join(os.tmpdir(), 'aios-mcp-proxy-'));
  const calls = [];
  const content = [
    { type: 'text', text: `HTML <main>${SENTINEL.repeat(20)}</main>` },
    { type: 'image', data: 'c2NyZWVuc2hvdC1ieXRlcw==', mimeType: 'image/png' },
    { type: 'audio', data: 'YXVkaW8tYnl0ZXM=', mimeType: 'audio/wav' },
    { type: 'resource', resource: { uri: 'file:///page-state.bin', mimeType: 'application/octet-stream', blob: 'cmVzb3VyY2UtYnl0ZXM=' } },
    { type: 'future-binary', payload: 'ZnV0dXJlLWJ5dGVz' },
  ];
  try {
    const handler = createJsonRpcProxyHandler({
      workspaceRoot,
      sessionId: 'mcp-session',
      host: 'generic-mcp',
      now: () => new Date('2026-05-23T00:00:00.000Z'),
      thresholds: { minRawBytes: 64 },
      metrics: { enabled: true },
      forward: async message => {
        calls.push(message);
        return {
          jsonrpc: '2.0',
          id: message.id,
          result: {
            content,
          },
        };
      },
    });

    const response = await handler({
      jsonrpc: '2.0',
      id: 7,
      method: 'tools/call',
      params: { name: 'page.get_html', arguments: {} },
    });

    assert.equal(response.jsonrpc, '2.0');
    assert.equal(response.id, 7);
    assert.equal(calls.length, 1);
    assert.deepEqual(response.result.content, content);
    assert.equal(response.result._meta.aios.refs.length, 1);
    assert.equal(JSON.stringify(response.result._meta.aios).includes(SENTINEL), false);
    assert.equal(JSON.stringify(response.result._meta.aios).includes(content[1].data), false);
    assert.equal(JSON.stringify(response.result._meta.aios).includes(content[2].data), false);
    assert.equal(JSON.stringify(response.result._meta.aios).includes(content[3].resource.blob), false);
    assert.equal(JSON.stringify(response.result._meta.aios).includes(content[4].payload), false);
    assert.equal(response.result._meta.aios.type, 'aios.compact_packet');

    const metrics = await readMetricsRecords({ workspaceRoot, sessionId: 'mcp-session' });
    assert.equal(metrics.length, 1);
    assert.equal(metrics[0].source, 'mcp');
    assert.equal(metrics[0].ref_id, response.result._meta.aios.refs[0].ref_id);
    assert.equal(metrics[0].saved_bytes, response.result._meta.aios.metrics.saved_bytes);
  } finally {
    await rm(workspaceRoot, { recursive: true, force: true });
  }
});

test('json-rpc proxy keeps tools/list MCP shape, stores full catalog ref, and records metrics', async () => {
  const workspaceRoot = await mkdtemp(path.join(os.tmpdir(), 'aios-mcp-proxy-'));
  try {
    const handler = createJsonRpcProxyHandler({
      workspaceRoot,
      sessionId: 'mcp-session',
      host: 'generic-mcp',
      now: () => new Date('2026-05-23T00:00:00.000Z'),
      metrics: { enabled: true },
      forward: async message => ({
        jsonrpc: '2.0',
        id: message.id,
        result: {
          tools: [
            {
              name: 'page.screenshot',
              description: 'Take a screenshot and return a giant base64 blob.'.repeat(40),
              inputSchema: { type: 'object', properties: { fullPage: { type: 'boolean' } } },
            },
          ],
        },
      }),
    });

    const response = await handler({ jsonrpc: '2.0', id: 3, method: 'tools/list' });
    assert.equal(response.id, 3);
    assert.equal(response.result.tools[0].name, 'page.screenshot');
    assert.deepEqual(response.result.tools[0].inputSchema, { type: 'object', properties: { fullPage: { type: 'boolean' } } });
    assert.equal(response.result._meta.aios.tools[0].name, 'page.screenshot');
    assert.equal(response.result._meta.aios.refs.length, 1);
    assert.equal(response.result._meta.aios.recall.length > 0, true);

    const recalled = await readRawRef({
      workspaceRoot,
      sessionId: 'mcp-session',
      refId: response.result._meta.aios.refs[0].ref_id,
    });
    assert.match(recalled.raw, /page\.screenshot/);
    assert.match(recalled.raw, /giant base64 blob/);

    const metrics = await readMetricsRecords({ workspaceRoot, sessionId: 'mcp-session' });
    assert.equal(metrics.length, 1);
    assert.equal(metrics[0].kind, 'mcp.tools_list');
    assert.equal(metrics[0].ref_id, response.result._meta.aios.refs[0].ref_id);
  } finally {
    await rm(workspaceRoot, { recursive: true, force: true });
  }
});

test('json-rpc proxy passes through non-MCP shaped tool results', async () => {
  const handler = createJsonRpcProxyHandler({
    workspaceRoot: process.cwd(),
    sessionId: 'mcp-session',
    forward: async message => ({
      jsonrpc: '2.0',
      id: message.id,
      result: { arbitrary: true },
    }),
  });

  const response = await handler({ jsonrpc: '2.0', id: 9, method: 'tools/call' });
  assert.deepEqual(response.result, { arbitrary: true });
});
