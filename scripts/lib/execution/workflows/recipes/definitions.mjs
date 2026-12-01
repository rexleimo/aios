import { callNativeWorkflow as call } from '../../../tooling/cli/dispatch/workflow.mjs';

export const QUALITY_GATE_EVIDENCE = Object.freeze(call('quality.definitions'));
export const RECIPES = Object.freeze(call('software.registry'));
export function agentForRole(catalogue, role) {
  // Preserve the caller-owned object identity; catalogue construction lives in Go.
  return catalogue.agents.find((agent) => agent.role === role) || null;
}
export const summarizeRecipes = (recipes) => call('recipes.summary', recipes);
