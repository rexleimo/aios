import fs from 'node:fs';
import path from 'node:path';
import { probeWorkerEndpoint } from './probe.mjs';
import { runWorkerBatch } from './runner.mjs';
import { sliceFileLines } from './slicer.mjs';

function buildSlicePrompt(taskPrompt, chunk, maxChars) {
  const header = `[${chunk.source} L${chunk.startLine}-L${chunk.endLine}/${chunk.totalLines}]`;
  const prefix = taskPrompt ? `${taskPrompt.trim()}\n${header}\n` : `${header}\n`;
  const bodyBudget = Math.max(64, maxChars - prefix.length);
  return `${prefix}${chunk.content.slice(0, bodyBudget)}`;
}

export async function runModelRouterWorkerCommand({
  rawOptions = {},
  workspaceRoot = process.cwd(),
  io = console,
  fetchImpl = fetch,
} = {}) {
  const endpoint = String(rawOptions.endpoint || 'http://127.0.0.1:18089').trim();
  const model = String(rawOptions.model || '').trim();
  const maxContext = Number(rawOptions.maxContext || rawOptions['max-context'] || 0);
  const maxTokens = Number(rawOptions.maxTokens || rawOptions['max-tokens'] || 0);

  const hasAction = rawOptions.probe === true || Boolean(rawOptions.manifest) || Boolean(rawOptions.files);
  if (!hasAction) {
    io.error('Missing --probe, --manifest, or --files');
    return { exitCode: 1 };
  }

  const probe = await probeWorkerEndpoint({
    endpoint,
    model,
    maxContext,
    maxTokens,
    fetchImpl,
  });

  if (rawOptions.probe === true) {
    if (rawOptions.json) {
      io.log(JSON.stringify(probe, null, 2));
    } else {
      io.log(`Endpoint: ${probe.chatUrl}`);
      io.log(`Model: ${probe.modelId}`);
      io.log(`Context: ${probe.detectedContext}`);
      io.log(`MaxInputChars: ${probe.budget.maxInputChars}`);
      io.log(`MaxOutputTokens: ${probe.budget.maxOutputTokens}`);
    }
    return { exitCode: 0, probe };
  }

  const taskPrompt = String(rawOptions.task || rawOptions.prompt || '').trim();
  const tasks = [];

  if (rawOptions.manifest) {
    const manifestPath = path.resolve(workspaceRoot, String(rawOptions.manifest));
    const raw = JSON.parse(fs.readFileSync(manifestPath, 'utf8'));
    const entries = Array.isArray(raw) ? raw : (raw.tasks || []);
    for (let i = 0; i < entries.length; i += 1) {
      const item = entries[i] || {};
      tasks.push({
        ...item,
        id: String(item.id || `task-${i + 1}`),
        content: String(item.content || '').slice(0, probe.budget.maxInputChars),
      });
    }
  } else if (rawOptions.files) {
    const filePaths = String(rawOptions.files).split(',').map((s) => s.trim()).filter(Boolean);
    const sliceLimit = Math.max(256, probe.budget.maxInputChars - (taskPrompt ? taskPrompt.length + 64 : 48));
    for (const filePath of filePaths) {
      const chunks = sliceFileLines({
        rootDir: workspaceRoot,
        filePath,
        maxChars: sliceLimit,
      });
      for (const chunk of chunks) {
        tasks.push({
          ...chunk,
          content: buildSlicePrompt(taskPrompt, chunk, probe.budget.maxInputChars),
        });
      }
    }
  } else {
    io.error('Missing --probe, --manifest, or --files');
    return { exitCode: 1 };
  }

  const result = await runWorkerBatch({
    chatUrl: probe.chatUrl,
    modelId: probe.modelId,
    tasks,
    systemPrompt: String(rawOptions.systemPrompt || ''),
    maxTokens: probe.budget.maxOutputTokens,
    disableThinking: rawOptions.keepThinking !== true,
    expectJson: rawOptions.expectJson === true || rawOptions['expect-json'] === true,
    outFile: rawOptions.out ? path.resolve(workspaceRoot, String(rawOptions.out)) : '',
    fetchImpl,
  });

  if (rawOptions.json) {
    io.log(JSON.stringify({ probe, result }, null, 2));
  } else {
    const t = result.telemetry || {};
    io.log(`Completed: ${t.completed || 0}  Failed: ${t.failed || 0}  Truncated: ${t.truncated || 0}`);
    io.log(`Tokens: ${t.totalPromptTokens || 0} prompt + ${t.totalCompletionTokens || 0} completion`);
    io.log(`ReviewAlerts: ${(result.reviewAlerts || []).length}`);
  }

  return { exitCode: result.telemetry.failed > 0 ? 1 : 0, probe, result };
}
