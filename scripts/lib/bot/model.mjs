const PROVIDERS = {
  'openai-compatible': { path: '/chat/completions' },
  openai: { path: '/chat/completions' },
};

export function providerPath(provider) {
  return PROVIDERS[provider]?.path || '/chat/completions';
}

export function normalizeBaseUrl(baseUrl) {
  const raw = String(baseUrl || '').trim().replace(/\/+$/, '');
  if (!raw) throw new Error('baseUrl required');
  const url = new URL(raw);
  if (!/^https?:$/.test(url.protocol)) throw new Error('baseUrl must be http(s)');
  return raw;
}

function completionsUrl(config) {
  const base = normalizeBaseUrl(config.baseUrl);
  const suffix = providerPath(config.provider);
  return base.endsWith('/v1') ? `${base}${suffix}` : `${base}/v1${suffix}`;
}

function authHeaders(apiKey) {
  return {
    'content-type': 'application/json',
    ...(apiKey ? { authorization: `Bearer ${apiKey}` } : {}),
  };
}

export async function verifyProvider({ config, apiKey, fetchImpl = fetch }) {
  const response = await fetchImpl(completionsUrl(config), {
    method: 'POST',
    headers: authHeaders(apiKey),
    body: JSON.stringify({
      model: config.model,
      messages: [{ role: 'user', content: 'Reply with pong.' }],
      stream: false,
    }),
  });
  if (!response.ok) throw new Error(`provider-verify-failed:${response.status}`);
  const payload = await response.json();
  const content = payload?.choices?.[0]?.message?.content ?? '';
  return { ok: true, content: String(content) };
}

export async function createChatStream({ config, apiKey, messages, fetchImpl = fetch }) {
  return fetchImpl(completionsUrl(config), {
    method: 'POST',
    headers: authHeaders(apiKey),
    body: JSON.stringify({ model: config.model, messages, stream: true }),
  });
}

export function parseSseDataLines(chunkText, state, { flush = false } = {}) {
  state.buffer += chunkText;
  const pieces = [];
  const consumeLine = (rawLine) => {
    const line = rawLine.replace(/\r$/, '');
    if (line.startsWith('data:')) {
      const data = line.slice(5).trim();
      if (!data) {
        // ignore empty event payload
      } else if (data === '[DONE]') {
        pieces.push({ done: true });
      } else {
        try {
          const parsed = JSON.parse(data);
          const content = parsed?.choices?.[0]?.delta?.content;
          if (typeof content === 'string' && content.length > 0) pieces.push({ content });
        } catch {
          // partial or non-JSON SSE data; skip
        }
      }
    }
  };
  let newline = state.buffer.indexOf('\n');
  while (newline >= 0) {
    const line = state.buffer.slice(0, newline);
    state.buffer = state.buffer.slice(newline + 1);
    consumeLine(line);
    newline = state.buffer.indexOf('\n');
  }
  if (flush && state.buffer.trim()) {
    const rest = state.buffer;
    state.buffer = '';
    consumeLine(rest);
  }
  return pieces;
}

export async function streamModelChat({ config, apiKey, messages, onDelta, fetchImpl = fetch }) {
  const upstream = await createChatStream({ config, apiKey, messages, fetchImpl });
  if (!upstream.ok || !upstream.body) {
    const error = new Error(`provider-stream-failed:${upstream.status}`);
    error.status = upstream.status;
    throw error;
  }
  const reader = upstream.body.getReader();
  const decoder = new TextDecoder();
  const state = { buffer: '' };
  let full = '';
  for (;;) {
    const { value, done } = await reader.read();
    if (done) break;
    const pieces = parseSseDataLines(decoder.decode(value, { stream: true }), state);
    for (const piece of pieces) {
      if (piece.content) {
        full += piece.content;
        await onDelta?.(piece.content);
      }
    }
  }
  const tail = parseSseDataLines(decoder.decode(), state, { flush: true });
  for (const piece of tail) {
    if (piece.content) {
      full += piece.content;
      await onDelta?.(piece.content);
    }
  }
  return full;
}
