import { cases, seams } from '../support/catalog.mjs';
const result = cases('BOUND', ['B1', 'B2', 'N1', 'A1'], seams.boundaries, [
  ['trust-origin', 'Nonempty Origin including literal null on generation and catalog', '403; zero upstream/classifier and zero decision row; health remains200'],
  ['trust-fetch-site', 'Nonempty Sec-Fetch-Site without Origin', '403 generation/catalog before lifetime/record guard'],
  ['trust-empty', 'Empty Origin/Sec-Fetch-Site values; Sec-Fetch-Mode alone', 'Do not introduce presence-only/browser-mode gate; route normally'],
  ['no-token-gate', 'Default routing request without x-gateway-token', 'No new token admission requirement; passthrough optional token remains distinct'],
  ['identity-conflict', 'Client prefix and normalized x-aios-client/x-gateway-client disagree', '400 identity conflict before classify/transport; no fallback to other client'],
  ['identity-unknown', 'Unknown explicit x-aios-client versus legacy x-gateway-client', 'Modern identity early400; legacy skips that early whitelist and reaches source route qualification'],
  ['identity-malformed', 'Malformed/unknown /clients/<id>, duplicated prefix', 'Strip once only; exact route/identity failure, no second prefix decoding'],
  ['selector-agreement', 'Body plus x-gateway-target/x-aios-target plus Gemini path specify different targets', '400 TARGET_SELECTOR_CONFLICT before hook classification/upstream; no precedence silently discards disagreement'],
  ['selector-once', 'Canonical encoded id slash/%/%25 and already double-encoded component', 'Decode exactly once; canonical encodeURIComponent spelling; no QueryEscape plus-space substitution'],
  ['selector-case', 'Distinct registered Foo/foo; mixed-case percent escapes and reserved forms', 'Case-sensitive ID identity; reject unknown reserved selector; no implicit concrete alias selection'],
  ['selector-unicode', 'Invalid percent UTF8, isolated surrogate, noncanonical encoded component', 'Reject at grammar boundary; do not replacement-decode into another model'],
  ['gemini-segments', 'Upstream namespace contains slash, empty/dot/dotdot segment', 'Encode each valid segment; reject forbidden segments before I/O'],
  ['headers-control', 'Custom header value CR/LF/NUL/nonASCII control; duplicate normalized name', 'Provider config rejection; no HTTP smuggling, key/header emission or new fallback'],
  ['headers-forbidden', 'Hop-by-hop/cookie/origin/forwarded/encoding custom names', 'Exact source forbidden-header policy; unrelated header validation not skipped'],
  ['headers-protocol', 'Provider contains valid but protocol-incompatible auth header', 'Filter incompatible generated/custom auth per source; authMode:none never restores credentials'],
  ['json-intake', 'Truncated JSON or array/null top-level body', '400 INVALID_REQUEST_BODY; one row status400/error INVALID_REQUEST_BODY; zero provider/classifier'],
  ['json-stream', 'Valid object with stream null/string/number', '400 INVALID_PROTOCOL_REQUEST, message stream must be a boolean; zero provider/classifier; one row'],
  ['json-conversation', 'Claude/Chat messages absent/empty; Responses input absent without previous_response_id/conversation', '400 INVALID_PROTOCOL_REQUEST, message A conversation input is required for this protocol; zero provider/classifier'],
  ['decode-replace', 'Invalid UTF8/BOM in ordinary intake and nonstream response', 'Replacement/TextDecoder BOM behavior preserved; not blanket fatal or Buffer equivalence'],
  ['decode-fatal', 'Invalid UTF8 spanning chunks in cross-wire SSE/nonempty unmask SSE', 'Fail stream with source error; no replacement success terminal or pin'],
  ['decode-opaque', 'Native SSE empty mask map containing arbitrary invalid UTF8 and unknown frames', 'Byte-for-byte untouched; no new lifecycle/terminal validation'],
  ['sse-lines', 'One-byte fragments with CR/LF/CRLF, comments, multiline data and EOF final frame', 'Source parser framing/delimiter accounting; text stays incremental; no duplicated/lost frame'],
  ['sse-chat-tool', 'Chat id/name/argument fragments, metadata delayed until finish_reason', 'Correct concatenation/correlation; no invented completion; preserve source metadata wait'],
  ['sse-gemini-tool', 'Gemini argument fragments resolve object versus incomplete argument JSON', 'Complete object required; incomplete allowed only source length stop and never target Gemini'],
  ['sse-snapshot', 'Responses terminal snapshot contradicts prior emitted text/tool/usage', 'MALFORMED_PROTOCOL_STREAM or exact source snapshot error; no successful terminal/pin'],
  ['sse-truncated', 'Each upstream protocol EOF without required terminal', 'TRUNCATED_PROTOCOL_STREAM; SSE error/broken stream; no manufactured done'],
  ['sse-upstream-error', 'Vendor error event or source reader throws after earlier text', 'Error translated to intake or transport broken; preserve already committed status; row exactly once'],
  ['unmask-framing', 'Nonempty map with unknown SSE fields/comments/raw delimiters', 'Only data replacements change; raw framing/unknown fields preserved; unmask is not terminal validator'],
  ['json-order', 'Numeric index keys, insertion order, duplicate keys, -0, large integer, finite exponent', 'Independent JSON.stringify order/double spelling; no Go map/order/raw-token shortcut'],
  ['utf16', 'Astral pairs plus isolated high/low surrogate in values/keys', 'JS UTF16/UTF8 replacement and quote semantics; no rune-based equality/sort substitution'],
  ['mask-values', 'Repeated secret in values and object keys, overlapping detector categories', 'Only string values masked with exact detector/order/dedup/slice; keys unchanged; stable SHA256 first8hex placeholder'],
  ['mask-attempt', 'Two attempts with translation-added mapping and callback mutation', 'Fresh store each attempt from original intake; no opportunistic native second mask; classifier sees masked text'],
  ['no-body-cap', 'Ordinary input and native nonstream response larger than8MiB and one line larger than64KiB', 'Source unbounded materialization succeeds; no process/scanner/body quota invented'],
  ['error-envelopes', 'Cross-wire upstream non2xx with message longer than500 UTF16 units', 'Keep HTTP status; source500-character message slice; Claude/Chat/Responses/Gemini exact error envelope; never success-shaped'],
  ['native-errors', 'Same-wire vendor non2xx with unknown fields', 'Native body retained through ordinary text/unmask semantics; no cross-wire success conversion'],
  ['compressed-json', 'Owned loopback gzip/deflate/br encoded vendor JSON under pinned Node24.16 transport fixtures', 'Decoded vendor body reaches codec; response exposes only routing allowed headers; no raw compressed JSON or double decompression'],
  ['compressed-sse', 'Fragmented compressed vendor SSE under gzip/deflate/br', 'Decoded incremental text, deadline and source read-failure behavior; platform transport capability must be qualified, no JS decoding fallback'],
  ['compression-error', 'Bad compressed data after response headers', 'Body-read failure, no account/member retry; no success terminal/pin'],
  ['proxy-default', 'Owned direct loopback upstream and HTTP_PROXY/HTTPS_PROXY pointing at owned refusal endpoint; no Node env-proxy opt-in', 'Match pinned default source fetch transport behavior; do not silently inherit Go ProxyFromEnvironment as new routing authority']
]);
for (const client of ['claude', 'codex', 'pi', 'opencode', 'zcode', 'qoder', 'gemini', 'hermes', 'grok', 'workbuddy']) result.push(...cases('CLIENT', ['N1', 'B1'], seams.wire, [[client, `Generation/catalog under /clients/${client}; matching modern/legacy headers`, `Strip prefix once; exact ${client} identity in qualification/decision; standard protocol still selected by path`]]));
const limits = [
  ['intake-depth', 100, 'JSON nesting depth', 'deepest source traversal boundary', '400 INVALID_PROTOCOL_REQUEST; no masking recursion overflow'],
  ['codec-frame', 1048576, 'UTF8 encoded bytes with conservative two delimiter bytes per parsed line', 'cross-wire parser size+partialSize', 'STREAM_LIMIT_EXCEEDED'],
  ['codec-state', 16777216, 'source retained snapshot UTF8 bytes', 'source state update before next emission', 'STREAM_LIMIT_EXCEEDED'],
  ['codec-items', 4096, 'content/tool/item entries at each source insertion boundary', 'distinct source maps, not total frames', 'STREAM_LIMIT_EXCEEDED'],
  ['mask-frame', 1048576, 'actual preserved frame bytes', 'nonempty-map unmask parser', 'STREAM_LIMIT_EXCEEDED'],
  ['mask-channels', 4096, 'live unmask channels', 'source channel insertion; retired channels are distinct', 'STREAM_LIMIT_EXCEEDED'],
  ['mask-depth', 100, 'tool argument nesting', 'source stack boundary', 'STREAM_LIMIT_EXCEEDED'],
  ['placeholder', 128, 'UTF16 units', 'mapping admission', 'STREAM_LIMIT_EXCEEDED'],
  ['channel-template', 4096, 'JSON.stringify([key,data,event]) UTF16 units', 'template admission', 'STREAM_LIMIT_EXCEEDED'],
  ['target-id', 512, 'UTF16 units', 'canonical target grammar', '400 INVALID_TARGET'],
  ['affinity-id', 512, 'UTF16 units', 'metadata observer ID admission', 'No invalid pin publication; not blanket HTTP rejection'],
  ['affinity-tools', 256, 'published tool IDs', 'per-protocol metadata observer', 'Chat new index257 fails observer/no pin; Claude/Gemini collect first256 and Responses snapshot slices first256, not blanket overflow error'],
  ['affinity-frame', 65536, 'source for-of Unicode iteration characters; not bytes/UTF16 units', 'bounded observer frame', 'Observer overflow stops publication; not universal codec limit'],
  ['intent-prompt', 4000, 'UTF16 units', 'classifier prompt slice', 'Classifier slice only; do not reject/truncate generation input']
];
for (const [name, maximum, unit, boundary, failure] of limits) for (const delta of [-1, 0, 1]) {
  const exceptional = name === 'intent-prompt' ? (delta > 0 ? 'Slice to4000 UTF16 units; generation body unchanged' : 'Classifier prompt unchanged')
    : name === 'affinity-tools' && delta > 0 ? failure
      : delta > 0 ? failure : 'Accepted at exact declared counter; preserve valid stream/output/publication';
  result.push(...cases(`LIMIT-${name}`, ['B2', 'N2'], seams.boundaries, [[delta === -1 ? 'below' : delta === 0 ? 'at' : 'above', `Construct ${maximum + delta} ${unit}; ${boundary}; depth(root)=0 for intake, container stack count for mask, observer counts non-CR/LF Unicode iteration characters; repeat with astral/multibyte content`, [exceptional, 'First4096 entries/channels accepted; insertion4097 rejected where applicable; no tolerance widening or blanket byte/rune conversion']]]));
}
for (const [name, input, expected] of [
  ['response-state', 'store:true, previous_response_id, conversation, reasoning, background, include, truncation, service tiers', 'Cross-wire400 UNSUPPORTED_PROTOCOL_FEATURE; native Responses remains native'],
  ['thinking', 'Claude thinking/signatures or vendor reasoning metadata', 'Reject nonportable content rather than silently discarding'],
  ['citations', 'Grounding/citation/annotation metadata', 'Cross-wire explicit unsupported error; native metadata retained'],
  ['built-in-tools', 'Vendor web/file/stateful tool instead of function', 'Cross-wire unsupported; no fake function conversion'],
  ['tool-errors', 'Unsupported tool-result error/media block', 'Cross-wire unsupported; preserve function-result ordering for supported blocks'],
  ['strict-schema', 'Target cannot represent strict/schema/tool-name/parallel-tool restriction', 'Explicit unsupported error, not schema relaxation'],
  ['structured-output', 'Unrepresentable response_format/schema output', 'Explicit unsupported error before model call'],
  ['logprobs', 'Nonempty logprobs/logit_bias or unrepresentable nonzero penalties', 'Reject; allowed absence/null/default exceptions preserved'],
  ['multi-choice', 'Multiple choices/candidates requested/returned', 'Reject unrepresentable multiplicity; never silently first-only'],
  ['sampling', 'Unsupported stop count/temperature/sampling constraint', 'Exact source unsupported constraint; no clipping'],
  ['mid-system', 'Instruction appears after conversation started', 'No hoisting; explicit cross-wire unsupported error'],
  ['instruction-image', 'Image in system/developer instruction or assistant media', 'Reject outside supported user-only portable subset'],
  ['unknown-metadata', 'Unknown nonempty portable source field versus absent/null/default', 'Allowlist rejects unsupported nonempty; do not blanket reject source default exceptions'],
  ['image-valid', 'PNG/JPEG/GIF/WebP valid base64 or permitted HTTP(S) URL', 'Supported user conversion retains media; target-specific detail rules exact'],
  ['image-invalid', 'Bad base64, unsupported image media type, ftp/file/userinfo URL', 'Concrete variants below fix exact400 INVALID_PROTOCOL_REQUEST versus UNSUPPORTED_PROTOCOL_FEATURE; no remote image fetch'],
  ['image-bytes', 'Supported PNG media type and syntactically valid base64 whose bytes are not a decoded PNG', 'Source validates declared media/base64 syntax, not image signature; do not introduce an image-decoder content gate'],
  ['gif-gemini', 'GIF image targeting Gemini cross-wire', 'Explicit unsupported; other target image allowances unchanged']
]) result.push(...cases('FEATURE', ['B2', 'N1'], seams.boundaries, [[name, input, expected]]));
export default result;
