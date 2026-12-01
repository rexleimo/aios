import { cases, seams } from '../support/catalog.mjs';
const result = [];
for (const phase of ['intake-read', 'classifier', 'fetch-pending', 'first-sse-read', 'later-sse-read', 'downstream-write']) for (const cause of ['client-cancel', 'deadline']) result.push(...cases(`LIFE-${phase}`, ['C1', 'F2', 'A1'], seams.lifetime, [[cause, `Barrier blocks ${phase}; trigger ${cause} after lifetime started; release late result after terminal`, [cause === 'client-cancel' ? 'CLIENT_CANCELLED;499 before commitment' : 'GATEWAY_TIMEOUT;504 before commitment', 'After commitment retain HTTP status; source SSE error or disconnect; no successful terminal/pin/next attempt', 'Exactly one source-compatible decision at source boundary; close/retire local incoming/upstream/output owner and join', 'Late response disposed; no leaked read/write goroutine; do not await hostile remote cancel acknowledgement']]]));
result.push(...cases('LIFE', ['C1', 'F2'], seams.lifetime, [
  ['shared-budget', 'Default timeout absent; intake/classify/account/member stages consume fake monotonic120000ms', 'One120s deadline starts after browser trust gate and includes downstream; never reset per attempt'],
  ['classifier-budget', 'Remaining request time <15s and >15s in two scenarios', 'Classifier child min(15000ms,remaining); no generation budget reset'],
  ['pretrust', 'Browser trust rejects without reading body', 'No request timer/decision guard/upstream established'],
  ['first-read-no-retry', 'Successful first upstream SSE chunk, output not yet committed, later failure', 'First-read success already forbids retry; no mistaken write-commit-only replay rule'],
  ['commit-state', 'Headers obtained but no bytes written versus WriteHeader/first byte committed', 'Track actual output commitment separately; no status rewrite after write'],
  ['writer-failure', 'Owned slow loopback client stops reading then closes', 'Same deadline/cancel unblocks writer; one final record; all connection owners close; no per-write leaking goroutines'],
  ['uncooperative-reader', 'User-provided reader ignores cancel', 'Do not promise impossible preemption or spawn abandoned read goroutine; API requires cancellable owned reader'],
  ['hostile-cancel', 'Rejected upstream body cancel acknowledgement never resolves', 'Retire local ownership and continue only legal retry; do not drain/wait forever'],
  ['observer-sync', 'Arbitrary synchronous callback runs >250ms', 'No new full-hook timeout;250ms source load bound does not preempt arbitrary callback'],
  ['signal-int', 'Real OS SIGINT during active request blocked upstream', 'Stop accepts, active request not silently cancelled by signal context; waits source-compatible completion then normal exit0'],
  ['signal-term', 'Real OS SIGTERM during active request', 'Same ownership contract; platform-specific actual evidence required; cross-compile is NOT_RUN'],
  ['no-drain-timeout', 'Active owned request deliberately exceeds arbitrary short close interval', 'No invented global drain deadline; close wait ends only source-compatible active completion'],
  ['bind-conflict', 'Owned loopback listener already occupies requested port', 'Gateway start exit1; no listener/bridge leak; existing listener unaffected'],
  ['close-before-listen', 'Actual factory server.close before listen', 'Harmless resolved close; no fabricated address or owner'],
  ['concurrent-close', 'Two close calls during active request, then third after done', 'Same completion; idempotent join; no double-dispose/reject'],
  ['port-reuse', 'Listen on owned ephemeral port then natural close', 'address null/closed; bind same port successfully; no leaked listener'],
  ['natural-eof', 'Successful stream terminal then natural EOF and close', 'One success row, eligible pin publication only at EOF; all owners joined'],
  ['local-cancel-observation', 'Real Go-backed body/observer; source cancel callback synchronously sets flag and returns undefined; await reader.cancel()', 'On cancel promise resolution local callback already observed true and no affinity published; do not add a later tick or weaken frozen legacy affinity line160. Node24.16 baseline currently fails this original assertion; not Go RED'],
  ['protocol-fail', 'Terminal malformed/truncated or formatter/output throws', 'Error/broken stream; no success/pin; native empty-mask opaque exception remains'],
  ['platform', 'Repeat real signal/port/child scenarios Windows/Linux/Darwin', 'Evidence explicitly per actual host; unsupported signal operation classified infra, never simulated pass'],
  ['process-tree', 'Optional bridge/guest creates child capability under owned identity', 'Exact PID+executable/start identity; graceful stop then owned-only kill if needed; await close/join; no broad process-name kill']
]));
export default result;
