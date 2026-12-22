import { createHash } from 'node:crypto';

import { tokenizeForMatch } from '../views/query.mjs';

/* A4 optional local embedding stage. The default embedder is a deterministic
 * hashed bag-of-tokens projection ("hash-lexical"): it approximates lexical
 * similarity, runs fully in-process with zero dependencies, and never phones
 * home. It is a coarse prefilter — the token/BM25 re-rank stays the judge.
 * The interface (name + async embedText -> Float32Array, L2-normalized) is
 * the seam for a real local model later; anything satisfying it can be
 * injected through searchMemoEvents({ embedder }). */

export const EMBEDDER_ENV_VAR = 'AIOS_MEMO_EMBEDDER';
export const HASH_LEXICAL_EMBEDDER = 'hash-lexical';

export function createHashLexicalEmbedder({ dims = 256 } = {}) {
  const buckets = Math.min(4096, Math.max(16, Math.floor(Number(dims) || 256)));
  return {
    name: HASH_LEXICAL_EMBEDDER,
    dims: buckets,
    async embedText(text) {
      const vector = new Float32Array(buckets);
      for (const token of tokenizeForMatch(String(text || ''))) {
        const digest = createHash('sha256').update(token, 'utf8').digest();
        const bucket = digest.readUInt32BE(0) % buckets;
        const sign = (digest[4] & 1) === 0 ? 1 : -1;
        vector[bucket] += sign;
      }
      let norm = 0;
      for (const value of vector) norm += value * value;
      norm = Math.sqrt(norm);
      if (norm > 0) {
        for (let index = 0; index < buckets; index += 1) vector[index] /= norm;
      }
      return vector;
    },
  };
}

export function resolveEmbedderFromEnv(env = process.env) {
  const raw = String(env[EMBEDDER_ENV_VAR] || '').trim().toLowerCase();
  if (!raw || raw === 'off' || raw === 'none') return null;
  if (raw === HASH_LEXICAL_EMBEDDER) return createHashLexicalEmbedder();
  if (['http', 'local-http', 'openai-compatible', 'openai'].includes(raw)) {
    const dims = Number.parseInt(String(env.AIOS_MEMO_EMBEDDER_DIMS || ''), 10);
    return createHttpEmbedder({
      url: env.AIOS_MEMO_EMBEDDER_URL,
      model: env.AIOS_MEMO_EMBEDDER_MODEL || '',
      apiKey: env.AIOS_MEMO_EMBEDDER_API_KEY || '',
      dims: Number.isFinite(dims) && dims > 0 ? dims : 0,
    });
  }
  throw new Error(`${EMBEDDER_ENV_VAR} must be "${HASH_LEXICAL_EMBEDDER}", "http" or unset (got "${raw}")`);
}

/* Inputs are L2-normalized, so the dot product is the cosine similarity. */
export function cosineSimilarity(a, b) {
  if (!a || !b || a.length !== b.length) return 0;
  let dot = 0;
  for (let index = 0; index < a.length; index += 1) dot += a[index] * b[index];
  return dot;
}

export const HTTP_ADAPTER_NAME = 'http';
export const RERANKER_ENV_VAR = 'AIOS_MEMO_RERANKER';
export const RERANKER_HASH_NAME = 'hash-lexical';

function normalizeEndpoint(base, suffix) {
  const trimmed = String(base || '').trim().replace(/\/+$/u, '');
  return trimmed.endsWith(suffix) ? trimmed : `${trimmed}${suffix}`;
}

