import { mkdirSync, readFileSync, renameSync, writeFileSync } from 'node:fs';
import { dirname } from 'node:path';

export function extractJsonObject(raw) {
  if (typeof raw !== 'string') return null;
  let cleaned = raw.trim();
  const fence = cleaned.match(/```(?:json)?\s*([\s\S]*?)```/i);
  if (fence) cleaned = fence[1].trim();
  const start = cleaned.indexOf('{');
  const end = cleaned.lastIndexOf('}');
  if (start === -1 || end <= start) return null;
  try {
    return JSON.parse(cleaned.slice(start, end + 1));
  } catch {
    return null;
  }
}

function writeCheckpoint(outFile, data) {
  const dir = dirname(outFile);
  mkdirSync(dir, { recursive: true });
  const tmpFile = `${outFile}.tmp`;
  writeFileSync(tmpFile, `${JSON.stringify(data, null, 2)}\n`, 'utf8');
  renameSync(tmpFile, outFile);
}

export async function runWorkerBatch({
  chatUrl,
  modelId,
  tasks = [],
  systemPrompt = '',
  maxTokens = 650,
  temperature = 0.1,
  disableThinking = true,
  expectJson = false,
  outFile = '',
  fetchImpl = fetch,
  timeoutMs = 120000,
} = {}) {
  const telemetry = {
    totalCalls: 0,
    completed: 0,
    failed: 0,
    truncated: 0,
    retries: 0,
    totalPromptTokens: 0,
    totalCompletionTokens: 0,
    totalElapsedMs: 0,
  };
  const reviewAlerts = [];
  let items = [];

  if (outFile) {
    try {
      const prior = JSON.parse(readFileSync(outFile, 'utf8'));
      if (Array.isArray(prior?.items)) {
        items = prior.items;
      }
    } catch {
      // No readable prior checkpoint; start fresh.
    }
  }

  const itemIndexById = new Map(items.map((item, idx) => [item.id, idx]));

  for (const task of tasks) {
    const existingIdx = itemIndexById.get(task.id);
    if (existingIdx !== undefined && items[existingIdx]?.ok === true) {
      continue;
    }

    let content = String(task.content || '');
    let raw = '';
    let parsed = null;
    let ok = false;
    let error = null;
    let finishReason = null;
    const t0 = Date.now();

    const doCall = async (promptText) => {
      const messages = [];
      if (systemPrompt) messages.push({ role: 'system', content: systemPrompt });
      messages.push({ role: 'user', content: promptText });

      const body = { model: modelId, messages, max_tokens: maxTokens, temperature };
      if (disableThinking) {
        body.chat_template_kwargs = { enable_thinking: false };
      }

      const controller = new AbortController();
      const timer = setTimeout(() => controller.abort(), timeoutMs);
      telemetry.totalCalls += 1;

      try {
        const res = await fetchImpl(chatUrl, {
          method: 'POST',
          headers: { 'Content-Type': 'application/json; charset=utf-8' },
          body: JSON.stringify(body),
          signal: controller.signal,
        });
        const text = await res.text();
        if (!res.ok) {
          throw new Error(`HTTP ${res.status}: ${text.slice(0, 240)}`);
        }
        const data = JSON.parse(text);
        const msg = data.choices?.[0]?.message || {};
        raw = String(msg.content || msg.reasoning_content || '').trim();
        finishReason = data.choices?.[0]?.finish_reason || null;
        const usage = data.usage || {};
        telemetry.totalPromptTokens += usage.prompt_tokens || 0;
        telemetry.totalCompletionTokens += usage.completion_tokens || 0;
        ok = true;
        error = null;
      } catch (err) {
        ok = false;
        raw = '';
        error = err instanceof Error ? err.message : String(err);
      } finally {
        clearTimeout(timer);
      }
    };

    await doCall(content);

    if (expectJson) {
      parsed = extractJsonObject(raw);
      if (!ok || (parsed === null && finishReason !== 'length')) {
        telemetry.retries += 1;
        content = content.slice(0, Math.max(1, Math.floor(content.length * 0.7)));
        await doCall(content);
        parsed = ok ? extractJsonObject(raw) : null;
      }
      if (ok && parsed === null) {
        ok = false;
        error = finishReason === 'length' ? 'JSON truncated at max_tokens' : 'JSON parse failed after retry';
      }
    }

    const elapsedMs = Date.now() - t0;
    telemetry.totalElapsedMs += elapsedMs;
    if (ok) telemetry.completed += 1;
    else telemetry.failed += 1;
    if (finishReason === 'length') telemetry.truncated += 1;

    const reasons = [];
    if (!ok) reasons.push('call_failed');
    if (finishReason === 'length') reasons.push('truncated');
    if (task.isPartial) reasons.push('partial_slice');
    if (reasons.length > 0) {
      reviewAlerts.push({
        id: task.id,
        reasons,
        isPartial: Boolean(task.isPartial),
        finishReason,
      });
    }

    const record = {
      id: task.id,
      source: task.source || '',
      startLine: task.startLine ?? null,
      endLine: task.endLine ?? null,
      totalLines: task.totalLines ?? null,
      isPartial: Boolean(task.isPartial),
      ok,
      finishReason,
      elapsedMs,
      ...(expectJson ? { parsed } : {}),
      ...(ok ? { content: raw } : { raw, error }),
    };

    if (existingIdx !== undefined) {
      items[existingIdx] = record;
    } else {
      itemIndexById.set(task.id, items.length);
      items.push(record);
    }

    if (outFile) {
      writeCheckpoint(outFile, {
        modelId,
        telemetry,
        reviewAlerts,
        items,
      });
    }
  }

  return {
    modelId,
    telemetry,
    reviewAlerts,
    items,
  };
}
