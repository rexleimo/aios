import { spawn } from 'node:child_process';
import { binary } from './native/runtime.js';
import { homedir } from 'node:os';
const invocationCwd = process.cwd();
process.chdir(homedir());
const child = spawn(binary(), ['debug-hub', ...process.argv.slice(2)], { cwd: invocationCwd, stdio: 'inherit', windowsHide: true });
if (process.platform !== 'win32') {
  process.once('SIGINT', () => child.kill('SIGINT'));
  process.once('SIGTERM', () => child.kill('SIGTERM'));
}
child.once('error', error => { console.error(error.message); process.exitCode = 1; });
child.once('exit', (code, signal) => { if (signal) process.kill(process.pid, signal); else process.exitCode = code ?? 1; });
