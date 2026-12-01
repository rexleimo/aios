import { readFileSync } from 'node:fs';
import path from 'node:path';
import { fileURLToPath, pathToFileURL } from 'node:url';
import { spawnSync } from 'node:child_process';

const root = path.resolve(path.dirname(fileURLToPath(import.meta.url)), ...Array(8).fill('..'));
const request = JSON.parse(readFileSync(0, 'utf8'));
const { parseMemoArgs } = await import(pathToFileURL(path.join(root, 'scripts/lib/tooling/cli/parse-args/knowledge/memo.mjs')));
const { runMemo } = await import(pathToFileURL(path.join(root, 'scripts/lib/memory/memo/cli/core/run.mjs')));
const { getMemoHelpText } = await import(pathToFileURL(path.join(root, 'scripts/lib/tooling/cli/help/memo.mjs')));
if (request.production) {
  const result = spawnSync(process.execPath, [path.join(root, 'scripts/aios.mjs'), 'memo', '--workspace', request.workspace, ...request.args], {
    cwd: request.workspace, env: process.env, encoding: 'utf8', windowsHide: true, timeout: 20000,
  });
  if (result.error) throw result.error;
  process.stdout.write(JSON.stringify({ out: result.stdout, err: result.stderr, exit: result.status }));
} else {
  const parsed = parseMemoArgs(['memo', ...request.args]);
  const result = { out: '', err: '', exit: 0, errorCode: '' };
  const write = process.stderr.write;
  process.stderr.write = (chunk) => { result.err += String(chunk); return true; };
  try {
    if (parsed.help) result.out += getMemoHelpText(parsed.options.argv);
    else await runMemo(parsed.options, {
      rootDir: parsed.options.workspaceRoot || request.workspace,
      runtimeIdentity: request.identity ?? null,
      io: { log: (text) => { result.out += `${text}\n`; } },
    });
  } catch (error) {
    result.exit = 1;
    result.err += `${error.message}\n`;
    result.errorCode = error.code || '';
  } finally { process.stderr.write = write; }
  process.stdout.write(JSON.stringify(result));
}
