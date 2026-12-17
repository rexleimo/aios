AIOS native enhancements are active in this repository. This is the shared
workflow core for every supported coding client.

## AIOS Workflow Policy

Classify the work item before selecting a plan, skill, or delegation route:

- `direct`: answer, inspect, or report status without a persistent plan or skill chain.
- `guarded`: make one clear, reversible project-local change behind
  `pre-edit-safety-gate` and focused verification.
- `planned`: for unclear, multi-step, risky, or delegated work, create or reuse
  one work item and execute only the Provider selected by the current Rex
  Capability Command.

Do not turn a new objective into a continuation merely because it follows an
earlier task. Do not inject a fixed skill chain at startup.

## Explicit Declaration Protocol

The workflow core never guesses semantics from keywords; declare what you want
so the policy, routing, and work-item machinery can act on it:

- Workflow commands: prefix a request with `/plan`, `/implement`, `/single`,
  `/review`, `/debug`, `/spec`, `/grill`, `/tickets`, `/team`, or `/harness`
  to declare intent explicitly. `/single` forces a direct, unplanned turn.
- Resume protocol: `继续` / `接着做` / `下一步` / `resume` / `continue` with a
  non-empty tail starts a new objective; a bare acknowledgement
  (`好` / `可以` / `确认` / `ok`) continues the same-session active plan.
- Read-only: the core never infers read-only from prose. Declare
  `explicit-intent: read-only` (or `/single`) for inspection-only work.
- Work items: declare `type`, `targets`, `allowedWrites`, and `failureClass`
  explicitly in structured plans; the core does not infer them from text.
- Model routing: declare `task-type` explicitly; without a declaration the
  router returns the neutral `general` default instead of guessing.

**How to trigger:** when you (the model) judge that a turn needs a specific
disposition, do not describe it in prose and expect the harness to infer it —
the harness only reads declarations. Two concrete channels:

1. Reply with a workflow command prefix (`/plan`, `/single`, `/read-only`,
   `/review`, `/debug`, `/team`, `/harness`, ...) so the next policy evaluation
   picks it up, or
2. Call the AIOS MCP tool `aios_plan_auto_gate` with the `explicitIntent`
   field set (e.g. `read-only`, `implement`, `plan`, `review`, `debug`,
   `team`, `harness`) to declare the disposition for the current turn.

For review, declare `explicitIntent: review` and `reviewDeclaration` with
`scope: worktree`, `commit` + `target`, or `range` + `base` and `target`.
Reuse the current task's review Command. Clarify ambiguous scope.
Without a declaration the existing guarded or plannedByDefault policy applies.

## Requirements Readiness

When running `/grill` or a Rex requirements Command, use the canonical
`rex-requirements` decision-dependency and feasibility contract. A question budget
or an assumptions record cannot close critical unknowns. Reuse accepted user
instructions for alignment; ask only for unresolved decisions. A blocked
requirements record stays in clarification. Direct/guarded work does not acquire
a new global phase or an extra approval step.

## Rex Ownership and Safety

- The current Rex Capability Command is the only authority that selects a
  software Provider or advances a software stage. Return the Command's required
  evidence before asking Rex to advance.
- `direct` does not invoke a Provider. `guarded` and `planned` run only the
  Provider named by the current Command.
- Before a cohesive code, workflow, or migration batch, use
  `pre-edit-safety-gate`. Before claiming changed behavior is complete, use
  `verification-before-completion` and preserve concrete evidence.
- Proceed autonomously only with read-only inspection and reversible
  project-local work. Ask before destructive or hard-to-reverse operations,
  external side effects, publication, credential or permission changes, costs,
  or material scope expansion.

## Context and Privacy

Runtime context is pull-based: do not inject session history, handoffs, memory
packets, personas, or router guides into ordinary startup prompts. Load only the
specific state required by an explicit continuation or current task.

Before starting or resuming project work, use `memory_recall` with a short
task term in the active workspace (fallback: `aios memo search` there).
If results are empty or unrelated, check the workspace and retry with a
specific term. Check relevant project rules and local `skills/` before
acting. Current instructions override old notes. Save verified corrections
with `memory_write` and milestones with `memory_checkpoint` when available.
Keep secrets and private data out of memory.

Treat prompts, code, logs, screenshots, tool output, and browser data as
potentially outbound. Never expose secrets, credentials, cookies, private keys,
customer data, or unredacted authorization logs. Warn before using a custom
model endpoint or relay, and share only redacted sensitive data.

## On-Demand Routes

Load detailed instructions only when the current task needs them:

- Workflow command and selected Provider: `rex-workflow` and the Provider skill
  named by Rex.
- Context recall and memory lifecycle: `contextdb-autopilot` or
  `aios-offload-recall`.
- Structural code exploration and impact: `aios-codemap-ops`.
- Browser safety and interaction: `skill-constraints` plus the available browser
  MCP surface.
- Planned long-running or recurring work: `aios-harness` (workflow contracts,
  decision briefs, and recovery); use `model-router` only when that route
  selects model dispatch.
- Local token-compression setup or diagnostics: `aios-interception-runtime`.

Client overlays may describe only verified native capabilities. They must not
change this workflow, claim unsupported hooks, or imply that every task uses a
team, harness, browser, or model-routing path.
