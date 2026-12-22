---
title: 博客中心
description: "AIOS 工程与增长博客中文版：覆盖记忆系统、单 Agent harness、Agent Team 并行协作、浏览器自动化、工作流策略与多客户端落地实践。每篇都给出可复现的命令、证据与踩坑记录，适合按主题挑选阅读，也方便对照英文版核对技术细节。"
---

# 博客中心

聚焦 AI 记忆系统、单 Agent harness 工作流、Agent Team 与自动化子代理规划的工程与增长文章。

## 从这里开始

刚接触 AIOS？从这里开始：

- [我们用 AIOS 复现了 Google 的 Harness²：harness 工程到底值多少分](2026-10-harness2-jobbench-aios-measurement.md) — AIOS 工位同台上实测：裸机 51.1 → AIOS 85.8（+34.7pp），跑赢论文 +4.5 与其递归法在我们赛道的成绩
- [发布文章](launch-post.md) — 为什么做这个，它解决什么问题
- [CLI 对比](cli-comparison-post.md) — 加了这层之后有什么变化
- [自动化作战手册](automation-playbook-post.md) — 日常使用的实用模式
- [v4.0 自适应工作流策略](2026-07-v400-adaptive-workflow-policy.md) — 路由和计划如何选择
- [AI Agent 工作流怎么选](2026-07-choose-agent-workflow.md) — 决策表与实战示例
- [从 CLI 命令到可靠工作流](2026-07-raw-cli-to-reliable-workflow.md) — 让自动化可复用、可恢复

## 最新文章

- [v10.5.0：记忆可信边界、分层预算与无损续接](2026-12-v1050-memory-trust-continuity.md) — TrustClass 边界、写入净化、FTS5 与可选重排召回、L0/L1/L2 分层预算、冷记忆压缩、Claim-Once 交接和压缩后重锚

- [v10.1.0: 不做加法做减法——把技能减到单入口后，我们在沙盒盲测里看到了什么](2026-12-subtraction-and-blind-benchmark.md) — 本地 Qwen4 与 Docker 盲测实录：`--entry-only` 将额外注入开销砍掉 83.7%〜94.7%，以及为什么单任务裸跑依然最轻

- [AIOS v10.0.0 在交付前核对 Rex 验收记录](2026-12-v1000-rex-acceptance.md)

- [v9.0.0：AIOS 核心服务迁移到 Go](2026-12-v900-native-runtime.md)
- [v8.2.0：AIOS 插件现在可以用一条命令从 GitHub 安装](2026-11-plugin-ecosystem.md) — 把社区插件装进当前项目、固定到解析出的 commit、跳过仓库构建脚本，并通过 PR 提交列表

- [v6.7.0：一条命令，所有客户端——'aios skill add' 给社区技能开了正门](2026-10-v670-external-skills-get-a-front-door.md) — 最好用的社区技能只活在一个客户端的全局技能目录里，其余九个看不见它；`aios skill add <source>` 把本地目录或 git URL 暂存进 canonical 外部注册处，再分发到每个客户端的用户级技能根——幂等、fail-closed 选择、防自毁守卫保住了 `clone-website` 原件

- [v6.6.0：agent 的草稿空间漏进了你的项目列表](2026-10-v660-scratch-space-leaked-into-your-project-list.md) — 41 个沙箱目录（9.9 GB）长在工程父目录里，因为不带 `-p` 的 `mktemp -d` 会写进 `cwd`；`AGENTS.md` 把规则说出口，`scripts/aios-tmp-gc.mjs` 只按客观事实回收，读不出的一律保留

- [v6.5.0：OpenCode 2.x 插件契约，以及那份不再谎报 AIOS 位置的配置](2026-10-v650-opencode2-contract-config-stops-lying.md) — OpenCode 2.x 只读 `default` 导出，AIOS 插件因此静默停摆；现在改为 1.x/2.x 双导出并在安装期自愈，`aios interception mcp-repair` 把漂移的 MCP 路径重指到稳定运行时根

- [v6.4.0：一个不再靠猜的控制平面——账本不许分叉、拒绝即功能、门禁跑在它声称的地方](2026-10-v640-control-plane-stops-guessing.md) — 计划账本不再分叉（A21–A23）、plan CLI 拒绝而不是替换成只读视图（A19）、声明了的检查真的在 CI 里跑（A20 + 目录预算 + 受影响测试），mattpocock v1.3 三件套双面落地

- [v6.3.0：/grill 成为真命令，盘问会自己落盘，pi 自己挑 MCP 承载](2026-10-grill-with-docs.md) — 盘问命令终于注册进七个客户端，面试把定下的术语写进 CONTEXT.md、把决策写进 ADR；pi 0.99+ 按版本自选 MCP 承载，不再叠一层启动警告

