import { callNativeWorkflow as call } from '../../../tooling/cli/dispatch/workflow.mjs';

export const PLAN_SCHEMA_VERSION = 3;
export const PLAN_STATUSES = Object.freeze(['active', 'approved', 'executing', 'done', 'blocked']);
export const TASK_STATUSES = Object.freeze(['pending', 'in_progress', 'done', 'blocked', 'skipped']);
export const PLAN_ROUTES = Object.freeze(['design', 'implement', 'debug', 'verify', 'ops', 'team', 'harness', 'unknown']);
export const classifyPlanRoute = (message = '') => call('plan.route', message);
export const skillsForRoute = (route = 'unknown') => call('plan.skills', route);
export const seedTasksFromObjective = (objective = '', route = 'unknown') => call('plan.seed', { objective, route });
export const normalizeContextRequirement = (raw, index = 0) => call('plan.context.normalize', { raw, index });
export const normalizeTask = (raw = {}, index = 0) => call('plan.task.normalize', { raw, index });
export const normalizeEvidence = (raw = {}) => call('plan.evidence.normalize', raw);
export const buildStructuredPlanState = (input = {}) => call('plan.build', input);
export const evaluateDoneGate = (state) => call('plan.gate', state);
export const summarizePlanProgress = (state) => call('plan.progress', state);
