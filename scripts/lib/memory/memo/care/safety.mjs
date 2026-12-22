import path from 'node:path';
import { spawnSync } from 'node:child_process';
import { fileURLToPath } from 'node:url';

import { resolveMemoCliRuntime } from '../../../foundation/platform/native-runtime.mjs';

const ROOT_DIR = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '../../../../..');

function unsupported(detail) {
  const error = new Error(detail);
  error.code = 'AIOS_MEMO_SAFETY_RUNTIME_UNAVAILABLE';
  return error;
}

// Thin forwarding only: the Go ingress sanitizer is the sole policy owner.
function invokeNativeSanitize(content, { allowEmpty = false, target = '' } = {}) {
  const runtime = resolveMemoCliRuntime(ROOT_DIR);
  if (!runtime) throw unsupported('Native memory runtime unavailable; cannot evaluate memory content safety');
  const args = [...runtime.args, 'sanitize', '--json'];
  if (allowEmpty) args.push('--allow-empty');
  if (target) args.push('--target', String(target));
  const result = spawnSync(runtime.command, args, {
    input: String(content ?? ''),
    encoding: 'utf8',
    windowsHide: true,
    timeout: 15000,
    maxBuffer: 1024 * 1024,
    env: { ...process.env, AIOS_ROOT_DIR: ROOT_DIR },
  });
  let payload = null;
  try { payload = JSON.parse(String(result.stdout || '').trim()); } catch { /* fail closed below */ }
  if (result.error || result.signal || !payload || typeof payload !== 'object') {
    throw unsupported('Native memory sanitizer failed to return a structured verdict');
  }
  if (result.status === 0 && payload.ok === true) return payload;
  if (result.status !== 0 && payload.ok === false) {
    return {
      ok: false,
      id: String(payload.id || payload.code || 'unsafe-content'),
      reason: String(payload.reason || payload.detail || 'content rejected by native sanitizer'),
    };
  }
  throw unsupported('Native memory sanitizer returned an inconsistent verdict');
}

export function scanWorkspaceMemoryContent(content = '', { allowEmpty = false, target = 'memory content' } = {}) {
  const verdict = invokeNativeSanitize(content, { allowEmpty, target });
  if (verdict.ok) return { ok: true, id: 'ok', reason: '' };
  return { ok: false, id: verdict.id, reason: verdict.reason };
}

export function sanitizeWorkspaceMemoryContent(content = '', { allowEmpty = false, target = 'memory content' } = {}) {
  const verdict = invokeNativeSanitize(content, { allowEmpty, target });
  if (verdict.ok) {
    return {
      ok: true,
      id: 'ok',
      reason: '',
      text: String(verdict.text ?? ''),
      redactions: Array.isArray(verdict.redactions) ? verdict.redactions : [],
    };
  }
  return { ok: false, id: verdict.id, reason: verdict.reason };
}

export function assertWorkspaceMemoryContentSafe(content = '', { allowEmpty = false, target = 'memory content' } = {}) {
  const result = scanWorkspaceMemoryContent(content, { allowEmpty, target });
  if (result.ok) return;
  const error = new Error(`Blocked unsafe ${target}: ${result.reason} (${result.id})`);
  error.code = 'AIOS_MEMO_UNSAFE_CONTENT';
  throw error;
}
