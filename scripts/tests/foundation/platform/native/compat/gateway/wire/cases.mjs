import { cases, seams } from '../support/catalog.mjs';
const protocols = ['claude', 'openai-chat', 'openai-response', 'gemini'];
const outgoing = {
  claude: ['POST /v1/messages', 'body.model=vendor-model; max_tokens retained; system/instructions and messages ordered', 'x-api-key=synthetic-secret; anthropic-version=2023-06-01'],
  'openai-chat': ['POST /v1/chat/completions', 'body.model=vendor-model; messages with system/user/assistant/tool roles ordered', 'authorization=Bearer synthetic-secret'],
  'openai-response': ['POST /v1/responses', 'body.model=vendor-model; instructions/input portable items and function_call_output correlation', 'authorization=Bearer synthetic-secret'],
  gemini: ['POST /v1beta/models/vendor-model:generateContent or :streamGenerateContent?alt=sse', 'No model or stream fields after standard Gemini forwarding; systemInstruction/contents/parts ordered', 'x-goog-api-key=synthetic-secret']
};
const incoming = {
  claude: ['message.content text equals "hello 🌍"', 'stop_reason is end_turn; input token count7, output token count3'],
  'openai-chat': ['choices[0].message.content equals "hello 🌍"', 'finish_reason is stop; prompt count7, completion count3'],
  'openai-response': ['output message content output_text equals "hello 🌍"', 'status is completed; input count7, output count3'],
  gemini: ['candidates[0].content.parts[0].text equals "hello 🌍"', 'finishReason is STOP; prompt count7, candidate count3']
};
const result = [];
for (const intake of protocols) for (const target of protocols) for (const mode of ['JSON', 'SSE']) {
  const diagonal = intake === target;
  for (const feature of ['text', 'tools', 'image', 'usage-stop']) {
    const specific = {
      text: [...incoming[intake], 'Leading instructions and Unicode survive; exact output order; no ordinary credential or body in decision'],
      tools: ['Independent tool id=call-handwritten-17/name=weather; arguments {city:"Oslo"}; matching tool result remains after call', 'Function schema required/name/strict rules preserved; tool stop reason exact per intake; no remapped correlation IDs'],
      image: ['Portable user PNG base64 plus HTTPS JPEG URL converted to target native image form', 'Media type/data/url and user position retained; no image promoted to instructions'],
      'usage-stop': ['Independently supplied input7/output3/cache-read2/cache-write1 retain per-wire supported usage fields', 'length versus tool/end stop reasons preserve meaning; no total-token or billing invention']
    }[feature];
    result.push(...cases(`WIRE-${intake}-${target}-${mode}`, ['N1', 'N2', 'A1'], seams.wire, [[feature, `Handwritten ${intake} ${feature} request; scripted ${target} ${mode} vendor response; exact target account`, [...outgoing[target], ...specific, mode === 'SSE' ? 'Text arrives before EOF; independent protocol terminal/usage validator; one-byte UTF8 fragmentation also exercised' : 'One complete JSON response; correct intake content-type/status', diagonal ? 'Native extensions retained; no cross-wire unsupported validation' : 'Portable conversion; do not copy upstream vendor envelope', 'One final route row, selected model/provider/account; source omission rules; only content-type plus SSE no-cache/x-accel-buffering headers']]]));
  }
}
result.push(...cases('WIRE-path', ['N1', 'B1'], seams.wire, [
  ['gemini-v1', 'POST /v1/models/x:generateContent and :streamGenerateContent', 'Both valid operation paths choose Gemini; operation sets streaming and strips body stream flag'],
  ['gemini-v1beta', 'Same operations under /v1beta/models/', 'Same protocol/operation semantics; no URL-based client identity guessing'],
  ['gemini-conflict', 'streamGenerateContent plus body.stream=false; generateContent plus true', '400 INVALID_PROTOCOL_REQUEST before upstream; exact Gemini INVALID_ARGUMENT envelope'],
  ['custom-path', 'Factory custom incomingPath=/custom and clientProtocol=openai-chat', 'Custom seam works; reserved four standard paths retain their path-selected protocols'],
  ['native-extensions', 'Native Responses opaque continuation/store features and Claude/Gemini unknown vendor fields', 'Native supported extensions retained; no accidental portable codec rejection'],
  ['headers', 'Upstream sends cookie/auth/location/custom headers plus content-type', 'Routing response only content-type; SSE adds cache-control:no-cache and x-accel-buffering:no; secrets never reflected'],
  ['methods', 'GET/PUT generation paths and unknown path', 'Exact source route miss/method behavior; no generation/classifier/row invented'],
  ['catalog', 'All four source model catalog aliases and item paths with explicit models/groups/auto', 'Claude/OpenAI catalog envelopes, fixed metadata, eligibility/credential filtering and item404; no generation request']
]));
for (const route of ['/v1/models', '/models', '/claude/v1/models', '/claude/models']) for (const operation of ['list', 'item']) result.push(...cases('CATALOG', ['N1', 'B1', 'N2'], seams.wire, [[`${route.slice(1).replaceAll('/', '-')}-${operation}`, `GET ${route}${operation === 'item' ? '/aios/model/Ready' : ''}; synthetic Ready, MissingKey, disabled and group models`, operation === 'list' ? ['Auto first then eligible explicit models/groups; no MissingKey/disabled choices', 'Each entry object/type model; created1767225600; owned_by aios; created_at2026-01-01T00:00:00Z; exact display_name', 'Claude source envelope data/has_more:false/first_id/last_id versus OpenAI object:list/data; no generation/classifier'] : ['Known item exact entry; unknown item404 error.code UNKNOWN_TARGET; no generation/classifier', 'Raw aios/ target path retained; other item ID decoded once']]]));
export default result;