export function createHttpEmbedder({
  url,
  model = '',
  apiKey = '',
  dims = 0,
  fetchImpl = globalThis.fetch,
  timeoutMs = 15000,
} = {}) {
  if (!String(url || '').trim()) throw new Error('AIOS_MEMO_EMBEDDER_URL is required for http embedder');
  if (typeof fetchImpl !== 'function') throw new Error('fetch is unavailable for http embedder');
  return {
    name: HTTP_ADAPTER_NAME,
    model,
    dims,
    async embedText(text) {
      const controller = new AbortController();
      const timer = setTimeout(() => controller.abort(), timeoutMs);
      try {
        const response = await fetchImpl(normalizeEndpoint(url, '/embeddings'), {
          method: 'POST',
          headers: {
            'content-type': 'application/json',
            ...(apiKey ? { authorization: `Bearer ${apiKey}` } : {}),
          },
          body: JSON.stringify({ model, input: String(text || '') }),
          signal: controller.signal,
        });
        const raw = await response.text();
        if (!response.ok) throw new Error(`embedding endpoint ${response.status}: ${raw.trim()}`);
        const payload = raw ? JSON.parse(raw) : {};
        const vector = payload?.data?.[0]?.embedding || payload?.embedding;
        if (!Array.isArray(vector)) throw new Error('embedding response contained no vector');
        if (dims > 0 && vector.length !== dims) {
          throw new Error(`embedding endpoint returned ${vector.length} dims, want ${dims}`);
        }
        return Float32Array.from(vector);
      } finally {
        clearTimeout(timer);
      }
    },
  };
}

export function createHttpReranker({
  url,
  model = '',
  apiKey = '',
  fetchImpl = globalThis.fetch,
  timeoutMs = 15000,
} = {}) {
  if (!String(url || '').trim()) throw new Error('AIOS_MEMO_RERANKER_URL is required for http reranker');
  if (typeof fetchImpl !== 'function') throw new Error('fetch is unavailable for http reranker');
  return {
    name: HTTP_ADAPTER_NAME,
    model,
    async rerank(query, documents = []) {
      const controller = new AbortController();
      const timer = setTimeout(() => controller.abort(), timeoutMs);
      try {
        const response = await fetchImpl(normalizeEndpoint(url, '/rerank'), {
          method: 'POST',
          headers: {
            'content-type': 'application/json',
            ...(apiKey ? { authorization: `Bearer ${apiKey}` } : {}),
          },
          body: JSON.stringify({ model, query: String(query || ''), documents: documents.map(String) }),
          signal: controller.signal,
        });
        const raw = await response.text();
        if (!response.ok) throw new Error(`rerank endpoint ${response.status}: ${raw.trim()}`);
        const payload = raw ? JSON.parse(raw) : {};
        const entries = payload?.results || payload?.data || [];
        const scores = new Array(documents.length).fill(0);
        entries.forEach((entry, position) => {
          const index = Number.isInteger(entry?.index) ? entry.index : position;
          if (index < 0 || index >= scores.length) return;
          const score = entry?.relevance_score ?? entry?.score;
          if (Number.isFinite(Number(score))) scores[index] = Number(score);
        });
        return scores;
      } finally {
        clearTimeout(timer);
      }
    },
  };
}

export function createHashLexicalReranker() {
  return {
    name: RERANKER_HASH_NAME,
    async rerank(query, documents = []) {
      const queryTokens = [...tokenizeForMatch(String(query || ''))];
      return documents.map((document) => {
        const lower = String(document || '').toLowerCase();
        if (!queryTokens.length) return 0;
        let hits = 0;
        for (const token of queryTokens) if (lower.includes(token)) hits += 1;
        return hits / queryTokens.length;
      });
    },
  };
}

export function resolveRerankerFromEnv(env = process.env) {
  const raw = String(env[RERANKER_ENV_VAR] || '').trim().toLowerCase();
  if (!raw || raw === 'off' || raw === 'none') return null;
  if (raw === RERANKER_HASH_NAME) return createHashLexicalReranker();
  if (['http', 'local-http', 'openai-compatible', 'openai'].includes(raw)) {
    return createHttpReranker({
      url: env.AIOS_MEMO_RERANKER_URL,
      model: env.AIOS_MEMO_RERANKER_MODEL || '',
      apiKey: env.AIOS_MEMO_RERANKER_API_KEY || '',
    });
  }
  throw new Error(`${RERANKER_ENV_VAR} must be "${RERANKER_HASH_NAME}", "http" or unset (got "${raw}")`);
}
