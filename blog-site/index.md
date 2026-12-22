---
title: Blog Hub
description: "Stories, tutorials, and deep dives about AIOS — the local agent workflow layer that adds memory, collaboration, and verification to your coding CLIs."
---

# Blog

Stories, tutorials, and deep dives about making AI coding agents smarter, more reliable, and easier to work with.

AIOS is a local agent workflow layer — not a new coding agent, but a layer that makes your existing `codex`, `claude`, `gemini`, and `opencode` better with memory, teamwork, and self-diagnostics.

## Start Here

New to AIOS? These posts will get you oriented:

- [We Reproduced Google's Harness² With AIOS — Here's What Harness Engineering Is Worth](2026-10-harness2-jobbench-aios-measurement.md) — AIOS desk on the same scoreboard: bare 51.1 → AIOS 85.8 (+34.7pp), beating the paper's +4.5 and its recursive method measured on our track
- [The Story Behind AIOS](launch-post.md) — why it was built, and what problems it solves
- [CLI Comparison: Raw vs. AIOS](cli-comparison-post.md) — what changes when you add the layer
- [Automation Playbook](automation-playbook-post.md) — practical patterns for daily use
- [v4.0 Adaptive Workflow Policy](2026-07-v400-adaptive-workflow-policy.md) — how the route decision works
- [Which AI Agent Workflow Should You Choose?](2026-07-choose-agent-workflow.md) — a decision table with examples
- [From Raw CLI Commands to a Reliable Workflow](2026-07-raw-cli-to-reliable-workflow.md) — boundaries that make automation repeatable

## Latest Posts

- [v10.5.0: Memory Trust, Tiers, and Continuity](2026-12-v1050-memory-trust-continuity.md) — TrustClass boundaries, ingress sanitization, FTS5 and optional reranker recall, L0/L1/L2 budgets, cold-memory compaction, claim-once handoff, and post-compaction re-anchoring

- [v10.1.0: Subtracting Skills — What Sandbox Blind Benchmarks Showed After Trimming AIOS to a Single Entry](2026-12-subtraction-and-blind-benchmark.md) — Docker (`--network none`) and local Qwen4 measurements across `pi` and Claude Code: recovering 83.7%–94.7% overhead via `--entry-only` while respecting where bare runs stay fastest

- [v10.0.0: AIOS checks Rex acceptance before reporting success](2026-12-v1000-rex-acceptance.md)

- [v9.0.0: AIOS Moves Its Core Services to Go](2026-12-v900-native-runtime.md)

- [v8.2.0: AIOS Plugins Now Install from GitHub with One Command](2026-11-plugin-ecosystem.md) — install a community plugin into the current project, pin it to the resolved commit, skip repository build scripts, and submit a listing by PR

- [v6.7.0: One Command, Every Client — 'aios skill add' Gives Community Skills a Front Door](2026-10-v670-external-skills-get-a-front-door.md) — the best community skill lived in exactly one client's global skills directory while nine other clients couldn't see it; `aios skill add <source>` stages a local dir or git URL into a canonical external registry and distributes to every client's user-level skills root — idempotent, fail-closed selection, and a self-copy guard that kept the original `clone-website` untouched

