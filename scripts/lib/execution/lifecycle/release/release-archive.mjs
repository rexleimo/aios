import fs from 'node:fs';
import { crc32, gunzipSync, inflateRawSync } from 'node:zlib';

function text(bytes) { return bytes.subarray(0, bytes.indexOf(0) < 0 ? bytes.length : bytes.indexOf(0)).toString('utf8'); }

function pax(bytes) {
  const values = {};
  for (let offset = 0; offset < bytes.length;) {
    const space = bytes.indexOf(32, offset), length = Number(bytes.subarray(offset, space).toString());
    if (!Number.isSafeInteger(length) || length <= space - offset || offset + length > bytes.length) throw new Error('Invalid release tar extended header');
    const record = bytes.subarray(space + 1, offset + length - 1).toString(), equal = record.indexOf('=');
    values[record.slice(0, equal)] = record.slice(equal + 1);
    offset += length;
  }
  return values;
}

function tarMembers(bytes) {
  const members = [];
  let attributes = {};
  for (let offset = 0; offset + 512 <= bytes.length;) {
    const header = bytes.subarray(offset, offset + 512);
    if (header.every(byte => byte === 0)) break;
    const size = Number.parseInt(text(header.subarray(124, 136)).trim() || '0', 8);
    const checksum = Number.parseInt(text(header.subarray(148, 156)).trim(), 8);
    const actual = header.reduce((sum, byte, index) => sum + (index >= 148 && index < 156 ? 32 : byte), 0);
    if (!Number.isSafeInteger(size) || size < 0 || offset + 512 + size > bytes.length || checksum !== actual) throw new Error('Invalid release tar header');
    const data = bytes.subarray(offset + 512, offset + 512 + size), type = String.fromCharCode(header[156] || 48);
    offset += 512 + Math.ceil(size / 512) * 512;
    if (type === 'x') { attributes = pax(data); continue; }
    if (type === 'g') { pax(data); continue; }
    const prefix = text(header.subarray(345, 500));
    const name = attributes.path || (prefix ? prefix + '/' : '') + text(header.subarray(0, 100));
    const mode = Number.parseInt(text(header.subarray(100, 108)).trim() || '0', 8);
    if (!['0', '2', '5'].includes(type)) throw new Error('Unsupported release tar member: ' + name);
    members.push({ name, mode, type: type === '5' ? 'directory' : type === '2' ? 'symlink' : 'file', data: type === '2' ? Buffer.from(attributes.linkpath || text(header.subarray(157, 257))) : data });
    attributes = {};
  }
  return members;
}

function zipMembers(bytes) {
  let end = bytes.length - 22;
  while (end >= Math.max(0, bytes.length - 65557) && bytes.readUInt32LE(end) !== 0x06054b50) end--;
  if (end < 0 || bytes.readUInt32LE(end) !== 0x06054b50 || end + 22 + bytes.readUInt16LE(end + 20) !== bytes.length) throw new Error('Invalid release ZIP end record');
  if (bytes.readUInt16LE(end + 4) || bytes.readUInt16LE(end + 6)) throw new Error('Split release ZIP is unsupported');
  const count = bytes.readUInt16LE(end + 10), members = [];
  let offset = bytes.readUInt32LE(end + 16);
  for (let index = 0; index < count; index++) {
    if (bytes.readUInt32LE(offset) !== 0x02014b50) throw new Error('Invalid release ZIP directory');
    const flags = bytes.readUInt16LE(offset + 8), method = bytes.readUInt16LE(offset + 10);
    const compressed = bytes.readUInt32LE(offset + 20), size = bytes.readUInt32LE(offset + 24);
    const nameLength = bytes.readUInt16LE(offset + 28), extraLength = bytes.readUInt16LE(offset + 30), commentLength = bytes.readUInt16LE(offset + 32);
    const name = bytes.subarray(offset + 46, offset + 46 + nameLength).toString('utf8');
    const mode = bytes.readUInt32LE(offset + 38) >>> 16, local = bytes.readUInt32LE(offset + 42);
    if (flags & 1 || ![0, 8].includes(method) || bytes.readUInt32LE(local) !== 0x04034b50) throw new Error('Unsupported release ZIP member: ' + name);
    const start = local + 30 + bytes.readUInt16LE(local + 26) + bytes.readUInt16LE(local + 28);
    if (start + compressed > offset) throw new Error('Invalid release ZIP payload bounds');
    const packed = bytes.subarray(start, start + compressed), data = method === 8 ? inflateRawSync(packed) : packed;
    if (data.length !== size) throw new Error('Invalid release ZIP payload length: ' + name);
    const centralCrc = bytes.readUInt32LE(offset + 16), localCrc = bytes.readUInt32LE(local + 14);
    if (centralCrc !== localCrc || crc32(data) >>> 0 !== centralCrc) throw new Error('Release ZIP CRC mismatch: ' + name);
    members.push({ name, mode, type: name.endsWith('/') ? 'directory' : (mode & 0o170000) === 0o120000 ? 'symlink' : 'file', data, directoryOffset: offset });
    offset += 46 + nameLength + extraLength + commentLength;
  }
  return members;
}

/** Git ZIP omits Unix mode metadata for ordinary files; encode the complete declared modes. */
export function writeReleaseZipModes(filename, inventory) {
  const bytes = fs.readFileSync(filename), expected = new Map(inventory.map(entry => [entry.name, entry]));
  for (const member of zipMembers(bytes)) {
    const entry = expected.get(member.name);
    if (!entry && member.type !== 'directory') throw new Error('Unexpected release ZIP member: ' + member.name);
    const mode = member.type === 'directory' ? 0o40755 : entry.type === 'symlink' ? 0o120777 : Number.parseInt(entry.mode, 8);
    bytes.writeUInt16LE(0x031e, member.directoryOffset + 4);
    const flags = bytes.readUInt32LE(member.directoryOffset + 38) & 0xffff;
    bytes.writeUInt32LE(((mode << 16) | flags) >>> 0, member.directoryOffset + 38);
  }
  fs.writeFileSync(filename, bytes);
}

/** Authenticate emitted members against the raw staged inventory, independently of Git attributes. */
export function verifyReleaseArchive(filename, format, inventory) {
  const bytes = fs.readFileSync(filename);
  const members = format === 'tar.gz' ? tarMembers(gunzipSync(bytes)) : zipMembers(bytes);
  const remaining = new Map(inventory.map(entry => [entry.name, entry]));
  const seen = new Set();
  for (const member of members) {
    const components = member.name.split('/');
    if (components[0] !== 'aios' || components.some(part => part === '..' || part === '.') || member.name.includes('\\') || member.name.includes('\0') || seen.has(member.name)) throw new Error('Invalid release archive member path: ' + member.name);
    seen.add(member.name);
    if (member.type === 'directory') continue;
    const expected = remaining.get(member.name);
    if (!expected || member.type !== expected.type || !member.data.equals(expected.data)
      || (member.type === 'file' && (member.mode & 0o777) !== (expected.mode === '100755' ? 0o755 : 0o644))) throw new Error('Release archive payload or mode mismatch: ' + member.name + ' (actual ' + member.mode.toString(8) + ', expected ' + expected?.mode + ')');
    remaining.delete(member.name);
  }
  if (remaining.size) throw new Error('Release archive omitted payload: ' + remaining.keys().next().value);
  return members.filter(member => member.type !== 'directory');
}
