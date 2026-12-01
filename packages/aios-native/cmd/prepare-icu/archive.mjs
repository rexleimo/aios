import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import {createHash, randomUUID} from 'node:crypto';
import {inflateRawSync} from 'node:zlib';
import {spawnSync} from 'node:child_process';

export const defaultCacheDirectory = path.join(os.tmpdir(), 'opencode', 'aios-icu-78.3');
export const sha256 = raw => createHash('sha256').update(raw).digest('hex');

export function requireHash(raw, expected, label) {
  const actual = sha256(raw);
  if (actual !== expected) throw new Error(`ICU SHA-256 mismatch for ${label}: expected ${expected}; got ${actual}`);
}

// 只有准备工具访问网络；运行时永远只加载已校验的本地文件。
export async function cachedArchive(pin, cacheDirectory = defaultCacheDirectory) {
  fs.mkdirSync(cacheDirectory, {recursive:true});
  const filename = path.join(cacheDirectory, pin.sha256 + '-' + path.posix.basename(new URL(pin.url).pathname));
  if (fs.existsSync(filename)) {
    requireHash(fs.readFileSync(filename), pin.sha256, filename);
    return filename;
  }
  const response = await fetch(pin.url, {signal:AbortSignal.timeout(120_000)});
  if (!response.ok) throw new Error(`ICU official download failed: HTTP ${response.status}: ${pin.url}`);
  const raw = Buffer.from(await response.arrayBuffer());
  requireHash(raw, pin.sha256, pin.url);
  const temporary = filename + '.' + randomUUID() + '.tmp';
  try {
    fs.writeFileSync(temporary, raw, {flag:'wx'});
    fs.renameSync(temporary, filename);
  } finally { fs.rmSync(temporary, {force:true}); }
  return filename;
}

// 按固定成员读取 ZIP；不把归档中的路径写入文件系统，也不依赖 GNU tar 识别 ZIP。
function zipMember(raw, member) {
  let end = raw.length - 22;
  for (; end >= Math.max(0, raw.length - 65557); end--) {
    if (raw.readUInt32LE(end) === 0x06054b50) break;
  }
  if (end < 0 || raw.readUInt32LE(end) !== 0x06054b50) throw new Error('ICU ZIP has no end record');
  const count = raw.readUInt16LE(end + 10);
  let offset = raw.readUInt32LE(end + 16);
  if (count === 0xffff || offset === 0xffffffff) throw new Error('ICU ZIP64 is not supported');
  for (let i = 0; i < count; i++) {
    if (raw.readUInt32LE(offset) !== 0x02014b50) throw new Error('ICU ZIP central directory is invalid');
    const nameLength = raw.readUInt16LE(offset + 28);
    const extraLength = raw.readUInt16LE(offset + 30);
    const commentLength = raw.readUInt16LE(offset + 32);
    const name = raw.subarray(offset + 46, offset + 46 + nameLength).toString('utf8');
    if (name === member) {
      const method = raw.readUInt16LE(offset + 10);
      const size = raw.readUInt32LE(offset + 20);
      const originalSize = raw.readUInt32LE(offset + 24);
      const local = raw.readUInt32LE(offset + 42);
      if (originalSize > 128 * 1024 * 1024 || raw.readUInt32LE(local) !== 0x04034b50) throw new Error('ICU ZIP member is invalid');
      const start = local + 30 + raw.readUInt16LE(local + 26) + raw.readUInt16LE(local + 28);
      const data = raw.subarray(start, start + size);
      const result = method === 0 ? data : method === 8 ? inflateRawSync(data, {maxOutputLength:originalSize}) : null;
      if (!result || result.length !== originalSize) throw new Error(`ICU ZIP member compression/size invalid: ${member}`);
      return result;
    }
    offset += 46 + nameLength + extraLength + commentLength;
  }
  throw new Error(`ICU archive member missing: ${member}`);
}

export function readArchiveMember(filename, member) {
  if (filename.endsWith('.zip')) return zipMember(fs.readFileSync(filename), member);
  const result = spawnSync('tar', ['-xOf', filename, member], {encoding:null, windowsHide:true, timeout:60_000, maxBuffer:128 * 1024 * 1024});
  if (result.error) throw result.error;
  if (result.status !== 0) throw new Error(`ICU tar extraction failed: ${result.stderr?.toString('utf8')}`);
  return result.stdout;
}
