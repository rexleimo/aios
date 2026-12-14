---
title: "v10.1.0: Subtracting Skills — What Sandbox Blind Benchmarks Showed After Trimming AIOS to a Single Entry"
description: "Measured in Docker (--network none) and local Qwen4 across pi and Claude Code: how 17–37 injected skills stall local runs, how --entry-only recovers 83.7%–94.7% prompt budget, and where bare runs still win."
date: 2026-12-14
tags: ["AIOS", "v10.1.0", "Rex", "Benchmark", "Context", "Subtraction"]
---

# Subtracting Skills: What Sandbox Blind Benchmarks Showed After Trimming AIOS to a Single Entry

As coding models get stronger, heavy scaffolding starts to work against them. Bloated skill injections and multi-file checklists burn context windows, stall tool loops, and turn simple fixes into timeouts. Instead of piling on more guardrails, AIOS shifted to aggressive subtraction. This post documents what changed and what sandbox blind benchmarks actually measured.

## The Core Problem: More Skills, Less Progress

Running `Qwen4-35B-A3B-Q4` at `max_context = 2048` inside an isolated Docker container (`node:24-bookworm`, `--network none`) exposes context bloat immediately. Injecting the full 17 Rex skills plus the original 122-line `pre-edit-safety-gate` consumed **10,144 system characters** — crossing the 2,048-token ceiling (`HTTP 400`) before the model could write a single line.

We shipped five concrete subtraction and precision changes:

### 1. Default Global Skills & Safety Gate Trimmed

| Metric | Before | After |
|--------|--------|-------|
| Default global skills | 11 | **3** |
| `pre-edit-safety-gate` | 122 lines (6,724 chars) | **27 lines (2,313 chars)** |
| Competitor watchlist | Addition-heavy | **Locked to subtraction-only** |

### 2. Native Single-Entry Rex Projection (`--entry-only`)

```bash
node scripts/install-rex-client-projections.mjs --entry-only
```

`rex-harness` now natively supports `full`, `entry-only`, and `auto` projection modes via `projectionMode` inside `.rex-projection.json` (fixing an `invalid-marker` conflict caught during a submodule boundary audit). Discovery frontmatter overhead dropped sharply:

| Metric | Full (17 skills) | Entry-only (1 skill: `rex-workflow`) | Reduction |
|--------|------------------|--------------------------------------|-----------|
| Discovery frontmatter chars | 2,974 | 157 | **94.7%** |
| Total `SKILL.md` chars | 39,450 | 3,517 | **91.1%** |
| Conflicts on repeated `auto` updates | 0 | **0** | Entry-only preserved |

### 3. Solo Harness Pause / Resume

```bash
aios harness pause
```

Preserves the active `worktree` across interruptions so long-running tasks resume without losing state.

### 4. Small-Context Worker Slicing Runner

```bash
aios model-router worker --prompt "..."
```

Probes the endpoint `max_context` and runs bounded sequential slices so small-window local models avoid single-shot overflow.

### 5. Silent Context Judgment Gates (Off by Default)

Zero network calls when disabled:

- **`aios memo add` worthiness gate**: deterministic precheck drops empty, short (`< 12` chars), and normalized duplicate items locally (`0` network calls); `--no-gate` bypasses it explicitly.
- **`aios judgment select-skills`**: batched skill relevance scoring with fail-open fallback so upstream errors never block a run.

---

## Experiment 1: Docker + Local Qwen4 at `max_context = 2048`

Environment: `node:24-bookworm`, `--network none`, local `Qwen4-35B-A3B-Q4` (`--parallel 1`). Tasks: Task 1 (single-file bug fix, 4 unit tests) and Task 2 (multi-file feature across 2 modules, 3 unit tests).

| Group | System Chars | Task 1 (4 tests) | Task 2 (3 tests) | Notes |
|-------|-------------|------------------|------------------|-------|
| **A (No AIOS)** | ~89–102 | **0/1 ❌** | **3/3 ✅** (55.5s) | Task 1 appended unedited prose `**Bug 1:**`, causing ESM `SyntaxError` |
| **B (Full AIOS: 17 skills + 122L gate)** | 10,144 / 10,128 | **0/4 ❌** (`HTTP 400`) | **0/3 ❌** (`HTTP 400`) | 2,538 and 2,424 tokens exceeded 2,048 limit immediately |
| **C (Trimmed AIOS: `--entry-only` + 27L gate + slicing)** | 2,627 / 2,585 | **4/4 ✅** (906 prompt tokens, 20.8s) | **3/3 ✅** (2 sequential slices, 52.8s) | Fit cleanly in window and passed all checks |

