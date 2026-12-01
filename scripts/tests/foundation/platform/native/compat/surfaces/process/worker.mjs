import fs from 'node:fs';
import {spawn} from 'node:child_process';

const spec = JSON.parse(fs.readFileSync(process.argv[2], 'utf8'));
let admitted = false;
fs.writeFileSync(spec.ready, JSON.stringify({pid: process.pid}), {flag: 'wx'});
process.stdin.once('data', bytes => {
  if (String(bytes) !== 'GO\n') {process.exitCode = 2; process.stdin.destroy(); return;}
  admitted = true; process.stdin.destroy();
  const descriptors = [fs.openSync(spec.input, 'r'), fs.openSync(spec.output, 'wx'), fs.openSync(spec.error, 'wx')];
  let child, spawnError = null;
  try {child = spawn(spec.executable, spec.args, {cwd: spec.cwd, env: spec.env, shell: false, windowsHide: true, stdio: descriptors});}
  catch (error) {
    descriptors.forEach(fd => fs.closeSync(fd));
    fs.writeFileSync(spec.targetResult, JSON.stringify({exitCode: null, signal: null, spawnError: {message: error.message}, targetPID: null}), {flag: 'wx'});
    return;
  }
  fs.writeFileSync(spec.targetStart, JSON.stringify({targetPID: child.pid, executable: spec.executable, argv: spec.args, createdAt: new Date().toISOString()}), {flag: 'wx'});
  child.once('error', error => {spawnError = {name: error.name, code: error.code, message: error.message};});
  child.once('close', (exitCode, signal) => {
    descriptors.forEach(fd => fs.closeSync(fd));
    fs.writeFileSync(spec.targetResult, JSON.stringify({exitCode, signal, spawnError, targetPID: child.pid}), {flag: 'wx'});
  });
});
process.stdin.once('end', () => {if (!admitted) process.exitCode = 2;});
