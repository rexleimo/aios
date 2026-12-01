// Node is a differential oracle only. Production Go never launches this file.
import { createInterceptionEngine } from '../../../../../../scripts/lib/foundation/interception/runtime/core/engine.mjs';
import { shrinkToolOutput } from '../../../../../../scripts/lib/foundation/interception/transport/shell/output-shrinker.mjs';
import { buildToolsListPacket } from '../../../../../../scripts/lib/foundation/interception/transport/mcp/shrink/tools-list-packet.mjs';
import { buildToolCallObservation } from '../../../../../../scripts/lib/foundation/interception/transport/mcp/shrink/content-observation.mjs';
import { readRawRef } from '../../../../../../scripts/lib/foundation/interception/observability/refs/raw-ref-store.mjs';
import { createJsonRpcProxyHandler } from '../../../../../../scripts/lib/foundation/interception/transport/mcp/proxy/json-rpc-proxy.mjs';
import { resolveAiosStateRoot } from '../../../../../../scripts/lib/environment/aios/state-root.mjs';

const chunks = [];
for await (const chunk of process.stdin) chunks.push(chunk);
const cases = JSON.parse(Buffer.concat(chunks).toString('utf8'));
const results = [];
for (const test of cases) {
  try {
    const input = JSON.parse(test.inputJSON);
    const now = () => new Date(input.now ?? '2026-11-27T00:00:00.000Z');
    let value;
    switch (test.operation) {
      case 'tool-result': value = await createInterceptionEngine({ workspaceRoot: test.workspace, thresholds: input.thresholds, metrics: input.metrics, now }).interceptToolResult(input.request); break;
      case 'tools-list': value = await buildToolsListPacket({ result: input.result, workspaceRoot: test.workspace, sessionId: input.sessionId ?? 'default', host: input.host ?? 'unknown', now, metrics: input.metrics }); break;
      case 'shrink': value = shrinkToolOutput(input.raw, { exitCode: input.exitCode, thresholds: input.thresholds }); break;
      case 'observe-tool-call': value = buildToolCallObservation(input.result); break;
      case 'mcp-response': value = await createJsonRpcProxyHandler({ forward: async () => input.response, workspaceRoot: test.workspace, sessionId: input.sessionId ?? 'default', host: input.host ?? 'generic-mcp', thresholds: input.thresholds, metrics: input.metrics, now })(input.request); break;
      case 'stringify': value = JSON.stringify(input.value, null, input.indent); break;
      case 'state-root': value = resolveAiosStateRoot(test.workspace); break;
      case 'read-ref': value = await readRawRef({ workspaceRoot: test.workspace, sessionId: input.sessionId, refId: input.refId }); delete value.rawPath; delete value.metaPath; break;
      default: throw new Error(`unknown oracle operation ${test.operation}`);
    }
    results.push({ valueJSON: JSON.stringify(value) });
  } catch (error) {
    results.push({ error: error.message });
  }
}
process.stdout.write(JSON.stringify({ node: process.version, results }));
