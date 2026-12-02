// scripts/lib/tooling/components/browser/runtime/runtime-readiness.mjs — browser MCP runtime readiness.
// Single owner of the question "can this AIOS root actually serve browser MCP?".
// Callers that want to advertise a browser server to a client (the Pi-global
// mcp.json) ask here instead of re-deriving browser paths on their own.
import fs from 'node:fs';

import { resolveNativeRuntime } from '../../../../foundation/platform/native-runtime.mjs';
import { resolveLocalBrowserMcpScript } from './runtime-paths.mjs';

// Browser MCP runtime is ready when the pure-Go `aios-native browser` binary is
// built and verified. A missing CDP profile is deliberately NOT a blocker —
// without one the runtime launches a local Chrome/Edge/Chromium binary directly.
export function isBrowserMcpRuntimeInstalled({ rootDir = '', existsSync = fs.existsSync } = {}) {
  const root = String(rootDir || '').trim();
  if (!root) return false;
  if (existsSync === fs.existsSync) {
    return Boolean(resolveNativeRuntime(root, { service: 'browser' }));
  }
  return existsSync(resolveLocalBrowserMcpScript(root));
}
