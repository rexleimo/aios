---
name: pre-edit-safety-gate
description: Prepare a safe, current, and maintainable code change before editing. Use before a cohesive code or workflow change to assess the request and existing structure, then choose a local change, reuse, extension, or necessary refactor with clear ownership. Do not use to block ordinary TDD or authorized refactors.

installCatalogName: pre-edit-safety-gate
clients: [codex, claude, gemini, opencode, hermes, workbuddy, pi, zcode, qoder]
scopes: [global, project]
defaultInstall:
  global: true
  project: false
tags: [general, safety, edit, architecture, maintainability, essential]
repoTargets: [codex, claude, gemini, opencode, hermes, agents, workbuddy, pi, zcode, qoder]
---

# Mutation Safety Preflight

Run once before a cohesive code, workflow, or migration batch — not on every keystroke. Do not use this gate to block ordinary TDD or authorized refactors.

1. **Establish a safe baseline:** Check `git status --short` and branch upstream. Only when clean and tracked, run `git pull --ff-only`; if dirty, untracked, or fast-forward fails, never stash, reset, rebase, or discard work. Update CRG before planning to map callers and tests (fallback to targeted `rg` searches and local tests when CRG is unavailable).
2. **Choose change shape & standards:** Identify the requested observable behavior, existing owner, callers, regression risks and focused verification command. Decide between local edit, reuse/extend, or authorized refactor with clear ownership. For code-producing work, load `rex-engineering-standards` as the structural and Definition-of-Done baseline.
3. **Check design & directory boundaries:** Search for existing behavior first, then verify four boundaries:
   - **抽象**: extract shared contracts only at real multi-caller boundaries.
   - **封装**: keep module internals behind explicit interfaces.
   - **解耦**: depend on narrow contracts, avoiding cyclic imports and hidden global state.
   - **目录**: place files and co-located tests in their owning domain directory.
4. **Protect ownership & irreversible targets:** Keep edits within the approved scope. Require proof of AIOS ownership for automated replacement or cleanup. Preserve unrelated edits and user files. Routine project edits and tests within the accepted scope do not need repeated approval.
5. **Execute & verify in batches:** Apply the cohesive batch, inspect `git diff` for duplication or scope drift, run focused tests, and verify fresh command output at milestones (refresh CRG or broader suites rather than after every edit) before claiming done.
