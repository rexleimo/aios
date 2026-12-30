// Open the AIOS Desktop Console through the local web runtime.
//
// The Console is a local Next service shown in the system browser. This entrypoint
// deliberately has no native window shell and no platform-specific GUI runtime.
import { spawnSync } from 'node:child_process';
import path from 'node:path';
import { fileURLToPath } from 'node:url';
import { isDirectModuleInvocation } from './lib/foundation/platform/module-entry.mjs';

export function resolveRepoRoot(fromUrl = import.meta.url) {
  return path.resolve(path.dirname(fileURLToPath(fromUrl)), '..');
}

export function runApp({ rootDir = resolveRepoRoot(), spawnImpl = spawnSync } = {}) {
  const result = spawnImpl(
    process.execPath,
    [path.join(rootDir, 'scripts', 'aios-console.mjs'), '--root', rootDir],
    {
      cwd: rootDir,
      stdio: 'inherit',
      windowsHide: true,
      env: {
        ...process.env,
        AIOS_ROOT_DIR: rootDir,
        AIOS_PROJECT_ROOT: process.env.AIOS_PROJECT_ROOT || process.cwd(),
      },
    },
  );
  return {
    ok: (result?.status ?? 1) === 0,
    exitCode: result?.status ?? 1,
  };
}

if (isDirectModuleInvocation(import.meta.url)) {
  const result = runApp();
  process.exitCode = result.exitCode;
}
