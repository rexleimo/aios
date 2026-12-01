import { callNativeWorkflow as call } from '../../../tooling/cli/dispatch/workflow.mjs';
export const formatPlanShowText = (plan) => call('plan.show.text', plan);
export const formatPlanShowHtml = (plan) => call('plan.show.html', plan);
export const writePlanShowHtml = (rootDir, plan) => call('plan.review', { rootDir, plan }, { rootDir });
export const showActivePlan = (rootDir, { format = 'text' } = {}) => call('host.plan', { rootDir, kind: 'show', options: { format } }, { rootDir });
