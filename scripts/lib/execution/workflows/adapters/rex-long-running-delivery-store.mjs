import { advanceLongRunningDelivery } from '../../../../../rex-harness/src/index.mjs';
import { callNativeWorkflow as call } from '../../../tooling/cli/dispatch/workflow.mjs';

export const persistAiosLongRunningDelivery = (input = {}) => Object.freeze(call('delivery.persist', input, { rootDir: input.rootDir }));
export function readAiosLongRunningDelivery(input = {}) {
  const result = call('delivery.read', input, { rootDir: input.rootDir });
  return result ? Object.freeze(result) : null;
}
export async function runAiosLongRunningDeliveryIteration({ rootDir, deliveryId, resolveReceipt, runIteration } = {}) {
  if (typeof runIteration !== 'function') throw new TypeError('long-running delivery iteration requires runIteration');
  const current = readAiosLongRunningDelivery({ rootDir, deliveryId });
  if (!current) throw new Error(`long-running delivery not found: ${String(deliveryId || '').trim()}`);
  const evidence = await runIteration(Object.freeze({ deliveryId: String(deliveryId || '').trim(), decision: current.decision }));
  const advanced = typeof resolveReceipt === 'function'
    ? advanceLongRunningDelivery(current.ledger, evidence, { resolveReceipt })
    : call('software.delivery.advance', { ledger: current.ledger, evidence }, { rootDir });
  persistAiosLongRunningDelivery({ rootDir, deliveryId, result: advanced });
  return advanced;
}
