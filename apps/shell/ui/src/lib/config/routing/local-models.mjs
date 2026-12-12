import { modelBindingId } from './model-catalog.mjs';
import { serializeTargetRef } from './target-refs.mjs';

export const localBaseUrl = 'http://127.0.0.1:3425/v1';

// Offer local discovery only for a fresh catalog or a matching direct, keyless connection.
export function localSource(editable, bindings) {
  if (!editable.providers.length && !bindings.length && !editable.customModels.length) {
    return { id: 'magpie', baseUrl: localBaseUrl, authMode: 'none', apiKeyEnv: '',
      endpointStyle: 'standard', protocols: ['openai-chat'], models: [] };
  }
  return editable.providers.find(item => item.id === 'magpie' && item.baseUrl === localBaseUrl &&
    item.enabled !== false && item.authMode === 'none' && item.endpointStyle !== 'relay' &&
    !item.protocolBaseUrls?.['openai-chat'] && item.protocols.includes('openai-chat'));
}

export function localChoice(upstreamModel, bindings) {
  const id = modelBindingId('magpie', upstreamModel, bindings.map(item => item.id));
  const model = { id, label: upstreamModel, upstreamModel, provider: 'magpie', protocols: ['openai-chat'] };
  return { model, target: serializeTargetRef({ kind: 'model', id }) };
}

export function readModelIds(data) {
  if (!Array.isArray(data)) return null;
  return [...new Set(data.map(item => item?.id).filter(id =>
    typeof id === 'string' && id.length > 0 && id.length <= 256 &&
    !/[\s\p{Cc}\p{Cf}\p{Cs}]/u.test(id)))];
}
