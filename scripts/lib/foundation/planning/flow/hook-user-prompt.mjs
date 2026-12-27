#!/usr/bin/env node
/**
 * UserPromptSubmit hook runner for Claude / Codex / Grok.
 * Usage: node scripts/lib/foundation/planning/flow/hook-user-prompt.mjs
 * Reads hook JSON from stdin, writes JSON additionalContext to stdout.
 */

import path from 'node:path';
import { fileURLToPath } from 'node:url';

import { detectHookClient, runUserPromptSubmitHook } from './user-prompt-submit.mjs';
import { resolveStableAiosRoot } from '../../platform/aios-runtime-root.mjs';

async function main() {
  const chunks = [];
  for await (const chunk of process.stdin) chunks.push(chunk);
  const stdinText = Buffer.concat(chunks.map((c) => Buffer.from(c))).toString('utf8');

  const here = path.dirname(fileURLToPath(import.meta.url));
  const fallbackRoot = path.resolve(here, '../../../../..');
  const defaultRoot = process.env.CLAUDE_PROJECT_DIR
    || resolveStableAiosRoot({ rootDir: process.env.AIOS_ROOT || fallbackRoot }).root
    || fallbackRoot;

  let cwd = defaultRoot;
  let payload = {};
  try {
    payload = JSON.parse(stdinText || '{}');
    if (payload.cwd && path.isAbsolute(payload.cwd)) cwd = payload.cwd;
    else if (payload.workspaceRoot && path.isAbsolute(payload.workspaceRoot)) cwd = payload.workspaceRoot;
  } catch {
    payload = {};
  }

  const { exitCode, output } = await runUserPromptSubmitHook({
    rootDir: cwd,
    stdinText,
    client: detectHookClient(payload),
  });
  process.stdout.write(`${JSON.stringify(output)}\n`);
  process.exitCode = exitCode;
}

main().catch((error) => {
  process.stderr.write(`[aios-plan-hook] ${error.message}\n`);
  process.stdout.write(`${JSON.stringify({
    additionalContext: '',
    decision: { disposition: 'direct', persistence: 'none', reason: 'hook-error' },
  })}\n`);
  process.exitCode = 0;
});
