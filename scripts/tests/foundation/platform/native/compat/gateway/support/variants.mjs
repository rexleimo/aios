const fields = (values, make) => values.map(value => ({ id: value, ...make(value) }));
export const variants = {
  'FEATURE-response-state': fields(['store', 'previous_response_id', 'conversation', 'reasoning', 'background', 'include', 'truncation', 'service_tier'], field => ({ setup: `Cross-wire Responses with nonportable nondefault ${field}; otherwise portable request`, expected: ['400 UNSUPPORTED_PROTOCOL_FEATURE; zero generation request', 'Same-wire control keeps native field; do not delete it'] })),
  'FEATURE-thinking': fields(['thinking', 'signature'], field => ({ setup: `Cross-wire Claude ${field} content versus native control`, expected: ['Explicit UNSUPPORTED_PROTOCOL_FEATURE; native preserves supported vendor content'] })),
  'FEATURE-citations': fields(['grounding', 'citation', 'annotation'], field => ({ setup: `Cross-wire response includes ${field} metadata`, expected: ['Explicit nonportable stream/response error; no silent metadata erasure or success terminal'] })),
  'FEATURE-built-in-tools': fields(['web-search', 'file-search', 'stateful'], field => ({ setup: `Cross-wire request includes ${field} tool`, expected: ['400 UNSUPPORTED_PROTOCOL_FEATURE before generation; no fake function tool'] })),
  'FEATURE-logprobs': fields(['logprobs', 'logit-bias', 'presence-penalty', 'frequency-penalty'], field => ({ setup: `Cross-wire nonempty/nonzero unrepresentable ${field}`, expected: ['400 UNSUPPORTED_PROTOCOL_FEATURE; default/absence control admitted'] })),
  'FEATURE-mid-system': fields(['system', 'developer'], field => ({ setup: `${field} instruction after first user turn in cross-wire conversation`, expected: ['400 UNSUPPORTED_PROTOCOL_FEATURE; no instruction hoisting'] })),
  'FEATURE-image-invalid': fields(['bad-base64', 'unsupported-media-type', 'ftp', 'file', 'userinfo'], field => ({ setup: `Portable user image contains ${field === 'unsupported-media-type' ? 'image/svg+xml' : field}`, expected: [`400 ${field === 'bad-base64' ? 'INVALID_PROTOCOL_REQUEST' : 'UNSUPPORTED_PROTOCOL_FEATURE'}; no upstream or remote media fetch`, 'No body deletion or silent image coercion'] })),
  'BOUND-identity-conflict': [
    { id: 'modern', setup: '/clients/claude prefix, x-aios-client:codex', expected: ['400 CLIENT_IDENTITY_CONFLICT; no upstream/classifier'] },
    { id: 'legacy', setup: '/clients/claude prefix, x-gateway-client:codex', expected: ['400 CLIENT_IDENTITY_CONFLICT; no upstream/classifier'] }
  ],
  'BOUND-identity-unknown': [
    { id: 'modern', setup: 'x-aios-client:unknown', expected: ['400 INVALID_CLIENT_IDENTITY at early gatewayClient gate'] },
    { id: 'legacy', setup: 'x-gateway-client:unknown', expected: ['Not early INVALID_CLIENT_IDENTITY; source qualification rejects unsupported routing client; no new modern whitelist'] }
  ],
  'ROUTE-intent-missing': [
    { id: 'absent-confidence', setup: 'Injected matching configured report missing confidence; threshold0.8', expected: ['Default route; classify fallback reason Low confidence (NaN < 0.8); no arbitrary report model'] },
    { id: 'wrong-label', setup: 'Injected report has wrong label, valid configured model/confidence0.9; threshold0.8; no skipped qualifier hint', expected: ['Default route; no recognized intent; source branch omits intentFallback rather than inventing reason'] },
    { id: 'wrong-model', setup: 'Injected report has configured label but wrong model/confidence0.9; threshold0.8; no skipped qualifier hint', expected: ['Default route; no arbitrary model; source branch omits intentFallback'] },
    { id: 'malformed-report', setup: 'Default model classifier emits malformed structured report', expected: ['Parser returns null; classify fallback reason Classifier returned null; default qualified route'] }
  ],
  'ROUTE-intent-nonfinite': fields(['NaN', 'Infinity', 'negative', 'above-one'], field => ({ setup: `Default wire model-output parser receives invalid confidence ${field}; not injected callback bypass`, expected: ['Parser rejects invalid/nonfinite/out-of-range probability; default route with explicit null classification fallback', 'No clamp/coercion; existing JS injected callback has separately frozen legacy consumption behavior'] })),
  'JS-scalar-return': fields(['number', 'string', 'boolean', 'null'], field => ({ setup: `Direct actual factory callback mutates body then returns ${field}`, expected: ['Retain mutation; do not adopt scalar/null as body; real upstream sees mutated body'] })),
  'JS-chain-protected': fields(['model', 'stream', 'tools', 'tool_choice'], field => ({ setup: `Installed callback alters ${field} only`, expected: ['Compare exact JSON.stringify against original body; reject changed protected field and retain previous body; next hook continues'] })),
  'CLONE-date': [
    { id: 'valid', setup: 'Real guest API returns Date1700000000000', expected: ['Actual Date clone with same time, not string'] },
    { id: 'invalid', setup: 'Real guest API returns new Date(NaN)', expected: ['Actual invalid Date clone with NaN time, not null/empty object'] }
  ],
  'CLONE-numbers': fields(['negative-zero', 'NaN', 'Infinity', 'negative-Infinity'], field => ({ setup: `Real callback clone graph contains ${field}`, expected: ['Exact number tag/value preserved; Object.is for -0; wire JSON numbers separately tested'] })),
  'CLONE-uncloneable': fields(['function', 'symbol', 'WeakMap', 'WeakSet'], field => ({ setup: `Guest returns source rejected ${field}`, expected: ['Clone rejection distinct from thrown hook; source failure/fail-open position retained'] })),
  'BOUND-compressed-json': fields(['gzip', 'deflate', 'br'], field => ({ setup: `Owned upstream returns ${field} encoded handwritten vendor JSON`, expected: ['Pinned fetch-compatible decoding then exact vendor response validator; no double decode/Node business fallback', 'Capability qualification remains product requirement; no dependency added here'] })),
  'BOUND-compressed-sse': fields(['gzip', 'deflate', 'br'], field => ({ setup: `Owned upstream fragmented ${field} encoded SSE`, expected: ['Incremental decoded text/terminal/usage, same lifetime; invalid compressed body cannot retry'] }))
};
export function expand(items) {
  return items.flatMap(item => variants[item.id]?.map(variant => ({ ...item, familyId: item.id, id: item.id + '--' + variant.id, setup: variant.setup, expected: variant.expected })) ?? [item]);
}