### 10-Candidate Memory Stream Test (5 Durable Facts + 5 Noise Items)

| Group | Persisted | Noise Persisted | Pollution Rate | Network Calls |
|-------|-----------|-----------------|----------------|---------------|
| **B (unfiltered)** | 9 items | 4 | **44.4%** | — |
| **C (precheck gate)** | 5 pure facts | **0** | **0%** | **0** |

---

## Experiment 2: Clean Blind Benchmark on 4-Module ESM Project

A held-out 4-module Node.js ESM project (`src/store.mjs`, `src/engine.mjs`, `src/format.mjs`, `src/cli.mjs`), run sequentially in clean isolated sandboxes (no ancestor `AGENTS.md`/`CLAUDE.md`) using local `Qwen4-35B-A3B-Q4` at `max_context = 49,152` (`effort: off`), and graded inside Docker (`--network none`) against **10 hidden acceptance tests**.

### `pi` (480s wall-clock cap)

| Group | First-Turn Prompt Tokens | Added AIOS Overhead | Turns / Tools | Public | Hidden (/10) | Execution Notes |
|-------|--------------------------|---------------------|---------------|--------|--------------|-----------------|
| **pi-A (No AIOS, 0 skills)** | **1,450** | Baseline (+0) | 8 / 13 | 4/4 | **10/10** | Finished 3 files + ran `npm test` |
| **pi-B (Full AIOS, 17 Rex + 122L gate)** | 3,159 (**2.18× A**) | +1,709 | 9 / 12 | 4/4 | **10/10** | Never reached `npm test` before 480s cutoff |
| **pi-C (Trimmed AIOS, `--entry-only`)** | 1,729 | **+279 (83.7% less overhead than B)** | 16 / 19 | 8/9 (1 self-test mid-edit) | **10/10** | Completed 2 `npm test` feedback cycles |

### `claude` (Claude Code, 660s wall-clock cap)

| Group | Loaded Skills | Tool Calls | Files Written | Public | Hidden (/10) |
|-------|---------------|------------|---------------|--------|--------------|
| **claude-A (No AIOS)** | 0 | 13 | 3 source files finished | 4/4 | **10/10** |
| **claude-B (Full AIOS)** | 37 | 8 (read-only) | **0** | 4/4 | **0/10** |
| **claude-C (Trimmed AIOS)** | 20* | 9 | `src/store.mjs` finished | 4/4 | **3/10** (660s cutoff) |

> \*Note: Even with `--setting-sources project`, Claude Code still scanned 18 host skills under `~/.agents/skills`, so `claude-C` loaded 20 skills vs `claude-B`'s 37 — still 17 fewer secondary Rex skills.

---

## Honest Engineering Conclusions

### 1. Subtraction decisively beats skill bloat (`C > B`)

Across both `pi` and `claude` — and at `2048` context — trimming skills turned stalls and overflows into forward progress:
- At `2048` context, Group B failed 100% with `HTTP 400`, while Group C passed 100%.
- On `pi`, Group C cut added AIOS prompt overhead by **83.7%**, reaching two full `npm test` loops where Group B timed out before testing once.
- On `claude`, loading 37 skills froze Group B in read-only exploration (`0/10` hidden), whereas cutting the secondary Rex projection allowed Group C to land `src/store.mjs` (`3/10`).

### 2. Bare runs still win clean single-session small tasks (`A` is lightest)

On a clean 4-file task in a fresh directory, **No AIOS (`A`) remained the fastest and lightest path**: `pi-A` passed `10/10` hidden in 8 turns, and `claude-A` finished all 3 files (`10/10`) within the 660s budget.

### 3. The Design Lesson

Strong models do not want 37 checklists injected into simple edits. Orchestration layers must stay **opt-in, single-entry, and zero-overhead when off**, saving their footprint for where bare runs fail: multi-session state, filtering noisy memory writes (44.4% noise blocked at 0 network cost), worktree pause/resume, and slicing work for constrained local models.
