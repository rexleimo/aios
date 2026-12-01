import { callNativeWorkflow as call } from '../../tooling/cli/dispatch/workflow.mjs';

export const createEvidenceScanCache = () => ({ listings: new Map(), contents: new Map() });
export const buildAgentCatalogue = async (input = {}) => call('catalogue.build', input, { rootDir: input.rootDir });
export function renderAgentCatalogueText(report) {
  const lines = [
    `AIOS agent catalogue doctor (${report.policy})`,
    `agents=${report.summary.totalAgents} projected=${report.summary.byLifecycle.projected || 0} candidate=${report.summary.byLifecycle.candidate || 0}`,
  ];
  for (const agent of report.agents) {
    lines.push(`- ${agent.agentId} (${agent.role}): ${agent.lifecycleState}${agent.workflowEnabled ? '' : ' blocked-live'}`);
    if (agent.blockers.length > 0) lines.push(`  blockers: ${agent.blockers.join('; ')}`);
  }
  return `${lines.join('\n')}\n`;
}
