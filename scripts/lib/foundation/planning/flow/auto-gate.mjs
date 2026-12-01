import { callNativeWorkflow as call } from '../../../tooling/cli/dispatch/workflow.mjs';

export const ALWAYS_ON_PLANNING_POLICY = Object.freeze({ schemaVersion: 2, mode: 'adaptive', description: 'Risk-based workflow policy: persist plans only for planned work.' });
export const flattenExpectedEvidence = (expectedEvidence = []) => call('policy.flatten', expectedEvidence);

export function evaluateAutoGateDecision(input = {}) {
  if (!input.rootDir) throw new Error('evaluateAutoGateDecision requires rootDir');
  return call('host.evaluate', { client: 'unknown', policyMode: process.env.AIOS_WORKFLOW_POLICY_MODE || 'adaptive', ...input }, { rootDir: input.rootDir });
}
export function applyWorkflowDecision(input = {}) {
  if (!input.rootDir) throw new Error('applyWorkflowDecision requires rootDir');
  return call('gate.apply', { client: 'unknown', source: 'auto-gate', ...input }, { rootDir: input.rootDir });
}
export const ensurePlanForMessage = (input = {}) => call('gate.ensure', { client: 'unknown', policyMode: process.env.AIOS_WORKFLOW_POLICY_MODE || 'adaptive', source: 'auto-gate', ...input }, { rootDir: input.rootDir });
export function buildAlwaysOnPlanningDirective(input = {}) {
  if (!input.rootDir) throw new Error('buildAlwaysOnPlanningDirective requires rootDir');
  return call('gate.directive', { client: 'unknown', mode: process.env.AIOS_PLAN_INJECT_MODE || 'lean', policyMode: process.env.AIOS_WORKFLOW_POLICY_MODE || 'adaptive', ...input }, { rootDir: input.rootDir });
}
export const runAutoGate = (input = {}) => call('gate.run', { client: 'cli', policyMode: process.env.AIOS_WORKFLOW_POLICY_MODE || 'adaptive', source: 'auto-gate', ...input }, { rootDir: input.rootDir });
export const runClaudeUserPromptSubmitHook = async (input = {}) => call('hook.claude', input, { rootDir: input.rootDir });
