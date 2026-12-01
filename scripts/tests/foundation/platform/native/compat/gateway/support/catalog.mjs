export function cases(prefix, acceptance, seam, tuples, source = 'gateway-native-design-protocols.md') {
  return tuples.map(([id, setup, expected]) => ({ id: `${prefix}-${id}`, acceptance, seam, setup, expected: Array.isArray(expected) ? expected : [expected], authority: `file:.aios/planning/go-native/${source}`, oracle: 'Handwritten expected observations; source differential supplementary', productExecution: 'REQUIRED_NOT_RUN' }));
}
export const seams = Object.freeze({
  public: 'Actual ROOT native CLI; owned synthetic cwd/env/stdin; observed stdout/stderr/status/listener/files',
  wire: 'Actual Go New/Handle + actual Go-backed legacy factory fetch/request + owned loopback Foreground; recorder Exchange only transports bytes',
  routing: 'Actual Go factory/public SDK with immutable synthetic Snapshot/Env; typed Clock/Classifier/Exchange; observe request and final row',
  boundaries: 'Actual Go protocol/mask readers through Handle/SDK; incremental synthetic vendor bytes; count state at source boundary',
  lifetime: 'Actual Go Handle/Foreground and real legacy fetch/classifier AbortSignals; owned barrier reader/writer; join trace',
  retry: 'Actual Go coordinator through Handle; scripted status/body transport, account/provider recording, no mocked router',
  compatibility: 'Actual existing proxy.mjs/app.mjs/serve.mjs exports against future Go SDK bridge; injected real JS closures; runtime business-import sentinel'
});
