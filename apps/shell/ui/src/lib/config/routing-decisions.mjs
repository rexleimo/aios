// apps/shell/ui/src/lib/config/routing-decisions.mjs — 网关决策日志的读侧尺子（实时路由图数据源）。
//
// 镜像 scripts/lib/tooling/model-router/session/decision-log.mjs 的读取/汇总语义；
// 自包含（不 import scripts/lib，避免 Turbopack 整仓 trace），与 lib/config/model-routing.mjs 同一先例。
// Go 网关追加日志。本模块只读，绝不写日志。
import fs from 'node:fs';
import { createHash } from 'node:crypto';
import os from 'node:os';
import path from 'node:path';

const SENSITIVE_KEYS = Object.freeze(['apiKey', 'authorization', 'headers', 'body', 'requestBody', 'secret', 'token']);

// 与 entry/command.mjs 的 gateway stateDir 同一约定：--state-dir > AIOS_GATEWAY_STATE_DIR > ~/.aios/gateway。
export function defaultStateDir(env = process.env) {
  return String(env.AIOS_GATEWAY_STATE_DIR || path.join(os.homedir(), '.aios', 'gateway'));
}

export function decisionLogPath(stateDir) {
  return path.join(stateDir, 'decisions.jsonl');
}

// Keep one bounded snapshot for active polls. Reopen on every poll to
// check read access, and invalidate on append, replacement or truncation.
export function createDecisionReader() {
  let cached;
  return function read(filePath) {
    let fd;
    try {
      fd = fs.openSync(filePath, 'r');
      const { dev, ino, size, mtimeNs, ctimeNs } = fs.fstatSync(fd, { bigint: true });
      const version = [filePath, dev, ino, size, mtimeNs, ctimeNs].join(':');
      if (cached?.version === version) return cached.snapshot;
      const snapshot = readDecisions(fd);
      cached = size <= 8n * 1024n * 1024n ? { version, snapshot } : undefined;
      return snapshot;
    } catch (error) {
      cached = undefined;
      if (error?.code === 'ENOENT') return { exists: false, entries: [] };
      throw error;
    } finally {
      if (fd !== undefined) fs.closeSync(fd);
    }
  };
}

// 读侧防御性脱敏：写侧已剥敏，这里再剥一次——日志可能被旧版本/手工写入污染。
export function sanitizeEntry(entry) {
  if (!entry || typeof entry !== 'object' || Array.isArray(entry)) return {};
  return Object.fromEntries(Object.entries(entry).filter(([key]) => !SENSITIVE_KEYS.includes(key)));
}

// 副作用函数：读 JSONL。文件缺失 = 空状态（exists:false），不是错误；坏行跳过；其它 IO 错误抛给路由层。
export function readDecisions(filePath) {
  let text;
  try {
    text = fs.readFileSync(filePath, 'utf8');
  } catch (error) {
    if (error?.code === 'ENOENT') return { exists: false, entries: [] };
    throw error;
  }
  const entries = [];
  const occurrences = new Map();
  for (const line of text.split('\n')) {
    if (!line.trim()) continue;
    try {
      const parsed = JSON.parse(line);
      if (parsed && typeof parsed === 'object' && !Array.isArray(parsed)) {
        const entry = sanitizeEntry(parsed);
        delete entry.recordKey;
        const fingerprint = createHash('sha256').update(JSON.stringify(entry)).digest('hex');
        const occurrence = occurrences.get(fingerprint) || 0;
        occurrences.set(fingerprint, occurrence + 1);
        // Assign before newest-first slicing: appends must not remount existing rows.
        entries.push({ ...entry, recordKey: `${fingerprint}:${occurrence}` });
      }
    } catch { /* 坏行跳过，不让一行污染整份日志 */ }
  }
  return { exists: true, entries };
}