- [v6.6.0: The Agent's Scratch Space Leaked Into Your Project List](2026-10-v660-scratch-space-leaked-into-your-project-list.md) — 41 sandbox directories (9.9 GB) grew inside the project parent because `mktemp -d` without `-p` writes to `cwd`; `AGENTS.md` now states the rule and `scripts/aios-tmp-gc.mjs` collects only on objective facts, failing closed on anything it cannot read

- [v6.5.0: OpenCode 2.x Plugin Contract, and the Config That Stopped Lying About Where AIOS Lives](2026-10-v650-opencode2-contract-config-stops-lying.md) — OpenCode 2.x reads only the `default` export, so AIOS plugins went silently dead; plugins now ship a 1.x/2.x dual export and self-heal on install, and `aios interception mcp-repair` re-points stale MCP paths at the stable runtime root

- [One Sentence In, One Product Out: A Small Model Burned 3.6 Billion Tokens a Month — AIOS Makes Software Development Something Anyone Can Do](2026-10-qwen-flash-aios-pi.md) — the only skill you need is describing what you want; a month of heavy daily use at 96% cache hits, the bare-model vs. wrapped-in-AIOS comparison, and the whole E-drive project list one-sentence requirements shipped
- [v6.4.0: A Control Plane That Stops Guessing — Ledgers Cannot Fork, Refusals Are Features, Gates Run Where They Claim](2026-10-v640-control-plane-stops-guessing.md) — plan ledgers cannot fork (A21–A23), the plan CLI refuses instead of substituting a read-only view (A19), declared checks run in CI (A20 + directory budget + affected tests), and the mattpocock v1.3 trio lands on both faces

- [v6.3.0: /grill Becomes a Real Command, the Interview Writes Itself Down, and Pi Picks Its Own MCP Carrier](2026-10-grill-with-docs.md) — the grilling command finally registers in seven clients, and the interview writes settled terms into CONTEXT.md and decisions into ADRs; pi 0.99+ picks its MCP carrier by version instead of stacking a warning

- [v6.1.0: Browser MCP Off by Default — One Install-Time Choice, Three Modes](2026-09-browser-mcp-default-off.md) — browser automation is no longer installed on every machine; pick none/playwright/bsk at install and switch anytime
- [v6.0.1: Engineering Standards Move to rex-harness — The Baseline Lives With Its Consumers](2026-09-v601-engineering-standards-rex.md) — the quality baseline now ships with the capability chain that consumes it
- [v6.0.0: Engineering Standards — AIOS Builds Software, Not Just Code](2026-09-v600-engineering-standards.md) — one quality baseline from the classic books, loaded by the router before code-producing providers, with a Definition of Done for every change
- [v5.20.0: Qoder Joins AIOS — Ten Clients, One Definition Block](2026-09-v520-qoder-client.md) — tenth first-class client, MCP in Qoder's real settings.json scopes, AGENTS.md context, headless team runs
- [Jev + AIOS Quickstart: Background Judgments With No Keywords](2026-09-jev-aios-quickstart.md) — set TYPESAFE_API_KEY, enable the judgment gate, then chat normally while Jev judges in the background
- [v6.2.0: Engineering Standards That Actually Trigger](2026-09-engineering-standards-trigger-chain.md) — the standards skill every client had on disk but nobody was told to read, a shared-reference projection lane, and a file-granularity baseline that gates completion
- [v5.19.2: Names Windows Can Hold](2026-09-v5192-names-windows-can-hold.md) — a candidate id used as a file name became an NTFS alternate data stream, so a promotion was lost while the importer reported zero errors
- [v5.19.1: A Declaration You Can Actually Reach](2026-09-v5191-declaration-you-can-reach.md) — the shell can declare a disposition, and the guard written for it found 82 test files that no gate has ever run
- [v5.19.0: Giving the Judgment Gate a Body](2026-09-v519-judgment-gate-surfaces.md) — the aios_judge tool that is absent while disabled, and a rex stage gate that can only hold
- [v5.18.0: TypeSafe Jev in AIOS — Off by Default, On Purpose](2026-09-v518-judgment-gate.md) — credential setup, why a docs MCP cannot judge, and an opt-in gate that fails closed
- [v5.16.0: ZCode Joins AIOS — with Real Subagents](2026-09-v516-zcode-client.md) — first-class client, agents plugin bridge, strict-schema MCP, Pi capability repair
- [v5.15.0: Pi Gains Real MCP Capability](2026-09-v515-pi-mcp-bridge.md) — codemap search, MCP bridge into Pi, paired doctor cleanup
- [v5.14.0: LoopX Control Plane + No-Orphan Process Trees](2026-09-v514-loopx-control-plane.md) — settled turns, paced unattended runs, no-orphan process trees
- [Pi coding agent is now a first-class AIOS client](2026-09-pi-client-aios.md) — skills, extension, and RPC inside Pi
- [v5.8.1: No More Frozen Agents — aios-shell Stall Fix and LLM-Judged Requirements Clarification](2026-08-v581-stall-fix-llm-judged-grilling.md)
- [v5.8.0: AIOS Learns Safely — Session Memory, Evidence Gates, and Governed Self-Evolution](2026-08-v580-governed-self-evolution.md)
- [v5.6.1: Plan-Driven Multi-Agent Dispatch — aios work Reads Your Plan](2026-08-v561-aios-work-plan-driven-dispatch.md)
- [v5.6.0: Parallel Multi-Agent Coding with One Command — aios work](2026-08-v560-aios-work-concurrent-dispatch.md)
- [Graph Engine Locally: AIOS Composes Loop Engineering Into a Verifiable Agent Graph](2026-08-10-aios-loop-graph-engineering.md)
- [v5.5.1: Evidence-Driven Agent Lifecycle Promotion](2026-08-v551-agent-lifecycle-promotion.md)
- [v5.5.0: Ask-First Requirements Alignment — Agents Stop Building the Wrong Thing](2026-08-v550-ask-first-requirements-alignment.md)
- [v5.4.4: Reliable Agent Smoke — Output-Contract Clients and Escalating Probe Timeouts](2026-08-v544-agent-smoke-reliability.md)
- [v5.4.3: CRG Decision Checkpoints, Worker Journal Rename, and Idempotent aios init](2026-08-v543-crg-decision-checkpoints.md)
- [v5.4.1: Why "aios update" Broke on Windows and How We Fixed Self-Updating](2026-08-v541-windows-self-update-safety.md)
- [Parallel Coding Agents Are Not Free: Git Worktrees Isolate Files, Not State](2026-08-parallel-coding-agents.md)
- [Agent Security Is a State Machine Problem: What the Codex Security Thread Missed](2026-08-ai-agent-security.md)
- [AI Coding Costs Are Out of Control — Cursor Hid the Numbers, Amazon Blew $1.8M, and What a Local Layer Changes](2026-08-ai-coding-cost-crisis.md)
- [v5.4.0: Workflow Iteration v2.1 — Activation Safety, Typed Evidence Contracts, and Full Skill Audit](2026-08-v540-workflow-iteration-v21.md)
- [v4.0 Adaptive Workflow Policy: How AIOS Chooses the Right Amount of Process](2026-07-v400-adaptive-workflow-policy.md)
- [Which AI Agent Workflow Should You Choose?](2026-07-choose-agent-workflow.md)
- [From Raw CLI Commands to a Reliable AI Agent Workflow](2026-07-raw-cli-to-reliable-workflow.md)
- [v3.6.0: A Safer Token Intelligence Workflow with Headroom and Ponytail](2026-07-headroom-token-intelligence.md)
- [v3.2.0: Harness 可靠性与技能生命周期升级](2026-07-v320-harness-reliability-upgrade.md)
- [Grok Build Is Now a First-Class AIOS Client](2026-07-grok-build-aios-client.md)
- [Hermes Agent Is Now a First-Class AIOS Client](2026-06-hermes-agent-aios-client.md)
- [v2.0.2: Safer Skill Health Records and Cleaner Crush Config](2026-06-v202-ecc-uplift.md)
- [Agent Governance: Make Team Runs Prove Themselves Before Going Live](2026-06-agent-governance.md)
- [v1.52.0: Deterministic Shell Output Compression via MCP](2026-06-v152-aios-shell-mcp.md)
- [v1.50.1: All-Client Token Compression Compliance](2026-06-v1501-token-compression-compliance.md)
- [v1.50.0: Unified AIOS Search Across Memory, Docs, Plans, and Code](2026-06-v150-unified-aios-search.md)
- [Codemap: Give Your AI Agent a Map of Your Codebase](2026-05-codemap-crg.md)
- [ContextDB Token Compression: Fit More Memory In Less Space](2026-05-token-compression.md)
- [Model Router: The Right Model for Every Task](2026-05-model-router.md)
- [aios memo GUI: See Your Agent's Memory](2026-05-aios-memo-gui.md)
- [Solo Harness: Let One Agent Work Overnight](2026-04-solo-harness.md)
- [debug-hub: When Agents Debug Themselves](2026-05-debug-hub-mcp.md)
- [Browser MCP Upgrades: Smarter Page Reading](2026-04-browser-mcp-weak-model-upgrade.md)
- [Advanced Design Skills: From Vague Prompts to Production UI](advanced-design-skills-page-building.md)
- [AIOS TUI Refactor: A Better Terminal Experience](2026-04-rexcli-ink-tui-refactor.md)
- [Windows CLI Startup Stability Update](windows-cli-startup-stability.md)

## Deep Dives

- [AIOS RL Training System: Teaching Agents to Learn](rl-training-system.md)
- [ContextDB Search: Finding Needles in Your History](contextdb-fts-bm25-search.md)
- [Orchestrate Live: Running Subagents in Production](orchestrate-live.md)

## FAQ

### Where should I start?
Read [The Story Behind AIOS](launch-post.md) first, then try the [Quick Start](https://cli.rexai.top/getting-started/) guide.

### I care about memory and context management
Start with [Token Compression](2026-05-token-compression.md), then read [ContextDB Search](contextdb-fts-bm25-search.md).

### I want to run agents overnight
Read [Solo Harness](2026-04-solo-harness.md), then check the [Solo Harness docs](https://cli.rexai.top/solo-harness/).

### I want agents to debug themselves
Read [debug-hub](2026-05-debug-hub-mcp.md), then check the [debug-hub docs](https://cli.rexai.top/debug-hub/).

### Is AIOS a new coding agent?
No. It wraps around `codex`, `claude`, `gemini`, `opencode`, `hermes`, and `grok` (Grok Build) to add memory, teamwork, and self-diagnostics — without changing how you work.
