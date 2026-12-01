import assert from 'node:assert/strict';
import { pathToFileURL } from 'node:url';
import path from 'node:path';
import { planning, load, verifyBindings, verifyProtected, bind } from '../../../../../../../../../.aios/planning/go-native/debug-native-public-files.mjs';

// The frozen module's main guard is false here. Never call observeCurrentRed.
export async function frozenAssertions(history) {
  verifyProtected(history);
  const file = path.join(planning, '../../../packages/aios-native/cmd/aios-native/cli/engineering/debug/tests/public/debug-native-test-positive.mjs');
  assert.notEqual(path.resolve(process.argv[1] || ''), file);
  const functions = await import(pathToFileURL(file));
  const contract = load(path.join(planning, 'debug-native-design-contract.json'));
  const requests = functions.requests();
  assert.equal(contract.mcpTools.length, 14);
  assert.equal(requests[0].params.protocolVersion, contract.profile.latestProtocolVersion);
  assert.equal(requests[2].method, 'tools/list');
  assert.equal(requests[3].params.name, 'debug_hub.get_stats');
  assert.deepEqual(contract.profile.capabilities, { tools: {} });
  verifyProtected(history);
  return { requests, contract, assessPublic: functions.assessPublic, bindings: [bind(file), bind(path.join(planning, 'debug-native-design-contract.json'))] };
}
export function assessClosed(assertions, run, decoded) {
  if (run.infrastructureError || run.timedOut || !run.joined || run.signal) return { exitCode: 2, classification: 'INFRASTRUCTURE', errors: ['spawn, signal, capture, deadline or process join failed'] };
  if (decoded.frames.some(frame => frame === null || typeof frame !== 'object' || Array.isArray(frame))) return { exitCode: 1, classification: 'ACTUAL_PUBLIC_BEHAVIOR_RED', errors: ['actual stdout contains a JSON value that is not a JSON-RPC response object'] };
  const assessment = assertions.assessPublic(decoded.frames, run.exitCode, assertions.contract.mcpTools);
  const errors = [...assessment.errors];
  if (!decoded.utf8Stable || decoded.invalid.length || decoded.finalTail) errors.push('stdout must be complete UTF-8 LF JSON-RPC frames only');
  if (JSON.stringify(decoded.frames.map(frame => frame?.id).sort((left, right) => left - right)) !== '[1,2,3]') errors.push('one initialize/list/get_stats response each');
  if (!decoded.frames.every(frame => frame?.jsonrpc === '2.0')) errors.push('JSON-RPC version mismatch');
  const init = decoded.frames.find(frame => frame?.id === 1)?.result;
  const profile = assertions.contract.profile;
  if (JSON.stringify(init) !== JSON.stringify({ protocolVersion: profile.latestProtocolVersion, capabilities: profile.capabilities, serverInfo: { name: profile.name, version: profile.version } })) errors.push('initialize differs from actual admitted design profile');
  return { exitCode: errors.length ? 1 : 0, classification: errors.length ? 'ACTUAL_PUBLIC_BEHAVIOR_RED' : 'MINIMAL_PUBLIC_GREEN', errors };
}
export function verifyOwnInputs() {
  const manifest = load(path.join(planning, 'debug-native-permanent-inputs.json'));
  verifyBindings(manifest.codeAndContract);
  return manifest;
}
