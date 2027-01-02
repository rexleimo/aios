import test from 'node:test';
import assert from 'node:assert/strict';
import { deriveHomeChecklist } from '../src/components/console/flows/home/home-checklist.mjs';

const byKey = (r, k) => r.steps.find((s) => s.key === k);

const base = (overrides = {}) => ({
  clients: [{ clientId: 'claude', installed: true }],
  nonClientHosts: new Set(['aios-harness']),
  memoryCount: 3,
  issueCount: 0,
  resourceCount: 1,
  resourcesLoaded: true,
  gatewayKind: 'ready',
  ...overrides
});

test('client step requires a non-harness installed client', () => {
  const solo = deriveHomeChecklist(base({ clients: [{ clientId: 'aios-harness', installed: true }] }));
  assert.equal(byKey(solo, 'client').state, 'todo');

  const withClient = deriveHomeChecklist(
    base({ clients: [{ clientId: 'aios-harness', installed: true }, { clientId: 'claude', installed: true }] })
  );
  assert.equal(byKey(withClient, 'client').state, 'done');
});

test('memory step tracks memoryCount', () => {
  assert.equal(byKey(deriveHomeChecklist(base({ memoryCount: 0 })), 'memory').state, 'todo');
  assert.equal(byKey(deriveHomeChecklist(base({ memoryCount: 3 })), 'memory').state, 'done');
});

test('resources step tracks availability and issueCount', () => {
  assert.equal(byKey(deriveHomeChecklist(base({ issueCount: 0 })), 'resources').state, 'done');
  assert.equal(byKey(deriveHomeChecklist(base({ issueCount: 2 })), 'resources').state, 'todo');
  assert.equal(byKey(deriveHomeChecklist(base({ resourceCount: 0 })), 'resources').state, 'todo');
  assert.equal(byKey(deriveHomeChecklist(base({ resourcesLoaded: false })), 'resources').state, 'unknown');
});

test('gateway step is optional and maps gatewayKind', () => {
  const r = deriveHomeChecklist(base());
  assert.equal(byKey(r, 'gateway').optional, true);
  assert.equal(byKey(deriveHomeChecklist(base({ gatewayKind: 'ready' })), 'gateway').state, 'done');
  assert.equal(byKey(deriveHomeChecklist(base({ gatewayKind: 'start' })), 'gateway').state, 'todo');
  assert.equal(byKey(deriveHomeChecklist(base({ gatewayKind: undefined })), 'gateway').state, 'unknown');
  assert.equal(byKey(deriveHomeChecklist(base({ gatewayKind: 'loading' })), 'gateway').state, 'unknown');
});

test('total is 4 and doneCount counts done steps', () => {
  const r = deriveHomeChecklist(base());
  assert.equal(r.total, 4);
  assert.equal(r.doneCount, r.steps.filter((s) => s.state === 'done').length);
});
