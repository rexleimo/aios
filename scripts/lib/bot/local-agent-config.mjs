import crypto from 'node:crypto';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { spawnSync } from 'node:child_process';
import { DANGEROUS_WORKER_ARGS, isDangerousArg, loadWorkerConfig } from './policy.mjs';

const SCHEMA = 'local-agent.inventory.v1';
const ENV_REF = /^\$\{([A-Z_][A-Z0-9_]*)\}$/u;
const ID = /^[a-z0-9][a-z0-9._-]{0,63}$/iu;

function json(value) { return JSON.stringify(value, null, 2); }
function digest(value) { return crypto.createHash('sha256').update(json(value)).digest('hex'); }

export function defaultLocalAgentConfigPath(env = process.env) {
  const declared = String(env.AIOS_LOCAL_AGENT_CONFIG || '').trim();
  if (declared) return path.resolve(declared);
  const root = String(env.AIOS_BOT_STATE_DIR || env.AIOS_DESK_HOME || '').trim();
  return path.join(root ? path.resolve(root) : path.join(os.homedir(), '.aios', 'bot'), 'local-agents.json');
}

function readEntries(file) {
  try {
    const parsed = JSON.parse(fs.readFileSync(file, 'utf8'));
    return Array.isArray(parsed) ? parsed : Array.isArray(parsed?.agents) ? parsed.agents : [];
  } catch { return []; }
}

function normalizeEntry(input = {}) {
  const id = String(input.id || '').trim();
  const command = String(input.command || '').trim();
  const args = Array.isArray(input.args) ? input.args.map(value => String(value)) : [];
  const preflightArgs = Array.isArray(input.preflightArgs) ? input.preflightArgs.map(value => String(value)) : ['--help'];
  const env = input.env && typeof input.env === 'object' && !Array.isArray(input.env)
    ? Object.fromEntries(Object.entries(input.env).map(([key, value]) => [String(key), String(value)])) : {};
  return { id, command, args, preflightArgs, env };
}

export function validateLocalAgent(input = {}) {
  const entry = normalizeEntry(input);
  const errors = [];
  if (!ID.test(entry.id)) errors.push('invalid-id');
  if (!entry.command || entry.command.length > 512 || entry.command.startsWith('-')) errors.push('invalid-command');
  if (entry.args.length > 32 || entry.preflightArgs.length > 8) errors.push('too-many-args');
  if (entry.args.some(isDangerousArg) || entry.preflightArgs.some(isDangerousArg)) errors.push('dangerous-bypass-arg');
  for (const [key, value] of Object.entries(entry.env)) {
    if (!/^[A-Z_][A-Z0-9_]{0,63}$/u.test(key) || !ENV_REF.test(value)) errors.push('env-must-use-reference');
  }
  return { ok: errors.length === 0, entry, errors };
}

function publicEntry(entry) {
  return { id: entry.id, command: entry.command, args: entry.args, preflightArgs: entry.preflightArgs,
    env: { ...(entry.env || {}) },
    verified: entry.verified === true, permissionSeam: entry.permissionSeam || 'none',
    preflight: entry.preflight || null };
}

export function listLocalAgents(file = defaultLocalAgentConfigPath()) {
  const entries = readEntries(file);
  return { ok: true, schema: SCHEMA, configPath: file, revision: digest(entries), agents: entries.map(publicEntry) };
}

function resolvedEnv(entry, env) {
  const output = { ...env };
  for (const [key, value] of Object.entries(entry.env || {})) output[key] = env[ENV_REF.exec(value)?.[1]] || '';
  return output;
}

export function runLocalAgentPreflight(input, { env = process.env, cwd = process.cwd(), timeoutMs = 8000 } = {}) {
  const checked = validateLocalAgent(input);
  if (!checked.ok) return { ok: false, status: 'blocked', errors: checked.errors, entry: checked.entry };
  const { entry } = checked;
  const commandEnv = resolvedEnv(entry, env);
  const result = spawnSync(entry.command, [...entry.args, ...entry.preflightArgs], {
    cwd, env: { ...commandEnv, AIOS_PREFLIGHT: '1' }, encoding: 'utf8',
    timeout: timeoutMs, windowsHide: true, input: '', maxBuffer: 128 * 1024,
  });
  const redact = value => Object.values(commandEnv).filter(item => item && item.length >= 4)
    .reduce((text, secret) => text.split(secret).join('<redacted>'), String(value || '')).slice(0, 4000);
  const stdout = redact(result.stdout);
  const stderr = redact(result.stderr);
  const ok = result.error == null && result.status === 0;
  return { ok, status: ok ? 'passed' : 'blocked', exitCode: result.status ?? null,
    error: result.error?.code || result.error?.message || '', stdout, stderr,
    entry: { ...entry, verified: ok, permissionSeam: ok ? 'local-agent-preflight-v1' : 'none',
      preflight: { status: ok ? 'passed' : 'blocked', exitCode: result.status ?? null } } };
}

function writeEntries(file, entries) {
  fs.mkdirSync(path.dirname(file), { recursive: true });
  const temp = `${file}.${process.pid}.tmp`;
  fs.writeFileSync(temp, `${json(entries)}\n`, { encoding: 'utf8', mode: 0o600 });
  fs.renameSync(temp, file);
}

export function saveLocalAgent(input, { file = defaultLocalAgentConfigPath(), expectedRevision = '', confirm = false } = {}) {
  const checked = validateLocalAgent(input);
  if (!checked.ok) return { ok: false, status: 'blocked', errors: checked.errors };
  const entries = readEntries(file);
  const currentRevision = digest(entries);
  if (!confirm) return { ok: false, status: 'confirmation-required', error: 'confirmation-required', revision: currentRevision };
  if (expectedRevision !== currentRevision) return { ok: false, status: 'stale', error: 'preview-stale', revision: currentRevision };
  const preflight = runLocalAgentPreflight(checked.entry);
  if (!preflight.ok) return { ok: false, status: 'blocked', error: 'preflight-failed', preflight };
  const next = { ...preflight.entry, verified: true, permissionSeam: 'local-agent-preflight-v1', preflight: preflight.entry.preflight };
  const updated = [...entries.filter(entry => entry.id !== next.id), next].sort((a, b) => a.id.localeCompare(b.id));
  writeEntries(file, updated);
  return { ok: true, status: 'saved', schema: SCHEMA, revision: digest(updated), agent: publicEntry(next), preflight };
}

export function removeLocalAgent(id, { file = defaultLocalAgentConfigPath(), expectedRevision = '', confirm = false } = {}) {
  if (!ID.test(String(id || ''))) return { ok: false, status: 'blocked', error: 'invalid-id' };
  const entries = readEntries(file);
  const currentRevision = digest(entries);
  if (!confirm) return { ok: false, status: 'confirmation-required', error: 'confirmation-required', revision: currentRevision };
  if (expectedRevision !== currentRevision) return { ok: false, status: 'stale', error: 'preview-stale', revision: currentRevision };
  const updated = entries.filter(entry => entry.id !== id);
  if (updated.length === entries.length) return { ok: false, status: 'blocked', error: 'agent-not-found' };
  writeEntries(file, updated);
  return { ok: true, status: 'removed', schema: SCHEMA, revision: digest(updated), id };
}

export function loadConfiguredLocalAgents(file = defaultLocalAgentConfigPath()) {
  const entries = readEntries(file);
  return loadWorkerConfig(entries).workers;
}

export { DANGEROUS_WORKER_ARGS };
