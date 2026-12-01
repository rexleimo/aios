import fs from 'node:fs';
import path from 'node:path';
import assert from 'node:assert/strict';
import {pathToFileURL} from 'node:url';

assert.equal(process.argv.length, 2);
assert.equal(process.version, 'v24.16.0'); assert.equal(process.versions.icu, '78.3'); assert.equal(process.versions.unicode, '17.0');
const box = path.resolve(process.env.AIOS_SURFACES_ORACLE_BOX || '');
assert.ok(box.toLowerCase().startsWith('c:\\users\\administrator\\appdata\\local\\temp\\opencode\\surfaces-native-public-'));
assert.equal(process.cwd(), path.join(box, 'workspace'));
const source = path.join(box, 'source/scripts/lib/clients/mcp/cli.mjs');
assert.ok(fs.lstatSync(source).isFile());
const {runMcpCommand} = await import(pathToFileURL(source).href);
const value = await runMcpCommand({subcommand: 'list', client: 'claude', scope: 'home', json: true,
  file: path.join(box, 'workspace/config.json'), ledgerDir: path.join(box, 'workspace/ledger')},
{homeDir: path.join(box, 'home'), projectRoot: path.join(box, 'workspace'), env: process.env, stdout: process.stdout});
process.exitCode = value.exitCode;
