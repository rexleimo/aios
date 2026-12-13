import fs from 'node:fs';
import { writeFile } from 'node:fs/promises';
import path from 'node:path';
import { captureStandaloneExecutionReceipt } from '../../../../../rex-harness/src/index.mjs';
import { readyDecision } from './requirements-decision.mjs';

const criterion = 'checkout rejects an empty order and accepts an order with items';
export const checkoutDecision = readyDecision([criterion], 'change.behavior-requested');
const testFile = 'checkout.test.mjs';
export const checkoutCase = { criterion, testFile, testName: criterion };

function scenarioCommand(rootDir) {
  return {
    executable: process.execPath,
    args: ['--test', testFile],
    cwd: rootDir,
  };
}

export function captureScenarioReceipt(rootDir, reviewActivationId) {
  return captureStandaloneExecutionReceipt({
    rootDir,
    ...scenarioCommand(rootDir),
    reviewActivationId,
  }).ref;
}

export async function markScenarioGreen(rootDir) {
  await writeFile(path.join(rootDir, 'checkout.mjs'), 'export const checkout = items => items.length > 0;\n');
}

export function checkoutFailure(rootDir) {
  fs.writeFileSync(path.join(rootDir, 'checkout.mjs'), 'export const checkout = () => true;\n');
  fs.writeFileSync(path.join(rootDir, testFile), `import test from 'node:test';
import assert from 'node:assert/strict';
import { checkout } from './checkout.mjs';
test(${JSON.stringify(criterion)}, () => {
  assert.equal(checkout([]), false);
  assert.equal(checkout(['item']), true);
});
`);
  const receiptRef = captureScenarioReceipt(rootDir);
  return {
    kind: 'behavior-delta',
    decisionRef: 'artifact:testability-decision',
    redCandidate: {
      publicEntry: 'public checkout validation',
      setup: 'A checkout request that requires the requested validation behavior.',
      command: scenarioCommand(rootDir),
      expected: 'The requested validation rejects the invalid checkout.',
      observed: 'The invalid checkout is accepted before implementation.',
      failureReason: 'The requested validation behavior is absent.',
      receiptRef,
    },
  };
}
