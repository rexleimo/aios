import fs from 'node:fs';
import path from 'node:path';
import os from 'node:os';
import { spawnSync } from 'node:child_process';

function runnerPath() {
  if (process.env.AIOS_LITEBOX_RUNNER !== undefined) return process.env.AIOS_LITEBOX_RUNNER;
  const binary = process.platform === 'win32'
    ? 'litebox_runner_linux_on_windows_userland.exe' : 'litebox_runner_linux_userland';
  return path.join(os.homedir(), '.aios', 'litebox', 'v0.1.0', binary);
}

export function liteboxStatus() {
  const win = process.platform === 'win32';
  const format = win ? 'rewritten-tar' : 'linux-elf';
  if (!win && process.platform !== 'linux') return { available: false, reason: 'unsupported-platform', format };
  const runner = runnerPath();
  if (!runner || !path.isAbsolute(runner) || !fs.statSync(runner, { throwIfNoEntry: false })?.isFile()) {
    return { available: false, reason: 'runner-not-configured', format };
  }
  const probe = spawnSync(runner, ['--help'], {
    encoding: 'utf8', windowsHide: true, timeout: 3000, maxBuffer: 65536, env: {},
  });
  const required = win ? ['--initial-files'] : ['--rewrite-syscalls', '--unstable'];
  const available = probe.status === 0 && required.every(option => probe.stdout.includes(option));
  return { available, format, reason: available ? '' : 'runner-incompatible' };
}

function elf(bytes) {
  return bytes.length >= 64 && bytes.readUInt32BE(0) === 0x7f454c46 && bytes[4] === 2 &&
    bytes[5] === 1 && [2, 3].includes(bytes.readUInt16LE(16)) && bytes.readUInt16LE(18) === 62;
}

export function guestFormat(bytes) {
  if (elf(bytes)) return 'linux-elf';
  // Windows accepts a tar prepared by the LiteBox toolchain. The first file is the entrypoint.
  if (bytes.length >= 1536 && bytes.length % 512 === 0 &&
      bytes.subarray(0, 100).toString().split('\0')[0] === 'plugin' &&
      [0, 48].includes(bytes[156]) && bytes.subarray(257, 262).toString() === 'ustar' &&
      elf(bytes.subarray(512))) return 'rewritten-tar';
  throw new Error('plugin-invalid-litebox-image');
}

// Microsoft v0.1.0 for Windows prints this banner before guest stdout.
export function stripWindowsBanner(stdout) {
  return stdout.replace(/^System information\.\r?\n=> Max user address: 0x[\da-f]+\r?\n=> Min user address: 0x[\da-f]+\r?\n/, '');
}

export async function withLitebox(bytes, invoke) {
  const status = liteboxStatus();
  if (!status.available) throw new Error('plugin-litebox-' + status.reason);
  if (guestFormat(bytes) !== status.format) throw new Error('plugin-litebox-expected-' + status.format);
  const root = fs.mkdtempSync(path.join(os.tmpdir(), 'aios-litebox-'));
  try {
    const tar = status.format === 'rewritten-tar';
    const file = path.join(root, tar ? 'guest.tar' : 'guest.elf');
    fs.writeFileSync(file, bytes, { flag: 'wx', mode: 0o600 });
    const args = tar ? ['--initial-files', file, '/plugin'] : ['--unstable', '--rewrite-syscalls', file];
    return await invoke(runnerPath(), args, root, tar ? stripWindowsBanner : undefined);
  } finally {
    fs.rmSync(root, { recursive: true, force: true });
  }
}
