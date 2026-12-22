---
title: "v10.5.0: Memory Trust, Tiers, and Continuity"
description: "AIOS v10.5.0 adds TrustClass boundaries, ingress sanitization, stronger recall with FTS5 and optional reranking, tiered context budgets, cold-memory aging and compaction, claim-once handoff, and post-compaction re-anchoring."
date: 2026-12-22
tags: ["AIOS", "v10.5.0", "Memory", "ContextDB", "release"]
---

# v10.5.0: Memory Trust, Tiers, and Continuity

AIOS v10.5.0 strengthens the memory plane end to end: what may enter memory, how recall ranks and budgets it, how cold memories age, and how sessions hand off without duplicating work.

## What changed

- **TrustClass and SanitizeIngress** separate trusted and untrusted memory inputs and sanitize ingress before storage, so untrusted content cannot silently become privileged memory.
- **Recall quality** adds LongMemEval-S evaluation, Query-Scoped Signals, and a Memo FTS5 derived index. Embedder and Reranker support is wired into the opt-in recall path; default ordering stays unchanged when reranking is not enabled.
- **L0/L1/L2 tiered budgets** keep hot, working, and cold context within bounded layers instead of one flat prompt budget.
- **Cold memory** is managed by access-weighted aging and extractive compaction, reducing stored context while preserving recall.
- **Continuity** adds Claim-Once Handoff, native session projection across four clients, and Post-Compaction re-anchoring with lossless configuration.

## Upgrade notes

`VERSION` is now `10.5.0`. The release includes the v10.2.0–v10.5.0 memory work and full acceptance evidence; existing workspaces can upgrade through the schema and migration paths shipped with the native runtime.
