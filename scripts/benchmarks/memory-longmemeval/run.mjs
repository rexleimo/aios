#!/usr/bin/env node
// Run the native LongMemEval-S retrieval harness (smoke subset or full set) and
// optionally render a Markdown report containing aggregate metrics and receipts.
import { spawnSync } from 'node:child_process';
import { existsSync } from 'node:fs';
import { mkdir, readFile, writeFile } from 'node:fs/promises';
import { dirname, join, resolve } from 'node:path';
import { pathToFileURL, fileURLToPath } from 'node:url';
import { cachePath, REVISION, verifyDataset } from './fetch.mjs';

function arg(args, name, fallback) {
  const index = args.indexOf(`--${name}`);
  return index >= 0 && args[index + 1] ? args[index + 1] : fallback;
}

function percent(value) {
  return `${(Number(value) * 100).toFixed(2)}%`;
}

export function renderMarkdown(report) {
  const byType = new Map();
  for (const row of report.perQuestion || []) {
    const bucket = byType.get(row.questionType) || { type: row.questionType, total: 0, hit: 0, recallAll: 0 };
    bucket.total += 1;
    if (row.hitAt5) bucket.hit += 1;
    if (row.recallAllAt5) bucket.recallAll += 1;
    byType.set(row.questionType, bucket);
  }
  const lines = [
    `# LongMemEval-S report: ${report.mode}`,
    '',
    `- Dataset: \`${report.dataset}\` (revision \`${report.revision}\`)`,
    `- Generated: ${report.generatedAt}`,
    `- Questions: ${report.total}`,
    `- hit@5: ${percent(report.hitAt5)} (${report.hitAt5})`,
    `- recall-all@5: ${percent(report.recallAllAt5)} (${report.recallAllAt5})`,
    `- p95 latency: ${report.p95LatencyMs} ms`,
    `- mean latency: ${report.meanLatencyMs} ms`,
    '',
    '## Per question type',
    '',
    '| Question type | Questions | hit@5 | recall-all@5 |',
    '|---|---:|---:|---:|',
  ];
  for (const bucket of [...byType.values()].sort((a, b) => a.type.localeCompare(b.type))) {
    lines.push(`| ${bucket.type} | ${bucket.total} | ${percent(bucket.hit / bucket.total)} | ${percent(bucket.recallAll / bucket.total)} |`);
  }
  lines.push('', '## Per-question receipts', '', '| Question | Type | hit@5 | recall-all@5 | Latency ms | Retrieved sessions |', '|---|---|---:|---:|---:|---|');
  for (const row of report.perQuestion || []) {
    lines.push(`| \`${row.questionId}\` | ${row.questionType || ''} | ${row.hitAt5 ? 'yes' : 'no'} | ${row.recallAllAt5 ? 'yes' : 'no'} | ${row.latencyMs} | ${(row.retrievedSessionIds || []).map((id) => `\`${id}\``).join(', ')} |`);
  }
  lines.push('');
  return lines.join('\n');
}

async function ensureBinary(root, packagesDir) {
  const binary = join(root, '.aios', 'bin', process.platform === 'win32' ? 'memory-longmemeval.exe' : 'memory-longmemeval');
  if (existsSync(binary)) return binary;
  await mkdir(dirname(binary), { recursive: true });
  const result = spawnSync('go', ['build', '-p', '1', '-o', binary, './cmd/memory-longmemeval'], {
    cwd: packagesDir,
    stdio: 'inherit',
    windowsHide: true,
    env: { ...process.env, GOMAXPROCS: process.env.GOMAXPROCS || '2' },
  });
  if (result.error) throw result.error;
  if (result.status !== 0) throw new Error('failed to build memory-longmemeval');
  return binary;
}

async function main() {
  const args = process.argv.slice(2);
  const root = resolve(arg(args, 'root', process.cwd()));
  const revision = arg(args, 'revision', REVISION);
  const mode = arg(args, 'mode', 'baseline');
  const smoke = args.includes('--smoke');
  const limit = arg(args, 'limit', smoke ? '5' : '0');
  const dataset = arg(args, 'dataset', cachePath(root, revision));
  const defaultName = smoke ? `longmemeval-s-smoke-${mode}.json` : `longmemeval-s-${mode}.json`;
  const out = resolve(arg(args, 'out', join(root, 'docs', 'reports', defaultName)));
  const markdown = arg(args, 'markdown', out.replace(/\.json$/i, '.md'));
  if (args.includes('--render-only')) {
    const existing = JSON.parse(await readFile(out, 'utf8'));
    await writeFile(markdown, renderMarkdown(existing));
    console.log(JSON.stringify({ ok: true, report: out, markdown }));
    return;
  }
  const tagToolStride = arg(args, 'tag-tool-stride', mode === 'trust-weighted' ? '3' : '0');
  const trustWeight = arg(args, 'trust-weight', mode === 'trust-weighted' ? '0.85' : '0');
  const verified = await verifyDataset(dataset);
  if (!verified.verified) throw new Error(`dataset SHA-256 mismatch: ${verified.sha256}`);
  const binary = await ensureBinary(root, join(root, 'packages', 'aios-native'));
  const command = [binary, '--dataset', dataset, '--limit', limit, '--mode', mode, '--revision', revision, '--out', out, '--tag-tool-stride', tagToolStride, '--trust-weight', trustWeight];
  if (smoke) command.push('--smoke');
  const run = spawnSync(command[0], command.slice(1), { cwd: root, stdio: 'inherit', windowsHide: true });
  if (run.error) throw run.error;
  if (run.status !== 0) throw new Error(`memory-longmemeval exited with ${run.status}`);
  const report = JSON.parse(await readFile(out, 'utf8'));
  await writeFile(markdown, renderMarkdown(report));
  console.log(JSON.stringify({ ok: true, report: out, markdown, total: report.total, hitAt5: report.hitAt5, recallAllAt5: report.recallAllAt5, p95LatencyMs: report.p95LatencyMs }));
}

if (process.argv[1] && pathToFileURL(resolve(process.argv[1])).href === pathToFileURL(fileURLToPath(import.meta.url)).href) {
  main().catch((error) => { console.error(`[longmemeval] ${error.message}`); process.exit(1); });
}
