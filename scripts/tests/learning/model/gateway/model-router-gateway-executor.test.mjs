import test from 'node:test';
import assert from 'node:assert/strict';

import { createGatewayClient } from '../../../../lib/tooling/model-router/gateway/client.mjs';
import { createGatewayPhaseExecutor, GATEWAY_PHASE_EXECUTOR } from '../../../../lib/tooling/model-router/gateway/phase-executor.mjs';
import { resolvePhaseExecutorSelection } from '../../../../lib/execution/harness/orchestration/orchestrator/planning/plan.mjs';
import { createLocalDispatchExecutorRegistry } from '../../../../lib/execution/harness/orchestration/orchestrator-executors.mjs';

const registry = {
  activeModel: 'claude-opus-5',
  models: { 'claude-opus-5': { protocols: ['claude'] }, 'qwen3.8-flash': { protocols: ['openai-chat'] } },
  providers: {
    myclaude: { baseUrl: 'https://claude.example.com', apiKeyEnv: 'env:CLAUDE_KEY', protocols: ['claude'], models: ['claude-opus-5'] },
    myopenai: { baseUrl: 'https://api.example.com', apiKeyEnv: 'env:MY_KEY', protocols: ['openai-chat'], models: ['qwen3.8-flash'] },
  },
  roleDefaults: { implementer: { taskType: 'implementation' }, planner: { taskType: 'planning' } },
  routingRules: [
    { taskType: 'implementation', primary: 'qwen3.8-flash', fallback: [] },
    { taskType: 'planning', primary: 'claude-opus-5', fallback: [] },
    { taskType: 'general', primary: 'claude-opus-5', fallback: [] },
  ],
  clientRoleMatrix: { default: { implementer: 'qwen3.8-flash', planner: 'claude-opus-5' }, clients: {} },
};

test('gateway phase executor drives the client by role and returns a structured result (no spawn)', async () => {
  const calls = [];
  const client = { runPhase: async (args) => { calls.push(args); return { ok: true, outputText: 'done', modelId: 'qwen3.8-flash', status: 200, elapsedMs: 5 }; } };
  const executor = createGatewayPhaseExecutor({ client });
  const result = await executor.execute({ phase: { role: 'implementer' }, job: { launchSpec: { task: 'build it' } } });
  assert.equal(result.executor, GATEWAY_PHASE_EXECUTOR);
  assert.equal(result.status, 'completed');
  assert.equal(result.role, 'implementer');
  assert.equal(result.outputText, 'done');
  assert.equal(calls[0].role, 'implementer');
  assert.equal(calls[0].userPrompt, 'build it');
});

test('resolvePhaseExecutorSelection selects gateway-phase; registry wires it and fails closed when unconfigured', async () => {
  const selection = resolvePhaseExecutorSelection('gateway-phase');
  assert.equal(selection.applied_executor, 'gateway-phase');
  assert.equal(selection.fallback_applied, false);

  const noop = async () => ({});
  const executor = createGatewayPhaseExecutor({ client: { runPhase: async () => ({ ok: true, outputText: 'x', modelId: 'm', status: 200, elapsedMs: 1 }) } });
  const withGateway = createLocalDispatchExecutorRegistry({ executePhaseJob: noop, executeMergeGateJob: noop, gatewayPhaseExecutor: executor });
  const ok = await withGateway['gateway-phase'].execute({ phase: { role: 'planner' }, job: { title: 't' } });
  assert.equal(ok.status, 'completed');

  const withoutGateway = createLocalDispatchExecutorRegistry({ executePhaseJob: noop, executeMergeGateJob: noop });
  const failed = await withoutGateway['gateway-phase'].execute({ phase: { role: 'planner' }, job: {} });
  assert.equal(failed.status, 'failed');
  assert.equal(failed.error, 'gateway-executor-not-configured');
});

test('end-to-end: executor → client sends role/client headers to /v1/messages and parses translated response', async () => {
  const captured = [];
  const bridgeFetch = async (url, init) => {
    captured.push({ url, method: init.method, headers: init.headers, body: JSON.parse(init.body) });
    return new Response(JSON.stringify({
      id: 'msg_1', type: 'message', role: 'assistant', model: 'qwen3.8-flash',
      content: [{ type: 'text', text: 'implemented' }],
      stop_reason: 'end_turn',
    }), { status: 200, headers: { 'content-type': 'application/json' } });
  };

  const client = createGatewayClient({ baseUrl: 'http://gateway.local/', fetchImpl: bridgeFetch });
  const executor = createGatewayPhaseExecutor({ client, clientId: 'claude' });

  const result = await executor.execute({ phase: { role: 'implementer' }, job: { launchSpec: { task: 'build feature' } } });
  assert.equal(result.status, 'completed');
  assert.equal(result.outputText, 'implemented');
  assert.equal(result.modelId, 'qwen3.8-flash');
  assert.equal(captured.length, 1);
  assert.equal(captured[0].url, 'http://gateway.local/v1/messages');
  assert.equal(captured[0].method, 'POST');
  assert.equal(captured[0].headers['x-gateway-role'], 'implementer');
  assert.equal(captured[0].headers['x-gateway-client'], 'claude');
  assert.equal(captured[0].body.messages[0].content, 'build feature');
});
