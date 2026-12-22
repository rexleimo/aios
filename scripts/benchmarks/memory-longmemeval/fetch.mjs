#!/usr/bin/env node
// Fetch and verify the pinned LongMemEval-S cleaned dataset into gitignored .aios/.
import { createHash } from 'node:crypto';
import { createWriteStream } from 'node:fs';
import { mkdir, readFile, rename, rm, stat } from 'node:fs/promises';
import { dirname, join, resolve } from 'node:path';
import { fileURLToPath } from 'node:url';
import { Readable } from 'node:stream';

export const REVISION = '98d7416c24c778c2fee6e6f3006e7a073259d48f';
export const FILE = 'longmemeval_s_cleaned.json';
export const SHA256 = 'd6f21ea9d60a0d56f34a05b609c79c88a451d2ae03597821ea3d5a9678c3a442';
const URL_BASE = 'https://huggingface.co/datasets/xiaowu0162/longmemeval-cleaned/resolve';

export function cachePath(root, revision = REVISION) {
  return join(root, '.aios', 'benchmarks', 'longmemeval', revision, FILE);
}

export async function sha256File(path) {
  const hash = createHash('sha256');
  const data = await readFile(path);
  hash.update(data);
  return hash.digest('hex');
}

export async function verifyDataset(path, expected = SHA256) {
  const info = await stat(path);
  const digest = await sha256File(path);
  return { path, bytes: info.size, sha256: digest, verified: digest === expected };
}

async function download(url, target) {
  await mkdir(dirname(target), { recursive: true });
  const temporary = `${target}.part`;
  try {
    const response = await fetch(url, { redirect: 'follow' });
    if (!response.ok || !response.body) throw new Error(`download failed: HTTP ${response.status} ${url}`);
    await new Promise((resolvePromise, reject) => {
      const source = Readable.fromWeb(response.body);
      const sink = createWriteStream(temporary);
      source.on('error', reject);
      sink.on('error', reject);
      sink.on('finish', resolvePromise);
      source.pipe(sink);
    });
    await rename(temporary, target);
  } catch (error) {
    await rm(temporary, { force: true });
    throw error;
  }
}

async function main() {
  const args = process.argv.slice(2);
  const option = (name, fallback) => {
    const index = args.indexOf(`--${name}`);
    return index >= 0 && args[index + 1] ? args[index + 1] : fallback;
  };
  const revision = option('revision', REVISION);
  const root = resolve(option('root', process.cwd()));
  const target = option('out', cachePath(root, revision));
  const offline = args.includes('--offline');
  try {
    let result = await verifyDataset(target);
    if (!result.verified) {
      if (offline) throw new Error(`cached dataset SHA-256 mismatch: ${result.sha256}`);
      const url = `${URL_BASE}/${revision}/${FILE}`;
      console.log(`[longmemeval] downloading ${url}`);
      await download(url, target);
      result = await verifyDataset(target);
    }
    if (!result.verified) throw new Error(`dataset SHA-256 mismatch: ${result.sha256} != ${SHA256}`);
    if (!offline) await rm(`${target}.meta.json`, { force: true });
    console.log(JSON.stringify({ ok: true, revision, ...result }));
  } catch (error) {
    console.error(`[longmemeval] ${error.message}`);
    process.exit(1);
  }
}

if (process.argv[1] && resolve(process.argv[1]) === fileURLToPath(import.meta.url)) {
  await main();
}
