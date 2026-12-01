import { callNativeWorkflow as call } from '../../../tooling/cli/dispatch/workflow.mjs';

export async function readJsonFile(filePath) { return call('quality.read', filePath); }
export const isPassingStatus = (value) => call('quality.passing', value);
export const hasEntries = (value) => call('quality.entries', value);
export const hasCommandArtifactAndMetricRefs = (payload = {}) => call('quality.refs', payload);
export const validateGatePayload = (gate, payload) => call('quality.validate', { gate, payload });
export async function validateEvidenceManifest({ rootDir, evidenceRoot }) { return call('quality.manifest', { rootDir, evidenceRoot }, { rootDir }); }
export async function evidenceForQualityGate(gate, { rootDir, evidenceRoot }) { return call('quality.one', { gate, rootDir, evidenceRoot }, { rootDir }); }
export async function evidenceForQualityGates(qualityGates = [], { rootDir, evidenceRoot }) { return call('quality.many', { qualityGates, rootDir, evidenceRoot }, { rootDir }); }
