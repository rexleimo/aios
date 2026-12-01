import crypto from 'node:crypto';
import fs from 'node:fs';
import path from 'node:path';
import { fileURLToPath } from 'node:url';

export const root = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '../../../../../../../..');
export const planning = path.join(root, '.aios/planning/go-native');
export const draftRoot = path.join(root, 'scripts/tests/foundation/platform/native/compat/gateway');
export const sha = bytes => crypto.createHash('sha256').update(bytes).digest('hex');
export function filesUnder(directory) {
  if (!fs.existsSync(directory)) return [];
  return fs.readdirSync(directory, { withFileTypes: true }).flatMap(entry => {
    const file = path.join(directory, entry.name);
    if (entry.isSymbolicLink()) throw new Error('Symlink requires explicit admission: ' + file);
    return entry.isDirectory() ? filesUnder(file) : [file];
  }).sort();
}
export function bind(file) {
  const absolute = path.isAbsolute(file) ? file : path.join(root, file);
  const bytes = fs.readFileSync(absolute);
  return { path: path.relative(root, absolute).replaceAll('\\', '/'), sha256: sha(bytes), bytes: bytes.length };
}
export function nativeBindings() {
  return filesUnder(path.join(root, 'packages/aios-native')).filter(file => !file.includes(path.sep + 'bin' + path.sep) && !file.endsWith('.exe')).map(bind);
}
export function testBindings() {
  return [...filesUnder(draftRoot), ...fs.readdirSync(planning).filter(name => name.startsWith('gateway-native-test-') && (name.endsWith('.mjs') || name.endsWith('-scope.json'))).map(name => path.join(planning, name))].sort().map(bind);
}
export function changes(before, after) {
  const old = new Map(before.map(item => [item.path, item.sha256]));
  const next = new Map(after.map(item => [item.path, item.sha256]));
  return [...new Set([...old.keys(), ...next.keys()])].filter(file => old.get(file) !== next.get(file)).map(file => ({ path: file, before: old.get(file) ?? null, after: next.get(file) ?? null }));
}
export function writeExclusive(file, value) {
  const text = JSON.stringify(value, null, 2) + '\n';
  fs.writeFileSync(file, text, { flag: 'wx' });
  return { path: file, sha256: sha(text) };
}
