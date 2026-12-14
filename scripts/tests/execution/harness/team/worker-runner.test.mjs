import assert from 'node:assert/strict';
import fs from 'node:fs';
import { mkdtemp, rm, writeFile } from 'node:fs/promises';
import os from 'node:os';
import path from 'node:path';
import test from 'node:test';

import { computeWorkerBudget, probeWorkerEndpoint } from '../../../../lib/execution/harness/worker/probe.mjs';
import { runWorkerBatch } from '../../../../lib/execution/harness/worker/runner.mjs';
import { sliceFileLines } from '../../../../lib/execution/harness/worker/slicer.mjs';
import { runModelRouterCommand } from '../../../../lib/tooling/model-router/entry/command.mjs';
import { parseModelRouterArgs } from '../../../../lib/tooling/cli/parse-args/govern/model-router.mjs';

function jsonResponse(body, status = 200) {
  return new Response(JSON.stringify(body), {
    status,
    headers: { 'Content-Type': 'application/json' },
  });
}

test('probeWorkerEndpoint detects model and context window and computes safe budget', async () => {
  const fetchMock = async (url) => {
    if (url.endsWith('/v1/models')) {
      return jsonResponse({ data: [{ id: 'Qwen4-35B-A3B-Q4', max_model_len: 2048 }] });
    }
    if (url.endsWith('/health')) {
      return jsonResponse({ status: 'ok', max_context: 2048, model: 'Qwen4-35B-A3B-Q4' });
    }
    return new Response('not found', { status: 404 });
  };

  const probe = await probeWorkerEndpoint({
    endpoint: 'http://127.0.0.1:18089/v1',
    fetchImpl: fetchMock,
  });

  assert.equal(probe.ok, true);
  assert.equal(probe.modelId, 'Qwen4-35B-A3B-Q4');
  assert.equal(probe.detectedContext, 2048);
  assert.equal(probe.chatUrl, 'http://127.0.0.1:18089/v1/chat/completions');
  const expected = computeWorkerBudget({ maxContext: 2048 });
  assert.deepEqual(probe.budget, expected);
  assert.ok(probe.budget.maxInputChars >= 256 && probe.budget.maxInputChars < 2048);
});

test('sliceFileLines splits files on line boundaries with accurate coverage metadata', async () => {
  const rootDir = await mkdtemp(path.join(os.tmpdir(), 'aios-worker-slicer-'));
  try {
    const filePath = path.join(rootDir, 'sample.mjs');
    const lines = Array.from({ length: 12 }, (_, idx) => `export const line_${idx + 1} = "${'x'.repeat(30)}";`);
    await writeFile(filePath, lines.join('\n'), 'utf8');

    const chunks = sliceFileLines({ rootDir, filePath: 'sample.mjs', maxChars: 150 });
    assert.ok(chunks.length >= 3);
    assert.equal(chunks[0].startLine, 1);
    assert.equal(chunks[0].isPartial, true);
    assert.equal(chunks[chunks.length - 1].endLine, 12);
    assert.equal(chunks[chunks.length - 1].totalLines, 12);
    for (let i = 1; i < chunks.length; i += 1) {
      assert.equal(chunks[i].startLine, chunks[i - 1].endLine + 1);
    }
  } finally {
    await rm(rootDir, { recursive: true, force: true });
  }
});

