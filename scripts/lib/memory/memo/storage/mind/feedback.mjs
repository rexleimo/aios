import { createHash } from 'node:crypto';
import path from 'node:path';

import { resolveContextDbRoot } from '../../../../environment/aios/state-root.mjs';
import { appendText } from '../base/fs-io.mjs';

// Recall feedback loop: append-only telemetry recording impressions/useful
// marks. Schema v2 is query-scoped while remaining backward compatible with
// legacy v1 rows (which lack queryTokens/sessionId).
export const RECALL_FEEDBACK_FILE = 'memory-recall-feedback.jsonl';
const FEEDBACK_SIGNALS = new Set(['impression', 'useful']);
export const FEEDBACK_SESSION_CAP = 4;

export function recallFeedbackPath(rootDir, env = process.env) {
  return path.join(
    resolveContextDbRoot(rootDir, { preferLegacyExisting: true, env }),
    'telemetry',
    RECALL_FEEDBACK_FILE,
  );
}

export function feedbackTokens(query = '') {
  const lower = String(query || '').toLowerCase();
  const seen = new Set();
  const output = [];
  for (const word of lower.split(/[^a-z0-9_\-\u4e00-\u9fff]+/u).filter(Boolean)) {
    const chars = [...word];
    const hasCjk = chars.some((char) => char >= '\u4e00' && char <= '\u9fff');
    if (!hasCjk) {
      if (chars.length >= 2 && !seen.has(word)) {
        seen.add(word);
        output.push(word);
      }
      continue;
    }
    if (chars.length >= 2 && !seen.has(word)) {
      seen.add(word);
      output.push(word);
    }
    for (let i = 0; i + 1 < chars.length; i += 1) {
      const gram = chars[i] + chars[i + 1];
      if (!seen.has(gram)) {
        seen.add(gram);
        output.push(gram);
      }
    }
  }
  return output;
}

export function feedbackQueryHash(query = '') {
  const normalized = String(query || '').toLowerCase().trim().split(/\s+/u).filter(Boolean).join(' ');
  if (!normalized) return '';
  return createHash('sha256').update(normalized, 'utf8').digest('hex').slice(0, 16);
}

export function feedbackQuerySimilarity(current, row) {
  const currentTokens = current.tokens?.length ? current.tokens : feedbackTokens(current.query);
  const rawQuery = String(row.query || '');
  const historicalTokens = row.tokens?.length ? row.tokens : feedbackTokens(rawQuery);
  if (historicalTokens.length === 0 && rawQuery === '') return 1;
  if (currentTokens.length === 0 || historicalTokens.length === 0) {
    return current.query && rawQuery
      && String(current.query).trim().toLowerCase() === rawQuery.trim().toLowerCase()
      ? 1 : 0;
  }
  const historical = new Set(historicalTokens);
  let hits = 0;
  for (const token of currentTokens) if (historical.has(token)) hits += 1;
  const union = currentTokens.length + historical.size - hits;
  return union === 0 ? 0 : hits / union;
}

export async function recordMemoRecallFeedback({
  workspaceRoot,
  eventIds = [],
  query = '',
  sessionId = '',
  agent = '',
  signal = 'impression',
  env = process.env,
} = {}) {
  const normalizedSignal = FEEDBACK_SIGNALS.has(signal) ? signal : '';
  if (!workspaceRoot || !normalizedSignal) return { status: 'skipped', reason: 'missing-root-or-signal', recorded: 0 };
  const ids = [...new Set((Array.isArray(eventIds) ? eventIds : [eventIds])
    .map((id) => String(id || '').trim())
    .filter(Boolean))]
    .slice(0, 32);
  if (ids.length === 0) return { status: 'skipped', reason: 'no-event-ids', recorded: 0 };
  const clippedQuery = String(query || '').slice(0, 300);
  const row = {
    schemaVersion: 2,
    kind: 'aios.memory-recall-feedback',
    at: new Date().toISOString(),
    signal: normalizedSignal,
    query: clippedQuery,
    queryHash: feedbackQueryHash(clippedQuery),
    queryTokens: feedbackTokens(clippedQuery),
    sessionId: String(sessionId || '').slice(0, 120),
    agent: String(agent || '').toLowerCase().slice(0, 60),
  };
  try {
    await appendText(recallFeedbackPath(workspaceRoot, env), `${ids.map((eventId) => `${JSON.stringify({ ...row, eventId })}\n`).join('')}`);
  } catch {
    return { status: 'error', reason: 'write-failed', recorded: 0 };
  }
  return { status: 'recorded', recorded: ids.length, signal: normalizedSignal };
}

