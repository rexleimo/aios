#!/usr/bin/env node
// Stage a self-contained AIOS Console runtime for a native OS package.
import fs from 'node:fs';
import path from 'node:path';
import { fileURLToPath } from 'node:url';

import {
  buildUi,
  stageBuiltUi,
  stageBundledCli,
  stageBundledClientManagement,
  stageBundledBotHost,
  pruneConsoleSources,
  stageNode,
  stageRuntimeDependencies,
  stageTree,
} from './prepare-console-bundle.mjs';

const ROOT = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '..');

function parseArgs(argv) {
  const options = { root: ROOT, node: process.execPath, target: '', output: '' };
  for (let i = 0; i < argv.length; i += 1) {
    const token = argv[i];
    if (['--root', '--node', '--target', '--output'].includes(token)) {
      const value = argv[++i];
      if (!value) throw new Error(token + ' requires a value');
      options[token.slice(2)] = token === '--target' ? value : path.resolve(value);
    } else {
      throw new Error('unknown option: ' + token);
    }
  }
  if (!options.target || !options.output) throw new Error('--target and --output are required');
  return options;
}

export function stageConsolePackage({ root = ROOT, node = process.execPath, target, output } = {}) {
  const destination = path.resolve(output);
  fs.rmSync(destination, { recursive: true, force: true });
  fs.mkdirSync(destination, { recursive: true });
  buildUi(root, { node });
  stageTree(root, destination, { target });
  stageRuntimeDependencies(root, destination);
  stageBundledCli(root, destination);
  stageBundledClientManagement(root, destination);
  pruneConsoleSources(destination, { root });
  stageBundledBotHost(root, destination);
  stageBuiltUi(root, destination);
  stageNode(destination, node, {
    platform: target.startsWith('win32-') ? 'win32' : target.startsWith('darwin-') ? 'darwin' : 'linux',
  });
  fs.copyFileSync(path.join(root, 'scripts', 'aios-console.mjs'), path.join(destination, 'scripts', 'aios-console.mjs'));
  const manifest = {
    kind: 'aios.desktop-console-package.v1',
    target,
    entry: 'scripts/aios-console.mjs',
    clientManagement: 'scripts/aios-client-management.mjs',
    node: target.startsWith('win32-') ? 'bin/node.exe' : 'bin/node',
    runtime: '.',
  };
  fs.writeFileSync(path.join(destination, 'console-package.json'), JSON.stringify(manifest, null, 2) + '\n');
  return { destination, manifest };
}

const invokedPath = process.argv[1] ? path.resolve(process.argv[1]) : '';
const modulePath = path.resolve(fileURLToPath(import.meta.url));
if (invokedPath && invokedPath === modulePath) {
  try {
    const result = stageConsolePackage(parseArgs(process.argv.slice(2)));
    process.stdout.write('[console-package] staged ' + result.manifest.target + ' -> ' + result.destination + '\n');
  } catch (error) {
    process.stderr.write((error instanceof Error ? error.message : String(error)) + '\n');
    process.exitCode = 1;
  }
}
