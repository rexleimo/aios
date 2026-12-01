#!/usr/bin/env node
// Compatibility entry; credential behavior and platform authority belong to Go.
import { spawn } from 'node:child_process';
import { fileURLToPath } from 'node:url';
import { resolveAuthRuntime } from './lib/foundation/platform/native-runtime.mjs';

try {
  const root = fileURLToPath(new URL('../', import.meta.url));
  const runtime = resolveAuthRuntime(root);
  const child = spawn(runtime.command, ['cred', ...process.argv.slice(2)], {
    stdio: 'inherit', windowsHide: true,
  });
  child.once('error', () => {
    process.stderr.write('error: Native Auth runtime unavailable; build or update the native runtime.\n');
    process.exitCode = 1;
  });
  child.once('exit', code => { process.exitCode = code ?? 1; });
} catch (error) {
  process.stderr.write(`error: ${error.message}\n`);
  process.exitCode = 1;
}
