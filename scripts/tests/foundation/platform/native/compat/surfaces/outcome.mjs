import fs from 'node:fs';
import path from 'node:path';
import {isDeepStrictEqual} from 'node:util';
import {domain, sha} from './artifact.mjs';

export function fixtureContract() {
  return JSON.parse(fs.readFileSync(path.join(domain, 'fixtures/case.json'), 'utf8'));
}
export function publicArgs(workspace) {
  return ['cli', 'mcp', 'list', '--client', 'claude', '--scope', 'home', '--file', path.join(workspace, 'config.json'), '--ledger-dir', path.join(workspace, 'ledger'), '--json'];
}
export function expectedValue(workspace) {
  const value = structuredClone(fixtureContract().expected);
  value.landings[0].file = path.join(workspace, 'config.json');
  return value;
}
export function inventory(directory) {
  return fs.readdirSync(directory, {withFileTypes: true}).sort((a, b) => a.name.localeCompare(b.name)).flatMap(entry => {
    const file = path.join(directory, entry.name), stat = fs.lstatSync(file);
     if (stat.isSymbolicLink()) return [{path: entry.name, type: 'symlink', target: fs.readlinkSync(file), mtimeMs: stat.mtimeMs}];
    const row = {path: entry.name, type: entry.isDirectory() ? 'directory' : 'file', mtimeMs: stat.mtimeMs};
    if (entry.isDirectory()) return [row, ...inventory(file).map(item => ({...item, path: entry.name + '/' + item.path}))];
     return [stat.isFile() ? {...row, bytes: stat.size, sha256: sha(fs.readFileSync(file))} : {...row, type: 'special'}];
  });
}
export function evaluatePublic(observation, workspace, before, after) {
  if (!observation.joined || !observation.readersClosed || observation.spawnError || observation.timedOut || observation.outputLimit || observation.signal)
    return {code: 2, result: 'INFRA', reason: 'public process did not complete within authenticated lifecycle'};
  if (!Number.isInteger(observation.exitCode)) return {code: 2, result: 'INFRA', reason: 'missing actual public exit status'};
  if (observation.exitCode !== 0) return {code: 1, result: 'RED', reason: 'actual public command failed the fixed positive contract'};
  let value;
  try {value = JSON.parse(observation.stdout);} catch {return {code: 1, result: 'RED', reason: 'public output is not the expected JSON value'};}
  if (!isDeepStrictEqual(value, expectedValue(workspace)) || observation.stderr !== '' || !observation.stdout.endsWith('\n') || observation.stdout.includes('inert'))
    return {code: 1, result: 'RED', reason: 'public privacy/ownership/value contract mismatch'};
  if (!isDeepStrictEqual(before, after)) return {code: 1, result: 'RED', reason: 'read-only public list changed fixture bytes, paths or mtimes'};
  return {code: 0, result: 'GREEN', reason: 'fixed MCP-LIST-PRIVACY positive scenario satisfied'};
}
export function finalOutcome(behavior, infrastructureErrors, cleanup) {
  return infrastructureErrors.length || !cleanup.joined || !cleanup.removed
    ? {code: 2, result: 'INFRA', reason: [...infrastructureErrors, ...(!cleanup.joined ? ['unproven owned process settlement'] : []), ...(!cleanup.removed ? ['owned cleanup failed'] : [])].join('; ')}
    : behavior;
}
