# Lifecycle Init composition and qualification contract

`Service.Run` owns Init sequencing: kernel preparation/reconciliation, explicit
agent selection versus detection, workspace metadata and skill index, warning-only
identity and Care session initialization, fatal compression phase, deduplicated
instruction markers and hooks, then warning-only migration/global skills/Pi/ZCode
and Rex projections. Main Surfaces owns parser/default wiring.

`NewCanonicalMemory` delegates to the admitted ContextDB and Memo implementations.
It does not implement another Store, skill scanner, manifest or workspace registry.
The original Init calls workspace metadata and skill-index helpers; runtime layout
and `manifest.json` belong to `contextdb.Store.Ensure`, which this sequence does not
invent. Canonical stores retain legacy state-root precedence.

`Request.All` is separate from normalized `Options.Client == "all"`. Preserve raw
`--agent`, `--all`, `--yes-compression-tools`, `--yes-headroom-mcp`, and
`--pi-compat-self-heal` through the main parser. `--yes` enables both consent flags.

Hooks own actual list/schema migration and settings persistence. `hooks.Runtime`
must resolve implemented save-guard/rewrite/offload invocations and authenticated
native runtime identity. Settings writes occur only after artifact authentication.
Legacy Node command strings appear solely in frozen original-oracle tests. No
production hook command is fabricated when its native operation is unavailable.

Missing required composition returns `MissingOwner`/`Incomplete`; it never emits
`Done`. Optional real-owner errors remain warnings, as in the original sequence.
Native RTK/Caveman/Headroom compression is default-bound. Its terminal consent and
Headroom MCP registration require actual owning ports when those paths execute.
Identity, Browser default composition and Pi/ZCode remain explicit gaps. Test fault
probes do not qualify those missing implementations.

Decision: retain orchestration here and persistence/rendering with canonical
owners. Rejected: Node AIOS fallback, copied Memo Store, duplicate registry writes,
and settings targeting unimplemented commands. This keeps missing capabilities
visible while allowing real admitted APIs to compose without alternate owners.
