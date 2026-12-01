import { spawnSync } from 'node:child_process';
import path from 'node:path';
import { fileURLToPath } from 'node:url';
import { resolveContextDbRuntime } from '../foundation/platform/native-runtime.mjs';

const HERE = path.dirname(fileURLToPath(import.meta.url));
const REPO_ROOT = path.resolve(HERE, '..', '..', '..');

function getCommandFailureDetail(result) {
  if (result?.error) {
    return result.error.message || String(result.error);
  }
  const stderr = String(result?.stderr || '').trim();
  const stdout = String(result?.stdout || '').trim();
  return stderr || stdout || `contextdb cli failed with exit code ${result?.status ?? 1}`;
}

export function runContextDbCli(
  args = [],
  { cwd = REPO_ROOT, env = process.env, rootDir = REPO_ROOT, spawnSyncImpl = spawnSync } = {}
) {
  let runtime;
  try {
    runtime = resolveContextDbRuntime(rootDir);
  } catch (error) {
    const message = error instanceof Error ? error.message : String(error);
    process.stderr.write(`[aios-contextdb] ${message}\n`);
    throw error;
  }

  const result = spawnSyncImpl(runtime.command, [...runtime.args, ...args], {
    windowsHide: true,
    cwd,
    env,
    encoding: 'utf8',
    maxBuffer: 16 * 1024 * 1024,
  });

  if (result.error) {
    throw result.error;
  }

  if (result.status !== 0) {
    throw new Error(getCommandFailureDetail(result));
  }

  const stdout = String(result.stdout || '').trim();
  return stdout.length > 0 ? JSON.parse(stdout) : {};
}