export async function readMemoFeedbackScores({ workspaceRoot, env = process.env } = {}) {
  const { readJsonlEvents } = await import('../events/events-read.mjs');
  const empty = new Map();
  if (!workspaceRoot) return empty;
  try {
    const { events } = await readJsonlEvents(recallFeedbackPath(workspaceRoot, env), { tolerateMalformed: true });
    const scores = new Map();
    for (const row of events) {
      if (row?.kind !== 'aios.memory-recall-feedback' || !row.eventId) continue;
      const entry = scores.get(row.eventId) || { impressions: 0, useful: 0, rows: [] };
      if (row.signal === 'useful') entry.useful += 1;
      else if (row.signal === 'impression') entry.impressions += 1;
      const query = String(row.query || '');
      entry.rows.push({
        signal: row.signal,
        query,
        queryHash: String(row.queryHash || row.query_hash || ''),
        tokens: Array.isArray(row.queryTokens)
          ? row.queryTokens.map(String)
          : (Array.isArray(row.query_tokens) ? row.query_tokens.map(String) : feedbackTokens(query)),
        sessionId: String(row.sessionId || row.session_id || ''),
      });
      scores.set(row.eventId, entry);
    }
    return scores;
  } catch {
    return empty;
  }
}

export function applyMemoFeedbackBoost(baseScore, feedback, query = '') {
  if (!feedback) return baseScore;
  const rows = Array.isArray(feedback.rows) ? feedback.rows : [];
  const normalizedQuery = typeof query === 'string' ? query : String(query?.query || '');
  const currentTokens = typeof query === 'object' && query?.tokens?.length
    ? query.tokens.map(String) : feedbackTokens(normalizedQuery);
  if (rows.length === 0) {
    let score = baseScore;
    if (feedback.useful > 0) score += Math.min(feedback.useful * 1.5, 4.5);
    if (feedback.impressions >= 5 && !(feedback.useful > 0)) score *= 0.6;
    return score;
  }
  if (!normalizedQuery.trim() && currentTokens.length === 0) {
    let score = baseScore;
    if (feedback.useful > 0) score += Math.min(feedback.useful * 1.5, 4.5);
    if (feedback.impressions >= 5 && !(feedback.useful > 0)) score *= 0.6;
    return score;
  }
  const usefulSessions = new Set();
  const impressionSessions = new Set();
  const similarities = [];
  rows.forEach((row, index) => {
    const similarity = feedbackQuerySimilarity({ query: normalizedQuery, tokens: currentTokens }, row);
    if (similarity <= 0) return;
    const sessionId = row.sessionId || `legacy:${index}`;
    if (row.signal === 'useful') {
      if (usefulSessions.has(sessionId)) return;
      usefulSessions.add(sessionId);
      similarities.push(similarity);
    } else if (row.signal === 'impression') {
      impressionSessions.add(sessionId);
    }
  });
  const capped = similarities.slice(-FEEDBACK_SESSION_CAP);
  const usefulWeight = capped.reduce((sum, value) => sum + value, 0);
  let score = baseScore;
  if (capped.length > 0) score += Math.min(usefulWeight * 1.5, 4.5);
  if (impressionSessions.size >= 5 && capped.length === 0) score *= 0.6;
  return score;
}