// 纯函数：汇总计数器 + 按模型/客户端分组 + client→model 边（路由图的连线）。
// 诚实计数：errors = status>=400 或带 error；autoRouted = 带 intent。没有 failover 就不造 rerouted 指标。
export function summarizeDecisions(entries) {
  const summary = { requests: 0, errors: 0, autoRouted: 0, fallbacks: 0, byModel: {}, byClient: {}, edges: [] };
  const edgeMap = new Map();
  for (const entry of entries || []) {
    summary.requests += 1;
    const isError = Boolean(entry?.error) || Number(entry?.status) >= 400;
    const isAuto = Boolean(entry?.intent);
    if (isError) summary.errors += 1;
    if (isAuto) summary.autoRouted += 1;
    if (entry?.intentFallback) summary.fallbacks += 1;
    const modelId = String(entry?.modelId || '');
    const clientId = String(entry?.clientId || '');
    if (modelId) summary.byModel[modelId] = (summary.byModel[modelId] || 0) + 1;
    if (clientId) summary.byClient[clientId] = (summary.byClient[clientId] || 0) + 1;
    if (modelId) {
      const key = `${clientId}→${modelId}`;
      const edge = edgeMap.get(key) || { clientId, modelId, count: 0, errors: 0, autoRouted: 0 };
      edge.count += 1;
      if (isError) edge.errors += 1;
      if (isAuto) edge.autoRouted += 1;
      edgeMap.set(key, edge);
    }
  }
  summary.edges = [...edgeMap.values()];
  return summary;
}

// 纯函数：recent 条数上限——非法/非正 → 默认 20，合法钳到 1..100。
export function parseLimit(raw) {
  const value = Number(raw);
  if (!Number.isFinite(value) || value <= 0) return 20;
  return Math.min(Math.max(Math.floor(value), 1), 100);
}

// Calendar days in the local gateway's timezone, including today.
export function filterDecisions(entries, period, providerId, now = new Date()) {
  const days = new Map([['today', 1], ['7d', 7], ['30d', 30]]).get(period);
  const start = days && new Date(now.getFullYear(), now.getMonth(), now.getDate() - days + 1).getTime();
  return entries.filter((row) => {
    if (providerId && row.providerId !== providerId) return false;
    if (!days) return true;
    const at = Date.parse(row.at);
    return at >= start && at <= now.getTime();
  });
}

const count = (value) => Number.isSafeInteger(value) && value >= 0;

// Weight ratios by observed prompt tokens / generation time. Missing fields
// do not contribute zeroes, and incomplete streams are excluded from timings.
export function summarizeUsage(entries) {
  let cost = 0, priced = 0, baseline = 0, compared = 0, routed = 0;
  let input = 0, output = 0, measured = 0, recovered = 0;
  let cached = 0, eligible = 0, timed = 0, first = 0, generated = 0, elapsed = 0;
  for (const row of entries) {
    const usage = row.usage ?? {};
    const prompt = usage.prompt_tokens ?? usage.input_tokens;
    const completion = usage.output_tokens ?? usage.completion_tokens;
    const read = usage.cached_tokens ?? usage.prompt_tokens_details?.cached_tokens ?? usage.input_tokens_details?.cached_tokens;
    if (count(prompt) && count(completion)) {
      input += prompt;
      output += completion;
      measured++;
    }
    if (count(prompt) && count(read) && read <= prompt) {
      cached += read;
      eligible += prompt;
    }
    if (row.error || !(row.status >= 200 && row.status < 300)) continue;
    if (Number.isFinite(row.costUsd) && row.costUsd >= 0) {
      cost += row.costUsd;
      priced++;
      if (row.intent && !row.failoverCount && Number.isFinite(row.baselineCostUsd) && row.baselineCostUsd >= 0) {
        baseline += row.baselineCostUsd;
        routed += row.costUsd;
        compared++;
      }
    }
    if (row.failoverCount > 0) recovered++;
    if (!count(row.firstTokenMs)) continue;
    timed++;
    first += row.firstTokenMs;
    if (count(completion) && completion > 0 && count(row.latencyMs) && row.latencyMs > row.firstTokenMs) {
      generated += completion;
      elapsed += row.latencyMs - row.firstTokenMs;
    }
  }
  return {
    tokens: measured ? input + output : null, measured, input, output, recovered,
    costUsd: priced ? cost : null, priced, compared,
    savingsUsd: compared ? baseline - routed : null,
    savingsRate: baseline ? (baseline - routed) / baseline : null,
    cached, eligible, cacheHitRate: eligible ? cached / eligible : null,
    timed, firstTokenMs: timed ? first / timed : null,
    tokensPerSecond: elapsed ? generated * 1000 / elapsed : null,
  };
}
