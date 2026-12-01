import { mkdirSync, rmSync, writeFileSync } from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { resolveContextDbRuntime } from '../../platform/native-runtime.mjs';
import { ROOT_DIR, ensureSuccess, runCommand } from './common.mjs';

const CONTEXTDB_TEXT_FILE_THRESHOLD = 2048;

function materializeLongContextDbTextArg(workspaceRoot, subcommand, args = []) {
  if (subcommand !== 'event:add') return { args, cleanup: null };
  const textIndex = args.findIndex((arg) => arg === '--text');
  if (textIndex < 0 || textIndex + 1 >= args.length) return { args, cleanup: null };

  const text = String(args[textIndex + 1] ?? '');
  if (text.length <= CONTEXTDB_TEXT_FILE_THRESHOLD && !/[\r\n]/u.test(text)) return { args, cleanup: null };

  const tmpRoot = path.join(workspaceRoot || os.tmpdir(), '.aios', 'tmp');
  mkdirSync(tmpRoot, { recursive: true });
  const filePath = path.join(tmpRoot, `contextdb-event-${Date.now()}-${Math.random().toString(36).slice(2, 8)}.txt`);
  writeFileSync(filePath, text, 'utf8');
  return {
    args: [...args.slice(0, textIndex), '--text-file', filePath, ...args.slice(textIndex + 2)],
    cleanup: () => {
      try { rmSync(filePath, { force: true }); } catch { /* 临时文件清理失败不影响已写入的事件。 */ }
    },
  };
}

export function ctx(workspaceRoot, subcommand, args = []) {
  let runtime;
  try {
    runtime = resolveContextDbRuntime(ROOT_DIR);
  } catch (error) {
    const message = error instanceof Error ? error.message : String(error);
    process.stderr.write(`[aios-contextdb] ${message}\n`);
    throw error;
  }

  const materialized = materializeLongContextDbTextArg(workspaceRoot, subcommand, args);
  let result;
  try {
    result = runCommand(
      runtime.command,
      [...runtime.args, subcommand, '--workspace', workspaceRoot, ...materialized.args],
      { cwd: workspaceRoot || ROOT_DIR }
    );
  } finally {
    if (materialized.cleanup) materialized.cleanup();
  }

  if (!result.error && result.status === 0) return (result.stdout || '').trim();
  ensureSuccess(result, `contextdb ${subcommand} failed`);
  return (result.stdout || '').trim();
}

function parseJsonValue(text, getter) {
  if (!text) return '';
  const data = JSON.parse(text);
  return getter(data) || '';
}

export function extractLatestSessionId(jsonText) {
  return parseJsonValue(jsonText, (x) => x?.data?.session?.sessionId || x?.session?.sessionId);
}

export function extractCreatedSessionId(jsonText) {
  return parseJsonValue(jsonText, (x) => x?.data?.sessionId || x?.sessionId);
}