test('runWorkerBatch runs sequentially, resumes checkpoints, shrink-retries invalid JSON, and flags truncation', async () => {
  const rootDir = await mkdtemp(path.join(os.tmpdir(), 'aios-worker-runner-'));
  const outFile = path.join(rootDir, 'checkpoint.json');
  try {
    let inFlight = 0;
    let maxInFlight = 0;
    let badJsonAttempts = 0;

    const fetchMock = async (_url, init) => {
      inFlight += 1;
      maxInFlight = Math.max(maxInFlight, inFlight);
      await new Promise((resolve) => setTimeout(resolve, 10));
      const payload = JSON.parse(init.body);
      const prompt = payload.messages[payload.messages.length - 1].content;
      inFlight -= 1;

      assert.deepEqual(payload.chat_template_kwargs, { enable_thinking: false });

      if (prompt.startsWith('TASK_RETRY')) {
        badJsonAttempts += 1;
        if (badJsonAttempts === 1) {
          return jsonResponse({
            choices: [{ message: { content: 'not valid json' }, finish_reason: 'stop' }],
            usage: { prompt_tokens: 20, completion_tokens: 10 },
          });
        }
        return jsonResponse({
          choices: [{ message: { content: '{"ok":true}' }, finish_reason: 'stop' }],
          usage: { prompt_tokens: 14, completion_tokens: 6 },
        });
      }

      return jsonResponse({
        choices: [{ message: { content: '{"truncated":true' }, finish_reason: 'length' }],
        usage: { prompt_tokens: 30, completion_tokens: 50 },
      });
    };

    const tasks = [
      { id: 't1', source: 'a.mjs', startLine: 1, endLine: 5, totalLines: 10, isPartial: true, content: 'TASK_RETRY_LONG_PAYLOAD' },
      { id: 't2', source: 'a.mjs', startLine: 6, endLine: 10, totalLines: 10, isPartial: true, content: 'TASK_TRUNCATED' },
    ];

    const firstRun = await runWorkerBatch({
      chatUrl: 'http://127.0.0.1:18089/v1/chat/completions',
      modelId: 'Qwen4-35B-A3B-Q4',
      tasks,
      expectJson: true,
      outFile,
      fetchImpl: fetchMock,
    });

    assert.equal(maxInFlight, 1);
    assert.equal(firstRun.telemetry.totalCalls, 3);
    assert.equal(firstRun.telemetry.retries, 1);
    assert.equal(firstRun.telemetry.completed, 1);
    assert.equal(firstRun.telemetry.failed, 1);
    assert.equal(firstRun.telemetry.truncated, 1);
    assert.equal(firstRun.telemetry.totalPromptTokens, 64);
    assert.equal(firstRun.telemetry.totalCompletionTokens, 66);
    assert.equal(firstRun.reviewAlerts.length, 2);
    assert.ok(fs.existsSync(outFile));

    // Resume should skip completed 't1' and only re-attempt failed 't2'.
    let resumeCalls = 0;
    const secondRun = await runWorkerBatch({
      chatUrl: 'http://127.0.0.1:18089/v1/chat/completions',
      modelId: 'Qwen4-35B-A3B-Q4',
      tasks,
      expectJson: true,
      outFile,
      fetchImpl: async () => {
        resumeCalls += 1;
        return jsonResponse({
          choices: [{ message: { content: '{"resumed":true}' }, finish_reason: 'stop' }],
          usage: { prompt_tokens: 10, completion_tokens: 5 },
        });
      },
    });

    assert.equal(resumeCalls, 1);
    assert.equal(secondRun.items.length, 2);
    assert.equal(secondRun.items[0].id, 't1');
    assert.equal(secondRun.items[1].ok, true);
  } finally {
    await rm(rootDir, { recursive: true, force: true });
  }
});

test('parseModelRouterArgs parses worker flags and routes worker subcommand without registry', async () => {
  const parsed = parseModelRouterArgs([
    'model-router',
    'worker',
    '--endpoint',
    'http://127.0.0.1:18089',
    '--probe',
    '--files',
    'a.mjs,b.mjs',
    '--out',
    'out.json',
    '--expect-json',
    '--json',
  ]);
  assert.equal(parsed.command, 'model-router');
  assert.equal(parsed.options.subcommand, 'worker');
  assert.equal(parsed.options.endpoint, 'http://127.0.0.1:18089');
  assert.equal(parsed.options.probe, true);
  assert.equal(parsed.options.files, 'a.mjs,b.mjs');
  assert.equal(parsed.options.out, 'out.json');
  assert.equal(parsed.options.expectJson, true);
  assert.equal(parsed.options.json, true);

  const logs = [];
  const res = await runModelRouterCommand(
    { subcommand: 'worker', endpoint: 'http://127.0.0.1:1', json: true },
    { rootDir: process.cwd(), io: { log: (m) => logs.push(m), error: (m) => logs.push(m) } },
  );
  assert.equal(res.exitCode, 1);
  assert.ok(logs.some((line) => line.includes('Missing --probe, --manifest, or --files')));
});
