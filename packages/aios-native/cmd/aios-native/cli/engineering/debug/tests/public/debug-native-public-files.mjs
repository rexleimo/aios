import fs from 'node:fs';
import path from 'node:path';
import crypto from 'node:crypto';
import { fileURLToPath } from 'node:url';

export const planning = path.dirname(fileURLToPath(import.meta.url));
export const root = path.resolve(planning, '../../../../../../../../..');
export const workItemKey = 'turn:opencode:anonymous:684015abc5360e36';
export const activationId = 'bd2ec04e-8424-47e6-9b1a-88089cc2d1ce';
export const hash = bytes => crypto.createHash('sha256').update(bytes).digest('hex');
export const load = file => JSON.parse(fs.readFileSync(file, 'utf8'));
export const nativeRoot = path.join(root, 'dist/native');
export const binaryFile = path.join(nativeRoot, process.platform === 'win32' ? 'aios-native.exe' : 'aios-native');
export function within(base, file) {
  const relative = path.relative(path.resolve(base), path.resolve(file));
  return relative !== '' && !relative.startsWith(`..${path.sep}`) && relative !== '..' && !path.isAbsolute(relative);
}
export function relativeFile(base, value) {
  if (typeof value !== 'string' || path.isAbsolute(value) || !within(base, path.resolve(base, value))) throw Error('relative input escapes declared root');
  return path.resolve(base, value);
}
export function bind(file) {
  const absolute = path.resolve(file);
  if (!fs.statSync(absolute).isFile()) throw Error(`not a regular input: ${absolute}`);
  const bytes = fs.readFileSync(absolute);
  return { path: absolute, sha256: hash(bytes), bytes: bytes.length };
}
export function verifyBindings(entries) {
  return entries.map(entry => {
    const actual = bind(entry.path);
    if (actual.sha256 !== entry.sha256) throw Error(`input drift: ${entry.path}`);
    return actual;
  });
}
export function writeExclusive(name, value) {
  if (!/^debug-native-public-[a-z0-9-]+\.(?:json|txt)$/u.test(name) || /parent-admission|capture-/u.test(name)) throw Error('producer output boundary');
  const file = path.join(planning, name);
  const text = typeof value === 'string' ? value : `${JSON.stringify(value, null, 2)}\n`;
  fs.writeFileSync(file, text, { flag: 'wx' });
  return bind(file);
}
export function uniqueRecord(kind, value) {
  return writeExclusive(`debug-native-public-${kind}-${crypto.randomUUID()}.json`, value);
}
export function protectedSnapshot() {
  const names = new Set(fs.readdirSync(planning).filter(name => name.startsWith('debug-native-test-')));
  const old = load(path.join(planning, 'debug-native-test-validation.json'));
  for (const entry of old.immutableInputs) names.add(path.basename(entry.path));
  for (const name of fs.readdirSync(planning)) if (name.startsWith('debug-native-design-') || name.startsWith('secondary-native-audit-') || name.startsWith('debug-native-parent-')) names.add(name);
  const files = [...names].sort().map(name => bind(path.join(planning, name)));
  return { testArtifactsIncludingCommandRef: files.filter(entry => path.basename(entry.path).startsWith('debug-native-test-')).length, files };
}
export function verifyProtected(freeze) {
  const actualNames = protectedSnapshot().files.map(entry => entry.path);
  if (JSON.stringify(actualNames) !== JSON.stringify(freeze.files.map(entry => entry.path))) throw Error('protected artifact set changed');
  verifyBindings(freeze.files);
}
