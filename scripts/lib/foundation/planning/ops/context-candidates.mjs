import { callNativeWorkflow as call } from '../../../tooling/cli/dispatch/workflow.mjs';

export const resolveTaskContextCandidatePath = (rootDir, taskId) => call('context.path', { rootDir, taskId }, { rootDir });
export async function readTaskContextCandidate(rootDir, taskId) { return call('context.read', { rootDir, taskId }, { rootDir }); }
export async function proposeTaskContextCandidates(input = {}) { return call('context.propose', input, { rootDir: input.rootDir }); }
export async function confirmTaskContextCandidates(input = {}) {
  const result = call('context.confirm', input, { rootDir: input.rootDir });
  return { proposal: result.proposal, state: result.state };
}
