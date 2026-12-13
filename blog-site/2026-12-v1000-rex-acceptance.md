---
title: "v10.0.0: AIOS checks Rex acceptance before reporting success"
description: "Managed Codex runs now check that Rex accepted the current edits. Learn how to prepare automated jobs for this change."
date: 2026-12-13
tags: ["AIOS", "v10.0.0", "Rex", "Codex", "release"]
---

# v10.0.0: AIOS checks Rex acceptance before reporting success

A managed Codex run in an AIOS Git project can finish its tests and still exit with an error. If the run changed files, AIOS checks for a Rex acceptance record that matches those changes. An edit after review can invalidate the record.

## Upgrading automated jobs

Run `aios doctor --client codex` in the project. Check the workflow connection, Stop hook status and tool approval settings. Allow the session to complete review and acceptance before your automation treats the job as successful.

Direct review integrations must specify the worktree, a commit or a range. See the [Rex v2.0.0 provider contract](https://github.com/rexleimo/rex-harness/blob/v2.0.0/docs/provider-contract.md) for the snapshot and verdict fields.

## How Rex compares results

For supported Node projects, Rex can replay existing tests against the starting state and the changed code. A test that passed before and now fails blocks acceptance. Rex reports an identical pre-existing failure separately. This check can only cover behavior that the available tests and contracts describe.
