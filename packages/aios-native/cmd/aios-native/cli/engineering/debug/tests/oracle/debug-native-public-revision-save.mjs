// Preserve preparation source/manifest bytes before final control corrections.
import fs from 'node:fs';
import path from 'node:path';
import { planning, hash, uniqueRecord } from '../../../../../../../../../.aios/planning/go-native/debug-native-public-files.mjs';

const names = fs.readdirSync(planning).filter(name => name.startsWith('debug-native-public-') && !name.startsWith('debug-native-public-revision-'));
const entries = names.map(name => {
  const bytes = fs.readFileSync(path.join(planning, name));
  return { path: path.join(planning, name), sha256: hash(bytes), base64: bytes.toString('base64') };
});
const output = uniqueRecord('revision', { kind: 'debug-native.pre-final-preparation-source-archive.v1', reason: 'Preserve first sealed preparation before classifying JSON-null/primitive responses as behavior and adding controls. Original admitted artifacts unchanged.', entries, actualGoExecuted: false });
console.log(JSON.stringify({ output, files: entries.length, actualGoExecuted: false }));
