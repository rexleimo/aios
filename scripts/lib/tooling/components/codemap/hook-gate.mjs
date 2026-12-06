import { ensureCodemapInstalledInBackground } from './ensure.mjs';

const HOOK_COMMAND = 'plan';
const HOOK_SUBCOMMAND = 'hook-user-prompt';

export function isCodemapHookCommand(argv = []) {
  return String(argv[0] || '').toLowerCase() === HOOK_COMMAND
    && String(argv[1] || '').toLowerCase() === HOOK_SUBCOMMAND;
}

/**
 * UserPromptSubmit 是 Codex/Grok/Claude 在桌面端都会触发的共同落点。
 * 这里只做两次 exists 检查和一次 detached spawn；已就绪时无副作用、不阻塞 hook。
 */
export function runCodemapHookGate({
  argv = [],
  rootDir,
  projectRoot,
  env = process.env,
  spawnImpl,
  now,
} = {}) {
  if (!isCodemapHookCommand(argv)) return { status: 'skipped' };
  try {
    return ensureCodemapInstalledInBackground({
      projectRoot,
      rootDir,
      env,
      io: { log() {}, warn() {} },
      spawnImpl,
      now,
    });
  } catch (error) {
    return { status: 'failed', reason: error instanceof Error ? error.message : String(error) };
  }
}
