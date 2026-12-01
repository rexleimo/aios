import { callNativeWorkflow as call } from '../../tooling/cli/dispatch/workflow.mjs';

export async function listWorkflowRecipes({ rootDir = process.cwd(), evidenceRoot = rootDir, generatedAt = new Date().toISOString(), agentCatalogue = null } = {}) {
  return call('recipes.list', { rootDir, evidenceRoot, generatedAt, agentCatalogue }, { rootDir });
}
export async function buildWorkflowDryRun({ rootDir = process.cwd(), evidenceRoot = rootDir, workflowId = 'adaptive-software-delivery', task = '', generatedAt = new Date().toISOString() } = {}) {
  return call('recipes.preview', { rootDir, evidenceRoot, workflowId, task, generatedAt }, { rootDir });
}