- [v6.1.0：浏览器 MCP 默认关闭——安装时三选一，之后随时切换](2026-09-browser-mcp-default-off.md) — 浏览器自动化不再在每台机器自动装配；安装时选 none/playwright/bsk，随时一条命令切换
- [v6.0.1：工程标准移入 rex-harness——基线搬去和消费者同住](2026-09-v601-engineering-standards-rex.md) — 质量基线现在随消费它的能力链一起发布
- [v6.0.0：工程标准内建——AIOS 构建软件，而不只是生成代码](2026-09-v600-engineering-standards.md) — 源自经典书籍的统一质量基线，router 在代码生产类 Provider 之前加载，每处改动都要过 Definition of Done
- [v5.20.0：Qoder 加入 AIOS——第十个客户端，一个定义块](2026-09-v520-qoder-client.md) — 第十个一等客户端、写进 Qoder 真实 settings.json 的 MCP、AGENTS.md 上下文、`-p` 无头 team
- [Jev + AIOS 快速上手：不用关键词，后台自动判定](2026-09-jev-aios-quickstart.md) — 设好 TYPESAFE_API_KEY、打开判定闸门，平时怎么聊还怎么聊，Jev 在后台自动判定
- [v6.2.0：真正会触发的工程标准](2026-09-engineering-standards-trigger-chain.md) — 每个客户端磁盘上都有、却没人被要求去读的工程标准技能，一条共享参照投影通道，以及一份会给完成判否的文件粒度基线
- [v5.19.2：Windows 能容纳的文件名](2026-09-v5192-names-windows-can-hold.md) — 候选 id 当文件名在 NTFS 上会变成备用数据流：晋升记录静默丢失，导入方却报告零错误
- [v5.19.1：一个真正够得着的声明通道](2026-09-v5191-declaration-you-can-reach.md) — shell 也能声明了，而为它写的守卫查出 82 个从未被任何门禁跑过的测试文件
- [v5.19.0：给判定闸门装上身体](2026-09-v519-judgment-gate-surfaces.md) — 关闭时根本不存在的 aios_judge 工具，以及只能拦下推进的 rex 阶段闸门
- [v5.18.0：AIOS 接入 TypeSafe Jev——默认关闭，是刻意的](2026-09-v518-judgment-gate.md) — 凭据配置、为什么文档 MCP 判断不了、以及一道 fail closed 的 opt-in 闸门
- [v5.16.0：ZCode 加入 AIOS——并且拥有真正的子代理](2026-09-v516-zcode-client.md) — 一等客户端、agents 插件桥、strict-schema MCP、Pi 能力链修复
- [v5.15.0：Pi 获得真正的 MCP 能力](2026-09-v515-pi-mcp-bridge.md) — codemap 检索、MCP 桥接进 Pi、doctor 配对清理
- [v5.14.0：LoopX 控制面 + 孤儿进程终结](2026-09-v514-loopx-control-plane.md) — 结算契约、无人值守节奏、无孤儿进程树
- [Pi coding agent 成为 AIOS 一等公民客户端](2026-09-pi-client-aios.md) — skills、extension 与 RPC 驱动
- [v5.8.1：Agent 不再卡死——aios-shell 冻结修复与 LLM 语义判断的需求澄清](2026-08-v581-stall-fix-llm-judged-grilling.md)
- [v5.8.0：AIOS 安全地自我迭代——Session Memory、证据门禁与可回滚晋级](2026-08-v580-governed-self-evolution.md)
- [v5.6.1：计划驱动的多 Agent 调度 — aios work 读取你的计划](2026-08-v561-aios-work-plan-driven-dispatch.md)
- [v5.6.0：一条命令并行多 Agent 编码 — aios work](2026-08-v560-aios-work-concurrent-dispatch.md)
- [Graph Engine 本地实现：AIOS 将 Loop Engineering 与图节点连接成可验证的 Agent 图](2026-08-10-aios-loop-graph-engineering.md)
- [v5.5.1：基于证据的 Agent 生命周期晋级](2026-08-v551-agent-lifecycle-promotion.md)
- [v5.5.0：Ask-First 需求对齐——智能体不再交付你不需要的东西](2026-08-v550-ask-first-requirements-alignment.md)
- [v5.4.4：Agent 冒烟检测可靠性——输出契约客户端与超时自动升级](2026-08-v544-agent-smoke-reliability.md)
- [v5.4.3：CRG 决策检查点、Worker Journal 改名与幂等的 aios init](2026-08-v543-crg-decision-checkpoints.md)
- [v5.4.1：为什么 Windows 上 "aios update" 会坏，以及我们怎么修好的自更新](2026-08-v541-windows-self-update-safety.md)
- [并行 coding agent 不是免费的：Git worktree 隔离文件，隔离不了状态](2026-08-parallel-coding-agents.md)
- [Agent 安全是状态机问题：Codex 安全讨论遗漏的部分](2026-08-ai-agent-security.md)
- [AI 编程账单失控：Cursor 隐藏成本、亚马逊烧掉 180 万美元，本地层能改变什么](2026-08-ai-coding-cost-crisis.md)
- [v5.4.0：工作流迭代 v2.1 — Activation 安全、类型化 Evidence 契约与全量 Skill 审查](2026-08-v540-workflow-iteration-v21.md)
- [v4.0 自适应工作流策略：AIOS 如何选择合适的工程流程](2026-07-v400-adaptive-workflow-policy.md)
- [AI Agent 工作流怎么选？AIOS 路由决策指南](2026-07-choose-agent-workflow.md)
- [从零散 CLI 命令到可靠的 AI Agent 工作流](2026-07-raw-cli-to-reliable-workflow.md)
- [v3.6.0：用 Headroom 与 Ponytail 构建更稳的 Token 智能工作流](2026-07-headroom-token-intelligence.md)
- [v3.2.0：Harness 可靠性与技能生命周期升级](2026-07-v320-harness-reliability-upgrade.md)
- [Grok Build 正式成为 AIOS 一等公民客户端](2026-07-grok-build-aios-client.md)
- [Hermes Agent 正式成为 AIOS 一等公民客户端](2026-06-hermes-agent-aios-client.md)
- [v2.0.2：更安全的技能健康记录与更干净的 Crush 配置](2026-06-v202-ecc-uplift.md)
- [Agent 治理：让 Team live 运行先证明自己](2026-06-agent-governance.md)
- [v1.52.0：通过 MCP 实现确定性的 Shell 输出压缩](2026-06-v152-aios-shell-mcp.md)
- [v1.50.1：全客户端 Token 压缩合规](2026-06-v1501-token-compression-compliance.md)
- [v1.50.0：统一 AIOS 搜索覆盖记忆、文档、计划和代码](2026-06-v150-unified-aios-search.md)
- [Codemap：给你的 AI Agent 一张代码地图](2026-05-codemap-crg.md)
- [ContextDB Token 压缩：更小的上下文包，更稳的回忆能力](2026-05-token-compression.md)
- [aios memo GUI：把 Agent 的记忆变成一张活的图谱](2026-05-aios-memo-gui.md)
- [Model Router：Agent Team 的智能多模型调度层](2026-05-model-router.md)
- [Solo Harness：让一个 Agent 过夜跑，但你依然可控](2026-04-solo-harness.md)
- [debug-hub：让 Agent 自己查日志](2026-05-debug-hub-mcp.md)
- [Browser MCP 弱模型升级：语义快照 + 文本点击](2026-04-browser-mcp-weak-model-upgrade.md)
- [高级设计技能页面制作：把模糊提示词变成可生产 UI](advanced-design-skills-page-building.md)
- [AIOS TUI 重构：基于 React Ink 的现代终端交互](2026-04-rexcli-ink-tui-refactor.md)
- [Windows 启动稳定性更新：cmd 包装器下的 CLI 启动更稳了](windows-cli-startup-stability.md)

