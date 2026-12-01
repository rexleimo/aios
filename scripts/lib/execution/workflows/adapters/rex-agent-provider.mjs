import path from 'node:path';
import { fileURLToPath } from 'node:url';
import { callNativeWorkflow as call } from '../../../tooling/cli/dispatch/workflow.mjs';

const DEFAULT_AIOS_ROOT = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '../../../../..');
export const resolveAiosAgentProvider = (provider, triggerEvidenceRefs = []) => {
  const result = call('provider.bind', { provider, refs: triggerEvidenceRefs });
  return result && typeof result === 'object' && result.kind === 'agent' ? Object.freeze(result) : result;
};
export async function prepareAiosAgentProviderExecution({ command, aiosRoot = DEFAULT_AIOS_ROOT, evidenceRoot = aiosRoot, workflowDirective = '', userRequest = '' } = {}) {
  const result = call('catalogue.prepare', { rootDir: aiosRoot, evidenceRoot, command, workflowDirective, userRequest }, { rootDir: aiosRoot });
  Object.freeze(result.command.provider); Object.freeze(result.command);
  return Object.freeze(result);
}
