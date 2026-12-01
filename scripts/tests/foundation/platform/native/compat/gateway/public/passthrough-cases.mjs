import { cases, seams } from '../support/catalog.mjs';
export default cases('PASS', ['N1', 'B1', 'C1', 'F2', 'A1'], seams.wire, [
  ['opaque', 'Actual createGatewayApp configured upstreamBase with arbitrary binary/invalid JSON request', 'Forward opaque POST bytes; optional model extraction only; no routing/classifier/codec/masking policy imposed'],
  ['path-query', 'upstreamBase trailing slashes; default upstreamPath; incoming query with repeated escaped keys', 'Trim trailing base slash; append /claude/v1/messages and original search exactly; configurable incoming/upstream path honored'],
  ['headers', 'Incoming six whitelisted values plus host/cookie/forwarded/other headers', 'Only nonempty authorization,x-api-key,anthropic-version,anthropic-beta,content-type,accept forwarded; source fetch transport owns hop/host'],
  ['token', 'Explicit intakeToken with missing/wrong/exact x-gateway-token', 'Missing/wrong401 INTAKE_TOKEN_REQUIRED before transport/row; exact token accepted; absent configured token adds no gate'],
  ['browser', 'Truthy/nonempty Origin/Sec-Fetch-Site versus empty values/Sec-Fetch-Mode only', 'Browser403 CROSS_ORIGIN_REJECTED no row; source permitted requests continue; health unaffected'],
  ['health', 'Invalid/empty upstreamBase versus valid http(s) string; no network', 'health200 {ok:true,ready:false/true}; configured is source URL-prefix check, not model generation verification'],
  ['unconfigured', 'No upstreamBase; no gate failure', '503 NO_ROUTE_CONFIGURED, no decision or upstream contact'],
  ['redirect', 'Configured upstream redirects to second owned loopback endpoint', 'Preserve source default fetch redirect behavior, unlike routing manual-redirect502'],
  ['network-error', 'Configured injected transport throws synthetic Error', '502 UPSTREAM_UNREACHABLE; one row model/target/status0/error/latencyMs; no routing attempt expansion'],
  ['response-headers', 'Upstream response with content-type absent/present plus unsafe custom headers', 'Keep upstream status; only content-type or application/json fallback; no routing SSE header additions inferred'],
  ['row-flush', 'Response body natural EOF versus null body', 'Record at flush or immediately when null; target/model/status fields source-specific; unbounded memory'],
  ['row-cancel', 'Response body read throws or consumer cancels before flush', 'No invented routing record guard/499/504 row or pin; source flush is not called on failed/cancelled pipe'],
  ['lifetime', 'Slow configured response and client signal with source programmatic seam', 'Do not import routing120s/classifier/retry/affinity policy or new signal forwarding into passthrough'],
  ['not-found', 'Unknown path or method at programmatic passthrough app', '404 {error:{code:NOT_FOUND}} and no row']
], 'gateway-native-design-protocols.md');
