import { callNativeWorkflow as call } from '../../../tooling/cli/dispatch/workflow.mjs';

export const WORKFLOW_POLICY_MODES = Object.freeze(['adaptive', 'strict']);
export const WORKFLOW_DISPOSITIONS = Object.freeze(['noop', 'direct', 'guarded', 'planned', 'blocked']);
export const WORKFLOW_CONTINUATIONS = Object.freeze(['none', 'same-session-ack', 'explicit-resume', 'missing']);
export const WORKFLOW_PERSISTENCE = Object.freeze(['none', 'reuse', 'create']);
export const normalizeWorkflowPolicyMode = (mode = 'adaptive') => call('policy.mode', mode);
export const isTerminalPlan = (plan) => call('policy.terminal', plan);
export const hasUsableActivePlan = (plan) => call('policy.usable', plan);
export const isSameSessionPlan = (plan, request = {}) => call('policy.sameSession', { plan, request });
export const isAcknowledgementMessage = (message = '') => call('policy.ack', message);
export const isExplicitResumeMessage = (message = '') => call('policy.resume', message);
export const hasNewActionableObjective = (message = '') => call('policy.newObjective', message);
export const isReadOnlyMessage = (message = '') => call('policy.readonly', message);
export function evaluateWorkflowPolicy(request = {}) {
  const result = call('policy.evaluate', { request, plan: request.activePlan });
  // The native reuse result names the caller's original object. Restore its
  // reference after JSON transport without evaluating policy in the frontend.
  if (result.persistence === 'reuse') result.plan = request.activePlan;
  return result;
}
