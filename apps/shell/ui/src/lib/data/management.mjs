// Closed action-to-argv mapping; facts come from the inventory CLI, never a duplicate client list.
import { runCapabilityJson } from './capability.mjs';

const identifier = value => typeof value === 'string' && /^[a-z0-9][a-z0-9._-]{0,127}$/iu.test(value) && value !== '..';
export const loadManagement = options => runCapabilityJson(['skill', 'list', '--json'], options);
export const loadLocalAgents = options => runCapabilityJson(['bot', 'local-agents', 'list', '--json'], options);

export function loadManagementResource(resource, options) {
  if (resource === 'skills') return loadManagement(options);
  if (resource === 'local-agents') return loadLocalAgents(options);
  if (resource === 'agents') return runCapabilityJson(['agents', 'list', '--json'], options);
  if (resource === 'integrations') return runCapabilityJson(['integration', 'list', '--json'], options);
  return null;
}

export function buildManagementArgv(body, inventory) {
  if (!body || typeof body !== 'object' || Array.isArray(body)) return { error: 'expected an object' };
  const { resource, action } = body;
  if (resource === 'local-agents') {
    if (!['preflight', 'save', 'remove'].includes(action)) return { error: 'unknown local-agent action' };
    if (action === 'remove') {
      if (typeof body.id !== 'string' || !/^[a-z0-9][a-z0-9._-]{0,63}$/iu.test(body.id)) return { error: 'invalid local-agent id' };
      const argv = ['bot', 'local-agents', 'remove', '--id', body.id, '--json'];
      if (body.expectedRevision !== undefined) argv.push('--expected-revision', body.expectedRevision);
      return { argv, writes: true };
    }
    if (!body.entry || typeof body.entry !== 'object' || Array.isArray(body.entry)) return { error: 'invalid local-agent entry' };
    const encoded = JSON.stringify(body.entry);
    if (encoded.length > 12000) return { error: 'local-agent entry too large' };
    const argv = ['bot', 'local-agents', action, '--entry', encoded, '--json'];
    if (body.expectedRevision !== undefined) argv.push('--expected-revision', body.expectedRevision);
    return { argv, writes: action === 'save' };
  }
  if (resource === 'agents') return action === 'doctor'
    ? { argv: ['agents', 'doctor', '--json'], writes: false }
    : { error: 'unsupported agent action' };
  if (!['skills', 'integrations'].includes(resource)) return { error: 'unknown management resource or action' };
  const clients = Array.isArray(body.clients) ? [...new Set(body.clients)] : [];
  if (!clients.length || clients.some(id => !inventory.clients?.some(client => client.id === id))) return { error: 'choose detected clients' };
  if (resource === 'skills') {
    if (!['install', 'sync', 'remove'].includes(action)) return { error: 'unknown skill action' };
    if (!identifier(body.name)) return { error: 'invalid skill name' };
    if (!['builtin', 'external'].includes(body.kind)) return { error: 'invalid source kind' };
    if (!['global', 'project'].includes(body.scope)) return { error: 'invalid scope' };
    if (body.source !== undefined && (typeof body.source !== 'string' || body.source.length > 2048 || body.source.startsWith('-'))) return { error: 'invalid source' };
    const argv = ['skill', action, body.name, '--client', clients.join(','), '--scope', body.scope, '--kind', body.kind, '--json'];
    if (body.source) argv.push('--source', body.source);
    if (body.dryRun === true) argv.push('--dry-run');
    if (body.expectedRevision !== undefined) {
      if (typeof body.expectedRevision !== 'string' || !/^[a-f0-9]{64}$/u.test(body.expectedRevision)) return { error: 'invalid preview revision' };
      argv.push('--expected-revision', body.expectedRevision);
    }
    return { argv, writes: body.dryRun !== true };
  }
  if (resource === 'integrations') {
    if (!['add', 'remove', 'doctor'].includes(action) || !identifier(body.name)) return { error: 'invalid integration action' };
    const argv = ['integration', action, body.name, '--client', clients.join(','), '--json'];
    if (body.dryRun === true && action !== 'doctor') argv.push('--dry-run');
    return { argv, writes: action !== 'doctor' && body.dryRun !== true };
  }
  return { error: 'unknown management resource or action' };
}

// Keep the route and injected tests on the same confirmation/revision boundary.
export async function executeManagement(body, options) {
  if (!body || typeof body !== 'object' || Array.isArray(body)) return { status: 400, body: { error: 'expected an object' } };
  let inventory = {};
  if (['skills', 'integrations'].includes(body.resource)) {
    const listed = await loadManagement(options);
    if (!listed.ok || listed.data?.ok !== true || !Array.isArray(listed.data?.clients)) {
      return { status: 502, body: listed.ok ? { ok: false, error: listed.data?.error || 'invalid skill inventory' } : listed };
    }
    inventory = listed.data;
  }
  const built = buildManagementArgv(body, inventory);
  if ('error' in built) return { status: 400, body: built };
  if (built.writes && body.confirm !== true) return { status: 409, body: { error: 'confirmation-required' } };
  if (built.writes && ['skills', 'local-agents'].includes(body.resource) && !body.expectedRevision) return { status: 409, body: { error: 'preview-required' } };
  const result = await runCapabilityJson(built.argv, options);
  return { status: result.ok ? 200 : 502, body: result };
}
