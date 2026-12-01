import os from 'node:os';
import { callNativeWorkflow as call } from '../../../tooling/cli/dispatch/workflow.mjs';

export const renderCavemanBadge = (mode) => call('statusline.badge', mode);
export function resolveCavemanFlagPath({ env = process.env, homeDir = os.homedir() } = {}) {
  return call('statusline.path', { env: { CLAUDE_CONFIG_DIR: env.CLAUDE_CONFIG_DIR }, homeDir });
}
export function readCavemanMode(input = {}) {
  const { env = process.env, homeDir = os.homedir() } = input;
  if (Object.hasOwn(input, 'fsImpl')) {
    const target = resolveCavemanFlagPath({ env, homeDir });
    let raw;
    try {
      if (input.fsImpl.lstatSync(target).isSymbolicLink()) return '';
      raw = input.fsImpl.readFileSync(target, 'utf8').slice(0, 64);
    } catch { return ''; }
    return call('statusline.mode', raw);
  }
  return call('statusline.read', { env: { CLAUDE_CONFIG_DIR: env.CLAUDE_CONFIG_DIR }, homeDir });
}
export const composeStatusline = (input = {}) => call('statusline.compose', input);
