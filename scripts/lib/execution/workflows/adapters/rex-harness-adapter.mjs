import { advanceSoftwareWorkflow, startSoftwareWorkflow } from '../../../../../rex-harness/src/index.mjs';
import { callNativeWorkflow as call } from '../../../tooling/cli/dispatch/workflow.mjs';

function freeze(value) {
  if (value && typeof value === 'object') { for (const item of Object.values(value)) freeze(item); Object.freeze(value); }
  return value;
}
function nativeOptions(options) {
  const { createActivationId: _create, resolveReceipt: _resolve, ...result } = options;
  if (options.now !== undefined) result.now = { schemaVersion: 1, kind: 'rex.api-date.v1', value: options.now.toISOString() };
  return result;
}
export const createAiosRexProviderBindings = () => freeze(call('software.bindings'));
export const AIOS_REX_PROVIDER_BINDINGS = createAiosRexProviderBindings();
export const evaluateAiosSoftwareRequest = (request = {}) => freeze(call('software.evaluate', { request }));
export const describeAiosCapability = (decision) => Object.freeze(call('software.describe', decision));
export const startAiosCapabilityActivation = (decision, options = {}) => freeze(call('software.activation.start', { decision, options: nativeOptions(options) }));
export const advanceAiosCapabilityActivation = (activation, evidence = [], options = {}) => call('software.activation.advance', { activation, evidence, options: nativeOptions(options) });
export function startAiosSoftwareWorkflow(options = {}) {
  if (typeof options.createActivationId === 'function' || typeof options.resolveReceipt === 'function') {
    // Explicit caller callbacks stay in the caller process. Semantic evaluation
    // and transitions still belong to the unchanged public Rex API.
    const request = options.request || {};
    const evaluated = options.decision ? call('software.bindDecision', { result: {
      facts: [], decision: options.decision, promotion: null,
      requirementsDecision: options.requirementsDecision || request.requirementsDecision || null,
    } }) : evaluateAiosSoftwareRequest(request);
    const workflow = startSoftwareWorkflow({ ...options, request, decision: undefined, evaluation: evaluated, providerBindings: AIOS_REX_PROVIDER_BINDINGS });
    return freeze(call('software.bindWorkflow', { result: workflow }));
  }
  return freeze(call('software.workflow.start', { options: nativeOptions(options) }));
}
export function advanceAiosSoftwareWorkflow(workflow, evidence = [], options = {}) {
  if (typeof options.createActivationId === 'function' || typeof options.resolveReceipt === 'function') {
    const result = advanceSoftwareWorkflow(workflow, evidence, { ...options, providerBindings: AIOS_REX_PROVIDER_BINDINGS });
    return freeze(call('software.bindAdvance', { result }));
  }
  return freeze(call('software.workflow.advance', { workflow, evidence, options: nativeOptions(options) }));
}
export const buildRexWorkflowDefinitions = (options = {}) => freeze(call('software.definitions', { options: nativeOptions(options) }));
