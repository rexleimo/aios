import { cases, seams } from '../support/catalog.mjs';
export default cases('PUB', ['N1', 'B1', 'F2', 'A1'], seams.public, [
  ['dry-run-json', 'Actual cli model-router gateway --dry-run --json in owned empty cwd; no registry required', ['exit1; stdout JSON exactly {exitCode:1,ok:false,dryRun:true,error:"unsupported_dry_run",message:"--dry-run is supported only for connect; no action was taken."}', 'No listener, provider call, registry write or Node business child']],
  ['help', 'Public model-router gateway --help', 'Source public help contract; no listener/registry/model request; no new strict unknown-option gate'],
  ['unknown-option', 'Public parser accepts unrelated unknown option alongside gateway dry-run', 'Still source unsupported_dry_run response; unknown flag does not become new rejection'],
  ['default', 'Synthetic installation registry + valid no-auth loopback provider; foreground default mode', '127.0.0.1 routing listener; port8686 when source Number(port) is falsy; no Node child'],
  ['state-precedence', 'Separate explicit --state-dir, AIOS_GATEWAY_STATE_DIR and synthetic home', 'Explicit flag wins, then env, then home/.aios/gateway; only selected decisions.jsonl changes'],
  ['port-zero', 'CLI --port 0 versus programmatic server port0', 'CLI source fallback8686; programmatic chooses actual ephemeral port; never assume equivalence'],
  ['root-split', 'Distinct synthetic install root/workspace with divergent registry and plugin context', 'Registry from install memory/specs; workspace remains plugin/client context; no CWD registry substitution'],
  ['seed-enoent', 'Canonical registry absent; install seed present', 'Read actual installed gateway seed; seeded snapshot; neither file created/normalized'],
  ['seed-no-eacces', 'Canonical registry inaccessible or invalid JSON, valid seed exists', 'Do not fall back on permission/parse error; report failure; no config write'],
  ['snapshot', 'Change synthetic registry/env after listener creation', 'Current listener/caches retain startup snapshot; new factory sees new values; no implicit reload'],
  ['unbound-flags', 'CLI --client/--role generic flags with synthetic defaults', 'Do not silently bind these as foreground factory defaults; explicit factory options independently work'],
  ['no-auto-hooks', 'Install synthetic plugin manifest where real adapter assembly exists but old import absent', 'Default CLI does not activate hooks or onUsage sources; no silent assembly repair'],
  ['no-node', 'Executable has no usable node in isolated PATH; valid synthetic native registry', 'No-hook native foreground serves health and all wire requests; no AIOS Node business fallback'],
  ['native-unavailable', 'Public installation launcher cannot find/launch admitted native capability', 'Honest explicit failure; do not run Node route/codec as successful native fallback'],
  ['passthrough-cli', 'Explicit --passthrough with current CLI options, no upstreamBase forwarded', 'health200 ready:false; generation503; do not infer provider; not default gateway acceptance'],
  ['external-rex', 'Native foreground synthetic generation without Rex server/CLI available', 'Go gateway still operates; Rex owns no listener, route, credentials or retry state']
], 'gateway-native-design-api.md');
