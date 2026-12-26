import test from 'node:test';
import assert from 'node:assert/strict';
import { buildAccelerationSystemPrompt, resolveAccelerationPolicy } from '../../lib/bot/acceleration-policy.mjs';

const worker = { id: 'qwen-local', source: 'config', admitted: true };

test('disabled defaults stay disabled without a configured worker', () => {
  const policy = resolveAccelerationPolicy({ enabled: false, profileId: '', workerId: '' }, 'inherit', []);
  assert.equal(policy.enabled, false);
  assert.equal(policy.reason, 'worker-unavailable');
  assert.equal(buildAccelerationSystemPrompt(policy), '');
});

test('task override changes mode while preserving the GUI-selected local profile', () => {
  const policy = resolveAccelerationPolicy({ enabled: true, profileId: 'qwen-local', workerId: 'qwen-local', mode: 'work' }, 'analysis', [worker]);
  assert.deepEqual(policy, {
    enabled: true, profileId: 'qwen-local', workerId: 'qwen-local', mode: 'analysis', scope: 'project', reason: '',
  });
  const prompt = buildAccelerationSystemPrompt(policy);
  assert.match(prompt, /Profile: qwen-local/);
  assert.match(prompt, /Mode: analysis/);
  assert.doesNotMatch(prompt, /command|args|secret|token/i);
});

test('off override is explicit and fail-closed when the worker disappears', () => {
  const disabled = resolveAccelerationPolicy({ enabled: true, profileId: 'qwen-local', workerId: 'qwen-local', mode: 'work' }, 'off', [worker]);
  assert.equal(disabled.enabled, false);
  assert.equal(disabled.reason, 'task-override-disabled');
  const unavailable = resolveAccelerationPolicy({ enabled: true, profileId: 'qwen-local', workerId: 'qwen-local', mode: 'work' }, 'inherit', []);
  assert.equal(unavailable.enabled, false);
  assert.equal(unavailable.reason, 'worker-unavailable');
});
