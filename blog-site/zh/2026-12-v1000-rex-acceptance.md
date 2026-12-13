---
title: "AIOS v10.0.0 在交付前核对 Rex 验收记录"
description: "托管的 Codex 进程会核对本次改动的验收记录。升级前请检查自动化任务的工具授权和 Stop Hook。"
date: 2026-12-13
tags: ["AIOS", "v10.0.0", "Rex", "Codex", "release"]
---

# AIOS v10.0.0 在交付前核对 Rex 验收记录

在接入 AIOS 的 Git 项目里，即使测试通过，托管的 Codex 进程也可能返回失败。只要本次任务改了文件，AIOS 就会检查 Rex 的验收记录是否与当前改动一致。审查后继续修改文件，原来的记录可能失效。

## 升级自动化任务

在项目目录执行 `aios doctor --client codex`，检查工作流连接、Stop Hook 状态和工具授权。自动化任务要等会话完成审查和验收，再根据退出状态判断交付结果。

直接接入审查的调用方需要明确选择工作区、指定提交或提交范围。快照和审查结论所需的字段见 [Rex v2.0.0 接口契约](https://github.com/rexleimo/rex-harness/blob/v2.0.0/docs/provider-contract.md)。

## Rex 怎么区分历史失败和新退化

在支持的 Node 项目中，Rex 可以对开工时的代码和本次修改后的代码分别运行已有测试。原先通过、现在失败的用例会阻止验收。两次出现的同一历史失败会单独列出。检查能覆盖的业务边界取决于项目已有的测试和契约。
