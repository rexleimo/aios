import { callNativeWorkflow as call } from '../../../tooling/cli/dispatch/workflow.mjs';

function runtime(operation, input) {
  const { io, ...request } = input;
  const response = call(`runtime.${operation}`, request, { rootDir: input.rootDir });
  for (const message of response.logs) io?.log?.(message);
  return response.result;
}
export const ensurePlanForRuntime = (input = {}) => runtime('ensure', input);
export const markPlanTaskInProgress = (rootDir, options = {}) => runtime('mark', { ...options, rootDir });
export const syncPlanWithIterationOutcome = (input = {}) => runtime('sync', input);
export const attachPlanVerificationEvidence = (input = {}) => runtime('verify', input);
