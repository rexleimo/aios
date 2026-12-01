import { callNativeWorkflow as call } from '../../../tooling/cli/dispatch/workflow.mjs';

function stored(operation, input) {
  const { now = new Date(), ...request } = input;
  const result = call(`stored.${operation}`, { ...request, recordedAt: now.toISOString() }, { rootDir: input.rootDir });
  return result && typeof result === 'object' ? Object.freeze(result) : result;
}
export const startStoredAiosCapabilityActivation = (input = {}) => stored('start', input);
export const readStoredAiosCapabilityActivation = (input = {}) => stored('read', input);
export const findStoredAiosCapabilityActivation = (input = {}) => stored('find', input);
export const advanceStoredAiosCapabilityActivation = (input = {}) => stored('advance', input);
export const continueStoredAiosSoftwareWorkflow = (input = {}) => stored('continue', input);
