import path from 'node:path';
import { callNativeWorkflow as call } from '../../../tooling/cli/dispatch/workflow.mjs';
export { evaluateDoneGate, summarizePlanProgress, skillsForRoute } from './schema.mjs';

export const PLANNING_STATE_REL = path.join('.aios', 'planning', 'active.json');
export const PLANS_DIR_REL = path.join('docs', 'plans');
export const resolvePlansDir = (rootDir) => path.join(rootDir, PLANS_DIR_REL);
export const resolvePlanningStatePath = (rootDir) => path.join(rootDir, PLANNING_STATE_REL);
export const canonicalizeWorkItemId = (raw = '') => call('plan.canonicalize', raw);
export const canonicalWorkItemId = (raw = '') => call('plan.canonical', raw);
export const resolveWorkItemStorePath = (rootDir, id) => path.join(rootDir, '.aios', 'planning', 'plans', `${canonicalWorkItemId(id)}.json`);
export const buildPlanMarkdown = (input = {}) => call('plan.markdown', input);
export function startPlan(input = {}) {
  const options = { ...input };
  if (input.now !== undefined) options.createdAt = input.now.toISOString();
  return call('plan.start', options, { rootDir: input.rootDir });
}
export const openWorkItemPlan = (input = {}) => call('plan.open', input, { rootDir: input.rootDir });
export const readActivePlan = (rootDir) => call('plan.read', { rootDir }, { rootDir });
export const setPlanStatus = (rootDir, status, options = {}) => call('plan.status', { rootDir, status, ...options }, { rootDir });
export const updatePlanTask = (rootDir, taskId, options = {}) => call('plan.task', { rootDir, taskId, options }, { rootDir });
export const replacePlanTasks = (rootDir, tasks = []) => call('plan.replaceTasks', { rootDir, tasks }, { rootDir });
export const addPlanEvidence = (rootDir, options = {}) => call('plan.evidence', { rootDir, ...options }, { rootDir });
export function formatActivePlanInjection(rootDir) {
  return call('plan.injection', readActivePlan(rootDir), { rootDir });
}
