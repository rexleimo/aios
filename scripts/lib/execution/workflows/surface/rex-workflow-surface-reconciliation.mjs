import { callNativeWorkflow } from '../../../tooling/cli/dispatch/workflow.mjs';

export async function reconcileRexWorkflowSurface(options = {}) {
  return callNativeWorkflow('surface.reconcile', options);
}
