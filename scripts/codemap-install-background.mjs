#!/usr/bin/env node
import path from 'node:path';
import { fileURLToPath } from 'node:url';
import { rmSync } from 'node:fs';

import { installCodemap } from './lib/tooling/components/codemap/codemap.mjs';

const rootDir = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '..');
const projectRoot = path.resolve(process.argv[2] || process.cwd());
const client = process.argv[3] || 'all';
const lockPath = path.join(projectRoot, '.aios', 'codemap-install.lock');

try {
  await installCodemap({ rootDir, projectRoot, client, io: console });
} catch (error) {
  console.error(`[codemap] background install failed: ${error instanceof Error ? error.message : String(error)}`);
  process.exitCode = 1;
} finally {
  rmSync(lockPath, { force: true });
}
