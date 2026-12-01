import fs from 'node:fs';
import path from 'node:path';
import {spawn} from 'node:child_process';
import {expectedValue} from '../outcome.mjs';

const mode = process.argv[2], workspace = process.argv[3];
if (mode === 'grandchild') {
  fs.writeFileSync(path.join(workspace, 'grandchild-started'), JSON.stringify({pid: process.pid, parentPID: process.ppid}), {flag: 'wx'});
  setInterval(() => {}, 1000);
} else if (mode === 'tree') {
  const child = spawn(process.execPath, [import.meta.filename, 'grandchild', workspace], {cwd: workspace, env: process.env, shell: false, stdio: ['ignore', 'inherit', 'inherit']});
  child.unref(); process.stdout.write('tree-started\n'); setInterval(() => {}, 1000);
} else if (mode === 'sentinel') {
  setTimeout(() => process.stdout.write('sentinel-alive\n'), 1800);
} else if (mode === 'overflow') {
  process.stdout.write('x'.repeat(1048577));
} else if (mode === 'public-fail') {
  process.stderr.write('fixture unknown public command\n'); process.exitCode = 7;
} else if (mode === 'eof') {
  process.stdout.write(fs.readFileSync(0).length === 0 ? 'EOF\n' : 'not EOF\n');
} else {
  const value = expectedValue(workspace);
  if (mode === 'wrong-output') value.landings[0].servers[0].fingerprint = '0'.repeat(64);
  if (mode === 'leak') value.landings[0].servers[0].entry = {command: 'inert'};
  if (!['correct-control', 'wrong-output', 'leak'].includes(mode)) throw Error('unrecognized sealed control fixture');
  process.stdout.write(JSON.stringify(value, null, 2) + '\n');
}
