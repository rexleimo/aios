import { callNativeWorkflow as call } from '../../../tooling/cli/dispatch/workflow.mjs';

export const REX_EVIDENCE_PREFIX = 'AIOS_REX_EVIDENCE=';
function evidence(items) {
  return Object.freeze(items.map((item) => Object.freeze({ kind: item.kind, refs: Object.freeze(item.refs) })));
}
export function parseCapabilityEvidenceEnvelope(output, { activationId = '', capabilityId = '' } = {}) {
  const result = call('provider.skill', { output, activationId, capabilityId });
  if (!result) return null;
  return Object.freeze({
    schemaVersion: result.schemaVersion, activationId: result.activationId, evidence: evidence(result.evidence),
    testabilityDecision: result.testabilityDecision, requirementsDecision: result.requirementsDecision,
    ...(Object.hasOwn(result, 'wayfinderArtifact') ? { wayfinderArtifact: result.wayfinderArtifact } : {}),
    ...(Object.hasOwn(result, 'planningArtifact') ? { planningArtifact: result.planningArtifact } : {}),
  });
}
export function parseAgentProviderHandoff(output, { command } = {}) {
  const result = call('provider.agent', { output, command });
  for (const key of ['findings', 'blockers', 'evidenceRefs', 'filesReviewed', 'recommendedNextSteps']) Object.freeze(result[key]);
  return Object.freeze(result);
}
function ingest(operation, input) {
  const { now = new Date(), ...request } = input;
  return Object.freeze(call(operation, { ...request, recordedAt: now.toISOString() }, { rootDir: input.rootDir }));
}
export const recordAiosCapabilityEvidence = (input = {}) => ingest('stored.manual', { evidence: [], ...input });
export const ingestCapabilityEvidenceOutput = (input = {}) => ingest('host.ingest-skill', input);
export const ingestAgentProviderHandoffOutput = (input = {}) => ingest('host.ingest-agent', input);
export const ingestCapabilityProviderOutput = (input = {}) => ingest('host.ingest-provider', input);
