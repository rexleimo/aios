import { cases, seams } from '../support/catalog.mjs';
const result = [];
for (const status of [401, 402, 429]) result.push(...cases('RETRY', ['F1', 'N2'], seams.retry, [[`definitive-${status}`, `MemberA all ready accounts return definitive${status}; memberB succeeds`, [`Next account allowed then memberB only after every A outcome definitive401/402/429`, 'Dispose rejected body before next local attempt; exact account/attempt order; failoverCount1; final model/provider/accountB']]]));
for (const status of [408, 500, 502, 503]) result.push(...cases('RETRY', ['F1'], seams.retry, [[`account-${status}`, `Account1 returns${status}; account2 valid; another member available`, ['Another account allowed unpinned', 'No model-member replay; later authorization response cannot erase ambiguous/non-authoritative history']]]));
result.push(...cases('RETRY', ['F1', 'C1', 'A1'], seams.retry, [
  ['network', 'Before-response network failure then second account valid', 'Account retry allowed; responseObtained=false retained; no member switch'],
  ['mixed-401-500-401', 'Three accounts return401,500,401; memberB configured', 'Never contact B; exact ordered attempts and final source failure; no all-auth simplification'],
  ['mixed-network-429', 'Pre-response network then429; memberB available', 'No member switch; network ambiguity persists'],
  ['response-and-error', 'Transport yields response plus error/partially received body', 'Treat response-obtained/ambiguity explicitly; no pre-response network replay assumption'],
  ['redirect', 'Upstream302/307 with Location to another owned provider', 'Manual redirect rejected502 UPSTREAM_REDIRECT_REJECTED; no redirect follow/account/member switch'],
  ['body-failure', 'Success headers then nonstream body read failure', 'No account or member replay; source body error row; close body'],
  ['partial-json', 'Nonstream JSON prefix received then read error', 'No replay/partial success; exact error/status'],
  ['first-sse-failure', 'Response exists but first SSE read throws', 'No replay; response obtaining matters even before output commit'],
  ['mode-mismatch', 'stream=true response JSON or false response SSE', '502 INVALID_UPSTREAM_RESPONSE; no replay'],
  ['after-first-chunk', 'Successful first SSE read then error before client commit', 'No replay despite uncommitted client output'],
  ['after-commit', 'Client received bytes then upstream error', 'No retry/status rewrite; source stream error/disconnect only'],
  ['pin-account', 'Affinity pins accountA which rejects401; accountB valid', 'No alternate account or model; pin authority not retry hint'],
  ['pin-model', 'Pinned model member fails402/429', 'No member switch even definitive rejection'],
  ['opaque-concrete', 'Concrete opaque continuation with no known group pin', 'No failover; opaque continuation safety independently enforced'],
  ['cancel', 'Cancellation between failed account disposal and next attempt', 'No later attempt;499/programmatic or source disconnected behavior; one record'],
  ['deadline', 'Shared deadline expires during candidate/account chain', 'No reset/additional attempt;504; exact final contacted route'],
  ['fresh-body', 'Attempt1 translation mutates body/mapping, attempt2 different protocol/account', 'Original intake retained; independent fresh body/mask map/credential headers; no previous mutation carry'],
  ['final-row', 'Member switch and final non2xx with account history', 'One final model/account/source status row; failoverCount/attempts/fallback exact; no phantom attempted candidate'],
  ['non2xx', 'All four wire vendor errors at same and cross protocol', 'Preserve HTTP error status; source envelope/native rules; never success completion'],
  ['dispose', 'Rejected unbounded body with noncooperative remote cancel', 'Local abort/Close/detach before legal retry; never wait for drain or remote acknowledgement']
]));
export default result;
