const MODES = new Set(['analysis', 'work']);
const OVERRIDES = new Set(['inherit', 'off', 'analysis', 'work']);

function safeId(value) {
  return typeof value === 'string' && /^[a-zA-Z0-9][a-zA-Z0-9._-]{0,95}$/.test(value) ? value : '';
}

export function normalizeAccelerationPolicy(input = {}) {
  const mode = MODES.has(input.mode) ? input.mode : 'work';
  return {
    enabled: input.enabled === true,
    profileId: safeId(input.profileId),
    workerId: safeId(input.workerId),
    mode,
    scope: input.scope === 'project' ? 'project' : 'project',
  };
}

export function resolveAccelerationPolicy(defaultPolicy, override = 'inherit', workers = []) {
  const base = normalizeAccelerationPolicy(defaultPolicy);
  const selectedOverride = OVERRIDES.has(override) ? override : 'inherit';
  if (selectedOverride === 'off') {
    return { ...base, enabled: false, reason: 'task-override-disabled' };
  }
  const mode = selectedOverride === 'inherit' ? base.mode : selectedOverride;
  const worker = workers.find(item => item.id === base.workerId && item.admitted && item.source === 'config');
  if (!base.enabled || !base.profileId || !worker) {
    return { ...base, enabled: false, mode, reason: worker ? 'acceleration-disabled' : 'worker-unavailable' };
  }
  return { ...base, enabled: true, mode, reason: '' };
}

export function publicAccelerationPolicy(policy) {
  const normalized = normalizeAccelerationPolicy(policy);
  return {
    ...normalized,
    reason: typeof policy?.reason === 'string' ? policy.reason : '',
  };
}

export function buildAccelerationSystemPrompt(policy) {
  const effective = normalizeAccelerationPolicy(policy);
  if (policy?.enabled !== true || !effective.profileId || !MODES.has(effective.mode)) return '';
  return [
    '## AIOS Local Agent Acceleration Policy',
    'Acceleration is enabled for this task.',
    `Profile: ${effective.profileId}`,
    `Mode: ${effective.mode}`,
    'Prefer delegating eligible execution steps to the configured local agent through the AIOS runtime.',
    'Write a self-contained brief with the goal, constraints, relevant files, and expected evidence.',
    'Do not invent execution details, credentials, or claims about work that the runtime has not reported.',
  ].join('\n');
}

export const accelerationModes = ['analysis', 'work'];
export const accelerationOverrides = ['inherit', 'off', 'analysis', 'work'];
