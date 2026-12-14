export function normalizeEndpoint(endpoint = 'http://127.0.0.1:18089') {
  let url = String(endpoint || 'http://127.0.0.1:18089').trim().replace(/\/+$/, '');
  if (url.endsWith('/v1/chat/completions')) {
    url = url.slice(0, -'/v1/chat/completions'.length);
  } else if (url.endsWith('/v1')) {
    url = url.slice(0, -3);
  }
  return url;
}

export function computeWorkerBudget({
  maxContext = 2048,
  systemChars = 400,
  maxOutputTokens = 650,
  charsPerToken = 1.6,
} = {}) {
  const safeContext = Math.max(512, Number(maxContext) || 2048);
  const safeCharsPerToken = Math.max(0.8, Number(charsPerToken) || 1.6);
  const safeOutput = Math.min(
    Math.max(64, Number(maxOutputTokens) || 650),
    Math.floor(safeContext * 0.45),
  );
  const reserve = safeOutput + Math.ceil((Number(systemChars) || 0) / safeCharsPerToken) + 120;
  const availableInputTokens = Math.max(128, safeContext - reserve);
  const maxInputChars = Math.max(256, Math.floor(availableInputTokens * safeCharsPerToken));
  return {
    maxContext: safeContext,
    maxOutputTokens: safeOutput,
    availableInputTokens,
    maxInputChars,
    charsPerToken: safeCharsPerToken,
  };
}

export async function probeWorkerEndpoint({
  endpoint = 'http://127.0.0.1:18089',
  model = '',
  maxContext = 0,
  maxTokens = 0,
  fetchImpl = fetch,
  timeoutMs = 5000,
} = {}) {
  const baseUrl = normalizeEndpoint(endpoint);

  const safeFetch = async (url) => {
    const ctrl = new AbortController();
    const timer = setTimeout(() => ctrl.abort(), timeoutMs);
    try {
      return await fetchImpl(url, { signal: ctrl.signal });
    } finally {
      clearTimeout(timer);
    }
  };

  let modelsData = null;
  let modelsOk = false;
  try {
    const res = await safeFetch(`${baseUrl}/v1/models`);
    if (res.ok) {
      modelsData = await res.json();
      modelsOk = true;
    }
  } catch {
    // Handled below if modelId cannot be resolved.
  }

  let healthData = null;
  try {
    const res = await safeFetch(`${baseUrl}/health`);
    if (res.ok) {
      healthData = await res.json();
    }
  } catch {
    // /health is optional on generic OpenAI-compatible servers.
  }

  const dataList = Array.isArray(modelsData?.data) ? modelsData.data : [];
  const modelEntry = (model && dataList.find((item) => item?.id === model)) || dataList[0] || null;
  const modelId = String(model || modelEntry?.id || healthData?.model || '').trim();

  if (!modelsOk && !modelId) {
    throw new Error(`probeWorkerEndpoint: /v1/models failed and no model could be resolved for ${baseUrl}`);
  }

  const candidates = [
    modelEntry?.max_model_len,
    modelEntry?.context_length,
    modelEntry?.limit?.context,
    modelEntry?.meta?.n_ctx,
    healthData?.max_context,
  ];
  const detectedContext = maxContext > 0
    ? Number(maxContext)
    : (candidates.find((value) => Number.isFinite(value) && value > 0) ?? 2048);

  const budget = computeWorkerBudget({
    maxContext: detectedContext,
    ...(maxTokens > 0 ? { maxOutputTokens: maxTokens } : {}),
  });

  return {
    ok: true,
    baseUrl,
    chatUrl: `${baseUrl}/v1/chat/completions`,
    modelId,
    detectedContext,
    health: healthData,
    budget,
  };
}
