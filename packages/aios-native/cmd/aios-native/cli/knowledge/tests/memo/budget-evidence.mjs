import { execFileSync } from 'node:child_process';
import fs from 'node:fs';
import path from 'node:path';
import { fileURLToPath, pathToFileURL } from 'node:url';

const rootDir = path.resolve(path.dirname(fileURLToPath(import.meta.url)), ...Array(8).fill('..'));
const target = 'packages/aios-native/cmd/aios-native/cli/knowledge/memo';
const { runStandards } = await import(pathToFileURL(path.join(rootDir, 'rex-harness/src/standards/check.mjs')));
// Include this untracked migration slice explicitly. The canonical checker still
// owns measurement/disposition; ordinary tracked-only CLI cannot see new files.
const gitImpl = (args, cwd) => {
  const command = args[0] === 'ls-files'
    ? ['ls-files', '--cached', '--others', '--exclude-standard', '-z', '--', target]
    : args;
  return { ok: true, stdout: execFileSync('git', command, { cwd, encoding: 'buffer' }), stderr: '' };
};
const records = [];
for (const rule of ['directoryEntries', 'fileLines']) {
  const result = await runStandards({
    rootDir, rule, gitImpl, extensions: ['.go', '.mjs'], json: true,
    io: { log(line) { records.push(JSON.parse(line)); } },
  });
  if (result.exitCode !== 0) process.exitCode = result.exitCode;
}
const evidence = { scope: target, includesUntracked: true, engine: 'rex-harness/src/standards/check.mjs#runStandards', records };
fs.writeFileSync(path.join(rootDir, '.aios/planning/go-native/memo-cli-core-budgets.json'), `${JSON.stringify(evidence, null, 2)}\n`);
process.stdout.write(`${JSON.stringify(evidence)}\n`);
