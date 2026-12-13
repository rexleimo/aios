import { spawnSync } from 'node:child_process';
import { getCommandSpawnSpec } from '../../../../foundation/platform/process.mjs';

export function spawnInherited(command, args, cwd, env, input) {
  const spec = getCommandSpawnSpec(command, args, { env });
  const result = spawnSync(spec.command, spec.args, {
    windowsHide: true,
    cwd,
    env,
    stdio: input === undefined ? 'inherit' : ['pipe', 'inherit', 'inherit'],
    input,
    shell: spec.shell ?? false,
  });

  if (result.error) {
    const reason = result.error.message || String(result.error);
    console.error(`[contextdb-shell-bridge] failed to run ${command}: ${reason}`);
    return 1;
  }

  return result.status ?? 1;
}