## 深度文章

- [一句话需求，一件软件：小模型月烧 36 亿 token——AIOS 让「人人能做开发」成真](2026-10-qwen-flash-aios-pi.md)
- [AIOS RL 训练系统：从合成 BUG 修复到多环境联合学习](rl-training-system.md)
- [ContextDB 检索升级：FTS5/BM25 + 增量索引同步（P1.5）](contextdb-fts-bm25-search.md)
- [Orchestrate Live：Subagent Runtime 正式可用](orchestrate-live.md)

## FAQ

### 想看记忆系统相关内容，先读哪篇？
如果关心 prompt 预算，先看 [ContextDB Token 压缩](2026-05-token-compression.md)；如果关心检索，再看 [ContextDB 检索升级：FTS5/BM25 + 增量索引同步（P1.5）](contextdb-fts-bm25-search.md)，最后回到官方文档 `/contextdb/`。

### 想看单 Agent 夜跑，先读哪篇？
先看 [Solo Harness：让一个 Agent 过夜跑，但你依然可控](2026-04-solo-harness.md)，再回到官方文档 [单 Agent 夜跑](https://cli.rexai.top/zh/solo-harness/)。

### Agent Team 和子代理编排更新看哪里？
重点看 [Orchestrate Live：Subagent Runtime 正式可用](orchestrate-live.md)。

### AIOS 是新的 coding agent 吗？
不是。它是一个本地优先的能力层，给你正在用的 `codex` / `claude` / `gemini` / `opencode` 加上记忆、协作和验证能力——不换工具，不改习惯。
