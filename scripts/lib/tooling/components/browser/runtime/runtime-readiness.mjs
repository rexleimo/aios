// scripts/lib/tooling/components/browser/runtime/runtime-readiness.mjs — browser MCP runtime readiness.
// Single owner of the question "can this AIOS root actually serve browser MCP?".
// Callers that want to advertise a browser server to a client (the Pi-global
// mcp.json) ask here instead of re-deriving browser paths on their own.
import fs from 'node:fs';
import path from 'node:path';

import { resolveNativeRuntime } from '../../../../foundation/platform/native-runtime.mjs';
import { resolveLocalBrowserMcpScript } from './runtime-paths.mjs';

// Browser MCP runtime is ready when either the pure-Go `aios-native browser`
// binary is built/verified or the legacy Node/Playwright fallback (launcher
// script, mcp-server package, and installed Playwright dependency) is present.
// A missing CDP profile is deliberately NOT a blocker — without one the runtime
// launches its own local Chromium/Chrome, which is the supported default; CDP
// only matters for attaching to an external browser.
export function isBrowserMcpRuntimeInstalled({ rootDir = '', existsSync = fs.existsSync } = {}) {
  const root = String(rootDir || '').trim();
  if (!root) return false;
  if (existsSync === fs.existsSync && resolveNativeRuntime(root, { service: 'browser' })) {
    return true;
  }
  return existsSync(resolveLocalBrowserMcpScript(root))
    && existsSync(path.join(root, 'mcp-server', 'package.json'))
    && existsSync(path.join(root, 'mcp-server', 'node_modules', 'playwright', 'package.json'));
}
